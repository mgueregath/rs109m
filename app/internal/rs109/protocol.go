package rs109

import (
	"bytes"
	"errors"
	"fmt"
	"time"
)

// Header is the first byte of the init and password commands. Older firmware
// uses 0x59, newer firmware (RS-109MN software V1.03) uses 0x28.
type Header byte

const (
	HeaderNew Header = 0x28
	HeaderOld Header = 0x59
)

func (h Header) String() string { return fmt.Sprintf("0x%02x", byte(h)) }

// Errors returned by the protocol layer. The frontend maps them to messages.
var (
	// ErrNoResponse: the buoy did not answer at all (off, asleep, bad wiring).
	ErrNoResponse = errors.New("no response from device")
	// ErrRejected: the buoy answered "ER" (unknown command header).
	ErrRejected = errors.New("device rejected the command (ER)")
	// ErrBadPassword: the buoy answered 95 21.
	ErrBadPassword = errors.New("wrong password")
	// ErrProtocol: unexpected reply.
	ErrProtocol = errors.New("unexpected reply from device")
)

// Port is the subset of a serial port used by the protocol (go.bug.st/serial
// ports satisfy it).
type Port interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	SetReadTimeout(t time.Duration) error
	ResetInputBuffer() error
	Close() error
}

var (
	replyOK        = []byte{0x95, 0x20}
	replyBadPass   = []byte{0x95, 0x21}
	replyRejected  = []byte("ER")
	defaultPass    = "000000"
	passwordMaxLen = 6
)

// readN reads up to n bytes, waiting at most total.
func readN(p Port, n int, total time.Duration) []byte {
	deadline := time.Now().Add(total)
	out := make([]byte, 0, n)
	buf := make([]byte, n)
	for len(out) < n && time.Now().Before(deadline) {
		_ = p.SetReadTimeout(minDuration(150*time.Millisecond, time.Until(deadline)))
		k, err := p.Read(buf[:n-len(out)])
		if k > 0 {
			out = append(out, buf[:k]...)
		}
		if err != nil {
			break
		}
	}
	return out
}

func minDuration(a, b time.Duration) time.Duration {
	if b < time.Millisecond {
		return time.Millisecond
	}
	if a < b {
		return a
	}
	return b
}

// transact sends a frame and reads reply bytes (at most n) within wait.
func transact(p Port, frame []byte, n int, wait time.Duration) []byte {
	_ = p.ResetInputBuffer()
	if _, err := p.Write(frame); err != nil {
		return nil
	}
	return readN(p, n, wait)
}

// passwordTail builds "42 06 <6 digits>" (or the zero-length "42 00").
func passwordTail(password string) []byte {
	if password == "" {
		return []byte{0x42, 0x00}
	}
	pw := []byte(password + defaultPass)[:passwordMaxLen]
	return append([]byte{0x42, byte(passwordMaxLen)}, pw...)
}

// InitResult describes one initialisation attempt.
type InitResult struct {
	Header Header
	// Reply is the last non-empty reply seen (nil when the device was silent).
	Reply []byte
	Err   error
}

// TryInit performs one round of initialisation attempts: newer header first,
// then the older one. When a password is given the zero-length init is tried
// as a last resort (it works on some units even when a password is set).
// On success the accepted header is returned.
func TryInit(p Port, password string, wait time.Duration) InitResult {
	var lastReply []byte
	sawBadPassword := false
	for _, h := range []Header{HeaderNew, HeaderOld} {
		tails := [][]byte{passwordTail(password)}
		if password != "" {
			tails = append(tails, passwordTail(""))
		}
		for _, tail := range tails {
			frame := append([]byte{byte(h), 0x01}, tail...)
			r := transact(p, frame, 2, wait)
			if len(r) > 0 {
				lastReply = r
			}
			switch {
			case bytes.Equal(r, replyOK):
				return InitResult{Header: h, Reply: r}
			case bytes.Equal(r, replyBadPass):
				sawBadPassword = true
			}
		}
	}
	res := InitResult{Reply: lastReply}
	switch {
	case sawBadPassword:
		res.Err = ErrBadPassword
	case bytes.Equal(lastReply, replyRejected):
		res.Err = ErrRejected
	case len(lastReply) == 0:
		res.Err = ErrNoResponse
	default:
		res.Err = ErrProtocol
	}
	return res
}

// ReadConfig reads the configuration block. The session must be initialised.
func ReadConfig(p Port, n int) (*Config, error) {
	if n <= 0 {
		n = ConfigLen
	}
	r := transact(p, []byte{0x51, byte(n)}, 2, 1500*time.Millisecond)
	if !bytes.Equal(r, []byte{0x25, byte(n)}) {
		return nil, fmt.Errorf("%w: read header % x", ErrProtocol, r)
	}
	data := readN(p, n, 3*time.Second)
	if len(data) != n {
		return nil, fmt.Errorf("%w: got %d of %d config bytes", ErrProtocol, len(data), n)
	}
	return FromBytes(data), nil
}

// WriteConfig writes the configuration block. The session must be initialised.
func WriteConfig(p Port, c *Config, n int) error {
	if n <= 0 {
		n = ConfigLen
	}
	frame := append([]byte{0x55, byte(n)}, c.Bytes(n)...)
	r := transact(p, frame, 2, 2*time.Second)
	if !bytes.Equal(r, []byte{0x75, byte(n)}) {
		return fmt.Errorf("%w: write reply % x", ErrProtocol, r)
	}
	return nil
}

// SetPassword changes the password. current may be empty when none is set.
func SetPassword(p Port, h Header, current, next string) error {
	cur := []byte(current + defaultPass)[:passwordMaxLen]
	nxt := []byte(next + defaultPass)[:passwordMaxLen]
	frame := append([]byte{byte(h), 0x03, 0x42, byte(passwordMaxLen)}, cur...)
	frame = append(frame, nxt...)
	r := transact(p, frame, 2, 2*time.Second)
	if !bytes.Equal(r, replyOK) {
		return fmt.Errorf("%w: set password reply % x", ErrProtocol, r)
	}
	return nil
}

// ClearPassword removes the password.
func ClearPassword(p Port, h Header, current string) error {
	cur := []byte(current + defaultPass)[:passwordMaxLen]
	frame := append([]byte{byte(h), 0x02, 0x42, byte(passwordMaxLen)}, cur...)
	r := transact(p, frame, 2, 2*time.Second)
	if !bytes.Equal(r, replyOK) {
		return fmt.Errorf("%w: clear password reply % x", ErrProtocol, r)
	}
	return nil
}
