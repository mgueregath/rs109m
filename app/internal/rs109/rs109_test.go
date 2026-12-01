package rs109

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

// testBlock is a synthetic configuration block (decoded with rs109m.py:
// callsign B012345, vendor AIS, model 1, serial 74, interval 120 s, type 30,
// A/B/C/D = 2/8/0/7). MMSI and name are made up.
func testBlock() []byte {
	b := make([]byte, 0, ConfigLen)
	b = append(b, 0x04, 0x15, 0xcd, 0x5b, 0x07) // interval + MMSI 123456789
	name := []byte("TEST BUOY           ")      // 20 bytes
	b = append(b, name...)
	b = append(b, 0x4a, 0x00, 0x10, 0x53, 0x12, 0x00, 0x1e) // serial/model/vendor/type
	b = append(b, 0x35, 0x3d, 0xcb, 0x31, 0x2c, 0x00)       // callsign
	b = append(b, 0x00, 0x40, 0x80, 0x07)                   // refs
	for len(b) < ConfigLen {
		b = append(b, 0xff)
	}
	return b
}

func TestDecode(t *testing.T) {
	f := FromBytes(testBlock()).Fields()
	want := Fields{
		MMSI: 123456789, Name: "TEST BUOY", IntervalSec: 120, ShipType: 30,
		Callsign: "B012345", VendorID: "AIS", UnitModel: 1, Serial: 74,
		RefA: 2, RefB: 8, RefC: 0, RefD: 7,
	}
	if f != want {
		t.Fatalf("decode mismatch\n got %+v\nwant %+v", f, want)
	}
}

func TestRoundTripAndPreservation(t *testing.T) {
	base := FromBytes(testBlock())
	tests := []struct {
		key string
		set func(*Fields)
	}{
		{"mmsi", func(f *Fields) { f.MMSI = 987654321 }},
		{"name", func(f *Fields) { f.Name = "africa-01" }},
		{"intervalSec", func(f *Fields) { f.IntervalSec = 600 }},
		{"shipType", func(f *Fields) { f.ShipType = 36 }},
		{"callsign", func(f *Fields) { f.Callsign = "ab1" }},
		{"vendorId", func(f *Fields) { f.VendorID = "XYZ" }},
		{"unitModel", func(f *Fields) { f.UnitModel = 9 }},
		{"serial", func(f *Fields) { f.Serial = 1048575 }},
		{"refA", func(f *Fields) { f.RefA = 511 }},
		{"refB", func(f *Fields) { f.RefB = 511 }},
		{"refC", func(f *Fields) { f.RefC = 63 }},
		{"refD", func(f *Fields) { f.RefD = 63 }},
	}
	for _, tc := range tests {
		t.Run(tc.key, func(t *testing.T) {
			c := base.Clone()
			f := c.Fields()
			tc.set(&f)
			if err := c.Apply(f, []string{tc.key}); err != nil {
				t.Fatal(err)
			}
			got := c.Fields()
			want := f
			if tc.key == "name" {
				want.Name = "AFRICA-01"
			}
			if tc.key == "callsign" {
				want.Callsign = "AB1"
			}
			if got != want {
				t.Fatalf("round trip\n got %+v\nwant %+v", got, want)
			}
			// every other field must be untouched
			orig := base.Fields()
			for _, k := range Diff(orig, got) {
				if k != tc.key {
					t.Fatalf("field %q changed while setting %q", k, tc.key)
				}
			}
		})
	}
}

func TestReferencesAreIndependent(t *testing.T) {
	c := Default()
	f := c.Fields()
	f.RefA, f.RefB, f.RefC, f.RefD = 511, 0, 63, 0
	if err := c.Apply(f, []string{"refA", "refB", "refC", "refD"}); err != nil {
		t.Fatal(err)
	}
	f.RefA, f.RefB, f.RefC, f.RefD = 0, 511, 0, 63
	if err := c.Apply(f, []string{"refA", "refB", "refC", "refD"}); err != nil {
		t.Fatal(err)
	}
	got := c.Fields()
	if got.RefA != 0 || got.RefB != 511 || got.RefC != 0 || got.RefD != 63 {
		t.Fatalf("references leak into each other: %+v", got)
	}
}

func TestEmptyCallsign(t *testing.T) {
	c := FromBytes(testBlock())
	f := c.Fields()
	f.Callsign = ""
	if err := c.Apply(f, []string{"callsign"}); err != nil {
		t.Fatal(err)
	}
	if got := c.Fields().Callsign; got != "" {
		t.Fatalf("empty callsign decoded as %q", got)
	}
}

func TestValidation(t *testing.T) {
	bad := []struct {
		key string
		f   Fields
	}{
		{"mmsi", Fields{MMSI: 12345}},
		{"name", Fields{Name: ""}},
		{"name", Fields{Name: "THIS NAME IS DEFINITELY TOO LONG"}},
		{"intervalSec", Fields{IntervalSec: 45}},
		{"intervalSec", Fields{IntervalSec: 900}},
		{"callsign", Fields{Callsign: "TOOLONGCS"}},
		{"vendorId", Fields{VendorID: "AB"}},
		{"unitModel", Fields{UnitModel: 16}},
		{"refA", Fields{RefA: 512}},
		{"refC", Fields{RefC: 64}},
	}
	for _, tc := range bad {
		if e := ValidateField(tc.key, tc.f); e == "" {
			t.Errorf("%s with %+v should be invalid", tc.key, tc.f)
		}
	}
	c := Default()
	if err := c.Apply(Fields{MMSI: 1}, []string{"mmsi"}); err == nil {
		t.Error("Apply accepted an invalid MMSI")
	}
}

