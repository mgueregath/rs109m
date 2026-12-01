package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"

	"github.com/mgueregath/rs109m/app/internal/registry"
	"github.com/mgueregath/rs109m/app/internal/rs109"
)

// Version is set at build time with -ldflags "-X main.Version=...".
var Version = "dev"

const (
	// powerWindowSec is how long after power-up the buoy accepts the init
	// sequence before it goes to power save (measured: ~90-97 s).
	powerWindowSec = 90
	defaultTimeout = 180
)

// PortInfo describes a serial port for the port selector.
type PortInfo struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	VID         string `json:"vid"`
	PID         string `json:"pid"`
	Recommended bool   `json:"recommended"`
}

// JobRequest asks the service to talk to a buoy.
type JobRequest struct {
	// Kind is "read", "write", "setpass" or "clearpass".
	Kind     string `json:"kind"`
	Port     string `json:"port"`
	Password string `json:"password"`
	// NewPassword is used by "setpass".
	NewPassword string `json:"newPassword"`
	// TimeoutSec is how long to wait for the buoy (default 180).
	TimeoutSec int `json:"timeoutSec"`
	// Desired and Keys are used by "write": only Keys are applied on top of the
	// configuration read from the buoy.
	Desired rs109.Fields `json:"desired"`
	Keys    []string     `json:"keys"`
	Note    string       `json:"note"`
}

// JobStatus is emitted with the "job" event on every progress change.
type JobStatus struct {
	JobID int    `json:"jobId"`
	Kind  string `json:"kind"`
	// State is one of: waiting, reading, writing, verifying, done, error, cancelled.
	State      string        `json:"state"`
	Attempts   int           `json:"attempts"`
	ElapsedSec int           `json:"elapsedSec"`
	TimeoutSec int           `json:"timeoutSec"`
	LastReply  string        `json:"lastReply"` // silence | ER | bad_password | ok | other
	Header     string        `json:"header"`
	WindowLeft int           `json:"windowLeft"`
	Code       string        `json:"code"`   // machine readable result / error code
	Detail     string        `json:"detail"` // technical detail for the log
	Config     *rs109.Fields `json:"config,omitempty"`
	Before     *rs109.Fields `json:"before,omitempty"`
	After      *rs109.Fields `json:"after,omitempty"`
	Changed    []string      `json:"changed,omitempty"`
	Verified   bool          `json:"verified"`
	EntryID    string        `json:"entryId,omitempty"`
}

// DeviceService is bound to the frontend.
type DeviceService struct {
	store *registry.Store

	mu     sync.Mutex
	cancel context.CancelFunc
	jobSeq int
}

// NewDeviceService creates the service on top of a registry store.
func NewDeviceService(store *registry.Store) *DeviceService {
	return &DeviceService{store: store}
}

// ---- ports ----

var recommendedVIDs = map[string]bool{
	"1A86": true, // WCH CH340/CH341
	"10C4": true, // Silicon Labs CP210x
	"0403": true, // FTDI
	"067B": true, // Prolific PL2303 (the factory adapter)
}

