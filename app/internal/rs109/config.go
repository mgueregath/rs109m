// Package rs109 implements the configuration block and the serial protocol of
// the RS-109M "Net Locator" AIS buoy. It is a Go port of the logic in rs109m.py.
package rs109

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	// ConfigLen is the size of the configuration block read/written by the
	// manufacturer's software.
	ConfigLen = 0x40
	// FullLen is the size of the whole addressable configuration area.
	FullLen = 0xff
)

// Fields is the human readable view of the configuration block. The JSON names
// are used by the frontend.
type Fields struct {
	MMSI        uint32 `json:"mmsi"`
	Name        string `json:"name"`
	IntervalSec int    `json:"intervalSec"`
	ShipType    int    `json:"shipType"`
	Callsign    string `json:"callsign"`
	VendorID    string `json:"vendorId"`
	UnitModel   int    `json:"unitModel"`
	Serial      int    `json:"serial"`
	RefA        int    `json:"refA"`
	RefB        int    `json:"refB"`
	RefC        int    `json:"refC"`
	RefD        int    `json:"refD"`
}

// FieldKeys lists every field key in display order.
var FieldKeys = []string{
	"mmsi", "name", "intervalSec", "shipType", "callsign", "vendorId",
	"unitModel", "serial", "refA", "refB", "refC", "refD",
}

// Config holds the raw configuration area (FullLen bytes). Bits that this
// program does not understand are preserved when a field is changed.
type Config struct {
	b [FullLen]byte
}

// Default returns the factory default configuration used by rs109m.py.
func Default() *Config {
	c := &Config{}
	for i := range c.b {
		c.b[i] = 0xff
	}
	copy(c.b[:], []byte{
		0x04, 0x2d, 0xd2, 0x7f, 0x06, 0x31, 0x30, 0x39, 0x30, 0x34, 0x30, 0x31, 0x37, 0x33, 0x20, 0x20,
		0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x20, 0x01, 0x00, 0x00, 0xe0, 0x24, 0x01, 0x00,
		0x35, 0x3d, 0xcb, 0xf1, 0x23, 0x00, 0x08, 0xa0, 0x00, 0x00,
	})
	return c
}

// FromBytes builds a Config from data read from a device. Bytes beyond len(data)
// keep their default value.
func FromBytes(data []byte) *Config {
	c := Default()
	n := len(data)
	if n > FullLen {
		n = FullLen
	}
	copy(c.b[:], data[:n])
	return c
}

// Clone returns an independent copy.
func (c *Config) Clone() *Config {
	d := *c
	return &d
}

// Bytes returns the first n bytes (ConfigLen when n <= 0).
func (c *Config) Bytes(n int) []byte {
	if n <= 0 || n > FullLen {
		n = ConfigLen
	}
	out := make([]byte, n)
	copy(out, c.b[:n])
	return out
}

// ---- 6-bit packing helpers (port of fromxbit/toxbit) ----

func fromXbit(ba []byte, x uint, digitAlpha bool) []byte {
	n := len(ba) * 8 / int(x)
	out := make([]byte, n)
	mask := byte(1<<x) - 1
	for i := 0; i < n; i++ {
		pos := i * int(x) / 8
		shift := uint(i*int(x)) % 8
		v := (ba[pos] >> shift) & mask
		if int(shift)+int(x)-8 > 0 {
			v |= (ba[pos+1] << (8 - shift)) & mask
		}
		if digitAlpha && v&0x20 != 0x20 && v != 0 {
			v = (v & 0x1f) | 0x40
		}
		out[i] = v
	}
	return out
}

func toXbit(s string, x uint) []byte {
	if len(s) < 1 {
		return []byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	}
	ba := []byte(strings.ToUpper(s))
	n := len(ba) * int(x) / 8
	if len(ba)*int(x)%8 > 0 {
		n++
	}
	if n == 0 {
		n = 1
	}
	out := make([]byte, n)
	mask := byte(1<<x) - 1
	for i := range ba {
		pos := i * int(x) / 8
		shift := uint(i*int(x)) % 8
		v := ba[i] & mask
		out[pos] |= v << shift
		if int(shift)+int(x)-8 > 0 {
			out[pos+1] |= v >> (8 - shift)
		}
	}
	return out
}

