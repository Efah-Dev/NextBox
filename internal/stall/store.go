package stall

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store keeps the records as files in Dir: <id>.json, and beside it
// <id>.txt when the core's tasks of that time were taken.
type Store struct {
	Dir string
}

var idForm = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}$`)

func (s *Store) path(id, ext string) (string, error) {
	if !idForm.MatchString(id) {
		return "", errors.New("stall: bad record id")
	}
	return filepath.Join(s.Dir, id+ext), nil
}

// Save writes r. mu, when given, is held while r is read.
func (s *Store) Save(r *Record, mu sync.Locker) error {
	if mu != nil {
		mu.Lock()
	}
	id := r.ID
	b, err := json.MarshalIndent(r, "", " ")
	if mu != nil {
		mu.Unlock()
	}
	if err != nil {
		return err
	}
	p, err := s.path(id, ".json")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o600)
}

// Load reads one record.
func (s *Store) Load(id string) (*Record, error) {
	p, err := s.path(id, ".json")
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	r := &Record{}
	if err := json.Unmarshal(b, r); err != nil {
		return nil, err
	}
	return r, nil
}

// List gives the records, the newest first.
func (s *Store) List() []Brief {
	out := []Brief{}
	for _, id := range s.ids() {
		if r, err := s.Load(id); err == nil && r.Start != 0 {
			out = append(out, r.Brief())
		}
	}
	return out
}

// ids are the records there are, the newest first.
func (s *Store) ids() []string {
	entries, _ := os.ReadDir(s.Dir)
	var ids []string
	for _, e := range entries {
		if id, ok := strings.CutSuffix(e.Name(), ".json"); ok && idForm.MatchString(id) {
			ids = append(ids, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids
}

// SaveSnapshot keeps the core's tasks for the record id.
func (s *Store) SaveSnapshot(id, text string) error {
	p, err := s.path(id, ".txt")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(text), 0o600)
}

// Snapshot reads them back.
func (s *Store) Snapshot(id string) ([]byte, error) {
	p, err := s.path(id, ".txt")
	if err != nil {
		return nil, err
	}
	return os.ReadFile(p)
}

func (s *Store) remove(id string) {
	for _, ext := range []string{".json", ".txt"} {
		if p, err := s.path(id, ext); err == nil {
			os.Remove(p)
		}
	}
}

// Clear removes every record.
func (s *Store) Clear() {
	for _, id := range s.ids() {
		s.remove(id)
	}
}

// Prune keeps the newest keep records, and none older than maxAge.
func (s *Store) Prune(keep int, maxAge time.Duration, now time.Time) {
	oldest := now.Add(-maxAge).Format("20060102-150405")
	for i, id := range s.ids() {
		if i >= keep || id < oldest {
			s.remove(id)
		}
	}
}