// ListPorts returns the available serial ports, recommended ones first.
func (s *DeviceService) ListPorts() []PortInfo {
	var out []PortInfo
	seen := map[string]bool{}
	if details, err := enumerator.GetDetailedPortsList(); err == nil {
		for _, d := range details {
			info := PortInfo{Name: d.Name, Description: d.Product}
			if d.IsUSB {
				info.VID = strings.ToUpper(d.VID)
				info.PID = strings.ToUpper(d.PID)
				info.Recommended = recommendedVIDs[info.VID]
			}
			out = append(out, info)
			seen[d.Name] = true
		}
	}
	if names, err := serial.GetPortsList(); err == nil {
		for _, n := range names {
			if !seen[n] {
				out = append(out, PortInfo{Name: n})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Recommended != out[j].Recommended {
			return out[i].Recommended
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// ---- pure helpers exposed to the UI ----

// NextName suggests the next name of a series (AFRICA-01 -> AFRICA-02).
func (s *DeviceService) NextName(name string) string { return rs109.NextName(name) }

// Validate returns field -> error code for the given keys (all when empty).
func (s *DeviceService) Validate(f rs109.Fields, keys []string) map[string]string {
	return rs109.Validate(f, keys)
}

// DefaultFields returns the factory default configuration as fields.
func (s *DeviceService) DefaultFields() rs109.Fields { return rs109.Default().Fields() }

// AppInfo returns version and data location.
func (s *DeviceService) AppInfo() map[string]string {
	return map[string]string{"version": Version, "registry": s.store.Path()}
}

// ---- registry ----

// ListHistory returns every logged operation, newest first.
func (s *DeviceService) ListHistory() []registry.Entry { return s.store.List() }

// DeleteEntry removes one entry from the registry.
func (s *DeviceService) DeleteEntry(id string) error { return s.store.Delete(id) }

// SetNote edits the note of a registry entry.
func (s *DeviceService) SetNote(id, note string) error { return s.store.SetNote(id, note) }

// ExportCSV asks for a file and writes the registry as CSV. It returns the
// chosen path, or "" when the dialog was cancelled.
func (s *DeviceService) ExportCSV() (string, error) {
	app := application.Get()
	path, err := app.Dialog.SaveFile().
		SetFilename("rs109m-registro.csv").
		AddFilter("CSV", "*.csv").
		PromptForSingleSelection()
	if err != nil || path == "" {
		return "", err
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	return path, registry.WriteCSV(f, s.store.List())
}

// ---- jobs ----

// CancelJob stops the running job, if any.
func (s *DeviceService) CancelJob() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// StartJob starts a read/write/password job in the background and returns its
// id. Progress is reported with the "job" event.
func (s *DeviceService) StartJob(req JobRequest) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		return 0, errors.New("busy")
	}
	switch req.Kind {
	case "read", "write", "setpass", "clearpass":
	default:
		return 0, fmt.Errorf("unknown job kind %q", req.Kind)
	}
	if req.Port == "" {
		return 0, errors.New("no port selected")
	}
	if req.TimeoutSec <= 0 {
		req.TimeoutSec = defaultTimeout
	}
	s.jobSeq++
	id := s.jobSeq
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go func() {
		defer func() {
			s.mu.Lock()
			s.cancel = nil
			s.mu.Unlock()
			cancel()
		}()
		s.run(ctx, id, req)
	}()
	return id, nil
}

// watchedPort remembers the first I/O error that is not a timeout, so that an
// unplugged adapter can be told apart from a silent buoy.
type watchedPort struct {
	serial.Port
	mu  sync.Mutex
	err error
}

func (w *watchedPort) note(err error) {
	if err != nil {
		w.mu.Lock()
		if w.err == nil {
			w.err = err
		}
		w.mu.Unlock()
	}
}
func (w *watchedPort) Err() error { w.mu.Lock(); defer w.mu.Unlock(); return w.err }
func (w *watchedPort) Read(p []byte) (int, error) {
	n, err := w.Port.Read(p)
	w.note(err)
	return n, err
}
func (w *watchedPort) Write(p []byte) (int, error) {
	n, err := w.Port.Write(p)
	w.note(err)
	return n, err
}

func describeReply(r []byte, err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, rs109.ErrBadPassword):
		return "bad_password"
	case len(r) == 0:
		return "silence"
	case string(r) == "ER":
		return "ER"
	}
	return "other"
}

func (s *DeviceService) run(ctx context.Context, id int, req JobRequest) {
	app := application.Get()
	start := time.Now()
	var attempts int
	var firstReply time.Time
	var header rs109.Header
	var lastReply string

	emit := func(st JobStatus) {
		st.JobID = id
		st.Kind = req.Kind
		st.TimeoutSec = req.TimeoutSec
		st.ElapsedSec = int(time.Since(start).Seconds())
		st.Attempts = attempts
		if st.LastReply == "" {
			st.LastReply = lastReply
		}
		if header != 0 && st.Header == "" {
			st.Header = header.String()
		}
		if !firstReply.IsZero() && st.WindowLeft == 0 {
			if left := powerWindowSec - int(time.Since(firstReply).Seconds()); left > 0 {
				st.WindowLeft = left
			}
		}
		app.Event.Emit("job", st)
	}
	fail := func(code string, err error) {
		d := ""
		if err != nil {
			d = err.Error()
		}
		log.Printf("job %d (%s) failed: %s %s", id, req.Kind, code, d)
		emit(JobStatus{State: "error", Code: code, Detail: d})
	}

	// open the port
	raw, err := serial.Open(req.Port, &serial.Mode{
		BaudRate: 115200, DataBits: 8, Parity: serial.NoParity, StopBits: serial.OneStopBit,
	})
	if err != nil {
		code := "port_open"
		var pe *serial.PortError
		if errors.As(err, &pe) {
			switch pe.Code() {
			case serial.PortBusy, serial.PermissionDenied:
				code = "port_busy"
			case serial.PortNotFound:
				code = "port_missing"
			}
		}
		fail(code, err)
		return
	}
	port := &watchedPort{Port: raw}
	defer port.Close()
	// pyserial leaves DTR and RTS asserted after opening; the adapter/buoy
	// seem to rely on it, so do the same.
	_ = raw.SetDTR(true)
	_ = raw.SetRTS(true)

	// 1. wait for the buoy: keep trying the init sequence until it answers
	var res rs109.InitResult
	deadline := start.Add(time.Duration(req.TimeoutSec) * time.Second)
	emit(JobStatus{State: "waiting"})
	for {
		if ctx.Err() != nil {
			emit(JobStatus{State: "cancelled"})
			return
		}
		res = rs109.TryInit(port, req.Password, 250*time.Millisecond)
		attempts++
		lastReply = describeReply(res.Reply, res.Err)
		if len(res.Reply) > 0 && firstReply.IsZero() {
			firstReply = time.Now()
		}
		if port.Err() != nil {
			fail("port_lost", port.Err())
			return
		}
		if res.Err == nil {
			break
		}
		if errors.Is(res.Err, rs109.ErrBadPassword) {
			fail("bad_password", res.Err)
			return
		}
		if time.Now().After(deadline) {
			switch {
			case errors.Is(res.Err, rs109.ErrRejected):
				fail("rejected", res.Err)
			case errors.Is(res.Err, rs109.ErrNoResponse):
				if firstReply.IsZero() {
					fail("no_response", res.Err)
				} else {
					fail("asleep", res.Err)
				}
			default:
				fail("protocol", res.Err)
			}
			return
		}
		emit(JobStatus{State: "waiting"})
		select {
		case <-ctx.Done():
		case <-time.After(100 * time.Millisecond):
		}
	}
	header = res.Header
	lastReply = "ok"

	// password jobs do not need the configuration
	switch req.Kind {
	case "setpass":
		emit(JobStatus{State: "writing"})
		if err := rs109.SetPassword(port, header, req.Password, req.NewPassword); err != nil {
			fail("password_failed", err)
			return
		}
		emit(JobStatus{State: "done", Code: "password_set"})
		return
	case "clearpass":
		emit(JobStatus{State: "writing"})
		if err := rs109.ClearPassword(port, header, req.Password); err != nil {
			fail("password_failed", err)
			return
		}
		emit(JobStatus{State: "done", Code: "password_cleared"})
		return
	}

	// 2. read the current configuration (inside the power-up window)
	emit(JobStatus{State: "reading"})
	cfg, err := rs109.ReadConfig(port, 0)
	if err != nil {
		fail("read_failed", err)
		return
	}
	before := cfg.Fields()

	if req.Kind == "read" {
		emit(JobStatus{State: "done", Code: "read", Config: &before})
		return
	}

	// 3. write: apply only the requested fields on top of what the buoy has
	keys := req.Keys
	if len(keys) == 0 {
		fail("no_changes", nil)
		return
	}
	next := cfg.Clone()
	if err := next.Apply(req.Desired, keys); err != nil {
		fail("invalid", err)
		return
	}
	intended := next.Fields()
	changed := rs109.Diff(before, intended)

	emit(JobStatus{State: "writing", Before: &before})
	entry := registry.Entry{
		Action: "write", Port: req.Port, Header: header.String(),
		Before: &before, Changed: changed, Note: req.Note,
	}
	if err := rs109.WriteConfig(port, next, 0); err != nil {
		entry.Error = err.Error()
		if e, aerr := s.store.Add(entry); aerr == nil {
			log.Printf("logged failed write %s", e.ID)
		}
		fail("write_failed", err)
		return
	}

	// 4. verify by reading it back
	emit(JobStatus{State: "verifying", Before: &before})
	time.Sleep(150 * time.Millisecond)
	after := intended
	verified := false
	if back, err := rs109.ReadConfig(port, 0); err == nil {
		after = back.Fields()
		verified = after == intended
	} else {
		log.Printf("verification read failed: %v", err)
	}

	entry.OK = true
	entry.After = &after
	entry.Verified = verified
	logged, err := s.store.Add(entry)
	if err != nil {
		log.Printf("could not save registry: %v", err)
	}
	code := "written"
	if !verified {
		code = "written_unverified"
	}
	emit(JobStatus{
		State: "done", Code: code, Before: &before, After: &after,
		Changed: changed, Verified: verified, EntryID: logged.ID,
	})
}
