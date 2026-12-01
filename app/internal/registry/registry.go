// Package registry keeps a persistent log of the buoys that were configured.
package registry

import (
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mgueregath/rs109m/app/internal/rs109"
)

// Entry is one logged operation on a buoy.
type Entry struct {
	ID       string        `json:"id"`
	Time     time.Time     `json:"time"`
	Action   string        `json:"action"` // "write" or "read"
	OK       bool          `json:"ok"`
	Port     string        `json:"port"`
	Header   string        `json:"header"` // command header accepted by the buoy, e.g. "0x28"
	Before   *rs109.Fields `json:"before,omitempty"`
	After    *rs109.Fields `json:"after,omitempty"`
	Changed  []string      `json:"changed,omitempty"`
	Verified bool          `json:"verified"`
	Error    string        `json:"error,omitempty"`
	Note     string        `json:"note,omitempty"`
}

// Store is a JSON file backed list of entries, safe for concurrent use.
type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

// DefaultPath returns <user config dir>/rs109m/registry.json.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "rs109m", "registry.json"), nil
}

// Open loads the store from path, creating the directory if needed. A missing
// file is not an error; a corrupt file is kept as <path>.bak and a fresh store
// is started.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return s, nil
	case err != nil:
		return nil, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(data, &s.entries); err != nil {
		_ = os.WriteFile(path+".bak", data, 0o644)
		s.entries = nil
	}
	return s, nil
}

// Path returns the file backing the store.
func (s *Store) Path() string { return s.path }

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *Store) save() error {
	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Add appends an entry (ID and Time are filled in when empty).
func (s *Store) Add(e Entry) (Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.ID == "" {
		e.ID = newID()
	}
	if e.Time.IsZero() {
		e.Time = time.Now()
	}
	s.entries = append(s.entries, e)
	return e, s.save()
}

// List returns all entries, newest first.
func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, len(s.entries))
	copy(out, s.entries)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	return out
}

// Delete removes the entry with the given ID.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.entries {
		if e.ID == id {
			s.entries = append(s.entries[:i], s.entries[i+1:]...)
			return s.save()
		}
	}
	return fmt.Errorf("entry %s not found", id)
}

// SetNote updates the free text note of an entry.
func (s *Store) SetNote(id, note string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.entries {
		if s.entries[i].ID == id {
			s.entries[i].Note = note
			return s.save()
		}
	}
	return fmt.Errorf("entry %s not found", id)
}

// WriteCSV writes the entries (newest first) as CSV with a UTF-8 BOM so that
// spreadsheets open it correctly.
func WriteCSV(w io.Writer, entries []Entry) error {
	if _, err := w.Write([]byte{0xEF, 0xBB, 0xBF}); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	header := []string{
		"time", "action", "ok", "verified", "port", "header",
		"mmsi", "name", "interval_s", "ship_type", "callsign",
		"vendor_id", "unit_model", "serial", "ref_a", "ref_b", "ref_c", "ref_d",
		"changed", "note", "error",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, e := range entries {
		f := e.After
		if f == nil {
			f = e.Before
		}
		row := []string{
			e.Time.Format("2006-01-02 15:04:05"), e.Action, strconv.FormatBool(e.OK),
			strconv.FormatBool(e.Verified), e.Port, e.Header,
		}
		if f != nil {
			row = append(row,
				strconv.FormatUint(uint64(f.MMSI), 10), f.Name, strconv.Itoa(f.IntervalSec),
				strconv.Itoa(f.ShipType), f.Callsign, f.VendorID, strconv.Itoa(f.UnitModel),
				strconv.Itoa(f.Serial), strconv.Itoa(f.RefA), strconv.Itoa(f.RefB),
				strconv.Itoa(f.RefC), strconv.Itoa(f.RefD))
		} else {
			row = append(row, make([]string, 12)...)
		}
		row = append(row, strings.Join(e.Changed, " "), e.Note, e.Error)
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