func alnumOnly(s string) string {
	var sb strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func reverse(s string) string {
	b := []byte(s)
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return string(b)
}

// ---- getters ----

// Fields decodes the configuration block.
func (c *Config) Fields() Fields {
	b := &c.b
	var f Fields
	f.MMSI = uint32(b[1]) | uint32(b[2])<<8 | uint32(b[3])<<16 | uint32(b[4])<<24
	f.Name = strings.TrimSpace(asciiPrintable(b[5:25]))
	f.IntervalSec = int(b[0]) * 30
	f.ShipType = int(b[31])

	cs := reverse(string(fromXbit(b[32:38], 6, true)))
	f.Callsign = alnumOnly(cs)

	vid := []byte{
		(b[29] >> 4) | ((b[30] & 0x03) << 4) | 0x40,
		(b[28] >> 6) | ((b[29] & 0x07) << 2) | 0x40,
		(b[28] & 0x3f) | 0x40,
	}
	f.VendorID = alnumOnly(string(vid))

	f.UnitModel = int(b[27] >> 4)
	f.Serial = int(b[25]) | int(b[26])<<8 | int(b[27]&0x0f)<<16

	f.RefA = int(b[39]>>5) | int(b[38]&0x3f)<<3
	f.RefB = int(b[40]>>4) | int(b[39]&0x1f)<<4
	f.RefC = int(b[41]>>6) | int(b[40]&0x0f)<<2
	f.RefD = int(b[41] & 0x3f)
	return f
}

func asciiPrintable(p []byte) string {
	out := make([]byte, len(p))
	for i, v := range p {
		if v < 0x20 || v > 0x7e {
			v = ' '
		}
		out[i] = v
	}
	return string(out)
}

// ---- validation ----

var (
	reName     = regexp.MustCompile(`^[A-Z0-9 \-_.!#$%&*+:^=/()<>?,;']{1,20}$`)
	reCallsign = regexp.MustCompile(`^[A-Z0-9]{0,7}$`)
	reVendor   = regexp.MustCompile(`^[A-Z]{3}$`)
)

// NormalizeName upper-cases a ship name and strips non-ASCII characters.
func NormalizeName(s string) string {
	var sb strings.Builder
	for _, r := range strings.ToUpper(s) {
		if r < 0x80 {
			sb.WriteRune(r)
		}
	}
	return strings.TrimSpace(sb.String())
}

// ValidateField checks one field and returns a user readable error code
// (empty when valid). The codes are translated by the frontend.
func ValidateField(key string, f Fields) string {
	switch key {
	case "mmsi":
		if f.MMSI < 100000000 || f.MMSI > 999999999 {
			return "mmsi"
		}
	case "name":
		if !reName.MatchString(NormalizeName(f.Name)) {
			return "name"
		}
	case "intervalSec":
		if f.IntervalSec < 30 || f.IntervalSec > 600 || f.IntervalSec%30 != 0 {
			return "interval"
		}
	case "shipType":
		if f.ShipType < 0 || f.ShipType > 255 {
			return "shipType"
		}
	case "callsign":
		if !reCallsign.MatchString(strings.ToUpper(f.Callsign)) {
			return "callsign"
		}
	case "vendorId":
		if !reVendor.MatchString(strings.ToUpper(f.VendorID)) {
			return "vendorId"
		}
	case "unitModel":
		if f.UnitModel < 0 || f.UnitModel > 15 {
			return "unitModel"
		}
	case "serial":
		if f.Serial < 0 || f.Serial > (1<<20)-1 {
			return "serial"
		}
	case "refA", "refB":
		v := f.RefA
		if key == "refB" {
			v = f.RefB
		}
		if v < 0 || v > 511 {
			return "refAB"
		}
	case "refC", "refD":
		v := f.RefC
		if key == "refD" {
			v = f.RefD
		}
		if v < 0 || v > 63 {
			return "refCD"
		}
	default:
		return "unknown"
	}
	return ""
}

// Validate checks the given keys (all keys when keys is empty) and returns a
// map key -> error code.
func Validate(f Fields, keys []string) map[string]string {
	if len(keys) == 0 {
		keys = FieldKeys
	}
	errs := map[string]string{}
	for _, k := range keys {
		if e := ValidateField(k, f); e != "" {
			errs[k] = e
		}
	}
	return errs
}

// ---- setters ----

// Apply writes the given keys of f into the configuration block (all keys when
// keys is empty). Only the requested fields are touched, every other bit of
// the block is preserved. It returns an error when a value is invalid.
func (c *Config) Apply(f Fields, keys []string) error {
	if len(keys) == 0 {
		keys = FieldKeys
	}
	if errs := Validate(f, keys); len(errs) > 0 {
		for _, k := range keys {
			if e, ok := errs[k]; ok {
				return fmt.Errorf("invalid %s (%s)", k, e)
			}
		}
	}
	b := &c.b
	for _, k := range keys {
		switch k {
		case "mmsi":
			b[1] = byte(f.MMSI)
			b[2] = byte(f.MMSI >> 8)
			b[3] = byte(f.MMSI >> 16)
			b[4] = byte(f.MMSI >> 24)
		case "name":
			name := NormalizeName(f.Name)
			padded := []byte(name + strings.Repeat(" ", 20-len(name)))
			copy(b[5:25], padded)
		case "intervalSec":
			b[0] = byte(f.IntervalSec / 30)
		case "shipType":
			b[31] = byte(f.ShipType)
		case "callsign":
			cs := strings.ToUpper(f.Callsign)
			packed := toXbit(reverse(cs), 6)
			region := make([]byte, 6)
			copy(region, packed)
			copy(b[32:38], region)
		case "vendorId":
			v := []byte(strings.ToUpper(f.VendorID))
			b[28] = (v[2] & 0x3f) | (v[1] << 6)
			b[29] = ((v[1] >> 2) & 0x0f) | (v[0] << 4)
			b[30] = (b[30] &^ 0x0f) | ((v[0] & 0x3f) >> 4)
		case "unitModel":
			b[27] = (b[27] & 0x0f) | byte(f.UnitModel&0x0f)<<4
		case "serial":
			b[25] = byte(f.Serial)
			b[26] = byte(f.Serial >> 8)
			b[27] = (b[27] & 0xf0) | byte((f.Serial>>16)&0x0f)
		case "refA":
			b[39] = (b[39] & 0x1f) | byte((f.RefA&0x07)<<5)
			b[38] = (b[38] &^ 0x3f) | byte((f.RefA>>3)&0x3f)
		case "refB":
			b[40] = (b[40] & 0x0f) | byte((f.RefB&0x0f)<<4)
			b[39] = (b[39] &^ 0x1f) | byte((f.RefB>>4)&0x1f)
		case "refC":
			b[41] = (b[41] & 0x3f) | byte((f.RefC&0x03)<<6)
			b[40] = (b[40] &^ 0x0f) | byte((f.RefC>>2)&0x0f)
		case "refD":
			b[41] = (b[41] &^ 0x3f) | byte(f.RefD&0x3f)
		}
	}
	return nil
}

// Diff returns the keys whose value differs between a and b.
func Diff(a, b Fields) []string {
	var out []string
	if a.MMSI != b.MMSI {
		out = append(out, "mmsi")
	}
	if a.Name != b.Name {
		out = append(out, "name")
	}
	if a.IntervalSec != b.IntervalSec {
		out = append(out, "intervalSec")
	}
	if a.ShipType != b.ShipType {
		out = append(out, "shipType")
	}
	if a.Callsign != b.Callsign {
		out = append(out, "callsign")
	}
	if a.VendorID != b.VendorID {
		out = append(out, "vendorId")
	}
	if a.UnitModel != b.UnitModel {
		out = append(out, "unitModel")
	}
	if a.Serial != b.Serial {
		out = append(out, "serial")
	}
	if a.RefA != b.RefA {
		out = append(out, "refA")
	}
	if a.RefB != b.RefB {
		out = append(out, "refB")
	}
	if a.RefC != b.RefC {
		out = append(out, "refC")
	}
	if a.RefD != b.RefD {
		out = append(out, "refD")
	}
	return out
}

var reTrailingNumber = regexp.MustCompile(`^(.*?)(\d+)$`)

// NextName suggests the name of the next buoy of a series: AFRICA-01 -> AFRICA-02,
// DM-9 -> DM-10. Names without a trailing number get "-01" appended.
func NextName(name string) string {
	name = NormalizeName(name)
	m := reTrailingNumber.FindStringSubmatch(name)
	if m == nil {
		if name == "" {
			return ""
		}
		return fitName(name, "-01")
	}
	digits := m[2]
	n := 0
	for _, d := range digits {
		n = n*10 + int(d-'0')
	}
	n++
	next := fmt.Sprintf("%0*d", len(digits), n)
	return fitName(m[1], next)
}

// fitName joins prefix+suffix keeping the result within 20 characters.
func fitName(prefix, suffix string) string {
	if len(prefix)+len(suffix) > 20 {
		prefix = prefix[:20-len(suffix)]
	}
	return prefix + suffix
}