func TestNextName(t *testing.T) {
	cases := map[string]string{
		"AFRICA-01":            "AFRICA-02",
		"africa-09":            "AFRICA-10",
		"BALIZA-DM-07":         "BALIZA-DM-08",
		"DM-9":                 "DM-10",
		"ABC":                  "ABC-01",
		"A1234567890123456789": "A1234567890123456790",
		"":                     "",
	}
	for in, want := range cases {
		if got := NextName(in); got != want {
			t.Errorf("NextName(%q) = %q, want %q", in, got, want)
		}
	}
	if got := NextName("ABCDEFGHIJKLMNOPQRST"); len(got) > 20 {
		t.Errorf("NextName overflowed 20 chars: %q", got)
	}
}

// ---- fake buoy ----

type fakeBuoy struct {
	header   Header // header accepted for init/password commands
	password string // "" = none
	silent   bool   // never answers
	alwaysER bool   // answers ER to everything (unknown firmware)
	mem      []byte
	rx       []byte
	timeout  time.Duration
}

func newFake(h Header) *fakeBuoy {
	return &fakeBuoy{header: h, mem: testBlock()}
}

func (f *fakeBuoy) SetReadTimeout(d time.Duration) error { f.timeout = d; return nil }
func (f *fakeBuoy) ResetInputBuffer() error              { f.rx = nil; return nil }
func (f *fakeBuoy) Close() error                         { return nil }
func (f *fakeBuoy) Read(p []byte) (int, error) {
	if len(f.rx) == 0 {
		time.Sleep(time.Millisecond) // do not really wait the timeout in tests
		return 0, nil
	}
	n := copy(p, f.rx)
	f.rx = f.rx[n:]
	return n, nil
}

func (f *fakeBuoy) Write(p []byte) (int, error) {
	if f.silent {
		return len(p), nil
	}
	if f.alwaysER {
		f.rx = append(f.rx, 'E', 'R')
		return len(p), nil
	}
	switch {
	case len(p) >= 4 && p[1] == 0x01 && p[2] == 0x42:
		if Header(p[0]) != f.header {
			f.rx = append(f.rx, 'E', 'R')
			break
		}
		pw := ""
		if p[3] == 6 && len(p) >= 10 {
			pw = string(p[4:10])
		}
		if f.password != "" && pw != f.password {
			f.rx = append(f.rx, 0x95, 0x21)
			break
		}
		f.rx = append(f.rx, 0x95, 0x20)
	case len(p) == 2 && p[0] == 0x51:
		f.rx = append(f.rx, 0x25, p[1])
		f.rx = append(f.rx, f.mem[:p[1]]...)
	case len(p) >= 2 && p[0] == 0x55:
		n := int(p[1])
		if len(p) == 2+n {
			copy(f.mem, p[2:])
			f.rx = append(f.rx, 0x75, p[1])
		}
	}
	return len(p), nil
}

func TestInitNewAndOldFirmware(t *testing.T) {
	for _, h := range []Header{HeaderNew, HeaderOld} {
		f := newFake(h)
		r := TryInit(f, "", 20*time.Millisecond)
		if r.Err != nil || r.Header != h {
			t.Fatalf("header %v: %+v", h, r)
		}
	}
}

func TestInitErrors(t *testing.T) {
	silent := newFake(HeaderNew)
	silent.silent = true
	if r := TryInit(silent, "", 5*time.Millisecond); !errors.Is(r.Err, ErrNoResponse) {
		t.Errorf("silent: %v", r.Err)
	}
	er := newFake(HeaderNew)
	er.alwaysER = true
	if r := TryInit(er, "", 5*time.Millisecond); !errors.Is(r.Err, ErrRejected) {
		t.Errorf("ER: %v", r.Err)
	}
	locked := newFake(HeaderNew)
	locked.password = "123456"
	if r := TryInit(locked, "", 5*time.Millisecond); !errors.Is(r.Err, ErrBadPassword) {
		t.Errorf("locked without password: %v", r.Err)
	}
	if r := TryInit(locked, "123456", 5*time.Millisecond); r.Err != nil {
		t.Errorf("locked with right password: %v", r.Err)
	}
	if r := TryInit(locked, "111111", 5*time.Millisecond); !errors.Is(r.Err, ErrBadPassword) {
		t.Errorf("locked with wrong password: %v", r.Err)
	}
}

func TestReadWrite(t *testing.T) {
	f := newFake(HeaderNew)
	if r := TryInit(f, "", 20*time.Millisecond); r.Err != nil {
		t.Fatal(r.Err)
	}
	cfg, err := ReadConfig(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(cfg.Bytes(ConfigLen), testBlock()) {
		t.Fatal("read data differs from device memory")
	}
	fl := cfg.Fields()
	fl.Name = "AFRICA-01"
	if err := cfg.Apply(fl, []string{"name"}); err != nil {
		t.Fatal(err)
	}
	if err := WriteConfig(f, cfg, 0); err != nil {
		t.Fatal(err)
	}
	again, err := ReadConfig(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.Fields().Name; got != "AFRICA-01" {
		t.Fatalf("name after write = %q", got)
	}
}
