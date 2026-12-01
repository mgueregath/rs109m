package registry

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mgueregath/rs109m/app/internal/rs109"
)

func TestPersistAndOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "registry.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	after := &rs109.Fields{MMSI: 123456789, Name: "AFRICA-01"}
	t0 := time.Now().Add(-time.Hour)
	if _, err := s.Add(Entry{Time: t0, Action: "write", OK: true, After: after, Header: "0x28"}); err != nil {
		t.Fatal(err)
	}
	e2, err := s.Add(Entry{Action: "write", OK: false, Error: "boom"})
	if err != nil {
		t.Fatal(err)
	}

	s2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	list := s2.List()
	if len(list) != 2 || list[0].ID != e2.ID {
		t.Fatalf("expected newest first, got %+v", list)
	}
	if err := s2.SetNote(e2.ID, "lote 2"); err != nil {
		t.Fatal(err)
	}
	if err := s2.Delete(list[1].ID); err != nil {
		t.Fatal(err)
	}
	s3, _ := Open(path)
	l3 := s3.List()
	if len(l3) != 1 || l3[0].Note != "lote 2" {
		t.Fatalf("unexpected final state: %+v", l3)
	}
	if err := s3.Delete("nope"); err == nil {
		t.Fatal("deleting a missing id should fail")
	}
}

func TestCorruptFileIsBackedUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.List()) != 0 {
		t.Fatal("corrupt store should start empty")
	}
	if _, err := os.Stat(path + ".bak"); err != nil {
		t.Fatal("corrupt file was not backed up")
	}
}

func TestCSV(t *testing.T) {
	var buf bytes.Buffer
	err := WriteCSV(&buf, []Entry{{
		Time: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), Action: "write", OK: true, Verified: true,
		Header: "0x28", Port: "COM3", Changed: []string{"name"},
		After: &rs109.Fields{MMSI: 123456789, Name: "A,B \"C\"", IntervalSec: 120},
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "\xEF\xBB\xBF") {
		t.Error("missing BOM")
	}
	if !strings.Contains(out, `"A,B ""C"""`) {
		t.Errorf("name not escaped properly:\n%s", out)
	}
	if !strings.Contains(out, "123456789") || !strings.Contains(out, "2026-12-01 10:00:00") {
		t.Errorf("unexpected csv:\n%s", out)
	}
}
