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

	"nextbox/internal/i18n"
)

// Store keeps the records as files in Dir: <id>.json, and beside it
// <id>.txt when the core's tasks of that time were taken.
type Store struct {
	Dir string
	mu  sync.Mutex // one file is written at a time
}

var idForm = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}$`)

func (s *Store) path(id, ext string) (string, error) {
	if !idForm.MatchString(id) {
		return "", errors.New("stall: bad record id")
	}
	return filepath.Join(s.Dir, id+ext), nil
}

// Save writes r. mu, when given, is held while r is read. Reading and
// writing are one step: of two writers of one record, the one that read it
// later writes later, and the file never holds the older state. (Nothing
// takes the two locks the other way round.)
func (s *Store) Save(r *Record, mu sync.Locker) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return s.write(p, b)
}

// write puts b into the file p by way of a file beside it. A record is
// written several times while its stall lasts: one that is being read, or
// that the program does not get to finish writing, stays whole. s.mu is held.
func (s *Store) write(p string, b []byte) error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(tmp)
		return err
	}
	// (Windows does not replace a file somebody is reading at this moment:
	// the reader is done in no time)
	for try := 0; ; try++ {
		if err = os.Rename(tmp, p); err == nil || try == 4 {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// CloseInterrupted ends the records that have no end: the program went away
// while their stall lasted (it was closed, it crashed, the machine went
// down), and nobody is left to end them. Called once, before a monitor
// writes into Dir. It also removes what such an exit left lying about.
func (s *Store) CloseInterrupted() {
	for _, id := range s.ids() {
		r, err := s.Load(id)
		if err != nil || r.Start == 0 || r.End != 0 {
			continue
		}
		// (the last moment it is known to have lasted: its last writing)
		r.End = r.Start + int64(r.Seconds)
		for _, p := range r.Probes {
			r.End = max(r.End, p.At)
		}
		r.Seconds = int(r.End - r.Start)
		r.Dur = Duration(r.Seconds)
		r.Interrupted, r.EndedBy = true, i18n.T("程序退出时还没恢复")
		if r.Verdict == "" {
			r.Verdict, r.Label = VerdictUnknown, VerdictName(VerdictUnknown)
			r.Text, r.NoReport = i18n.T("还没来得及判断原因就结束了。"), true
		}
		s.Save(r, nil)
	}
	s.sweep()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.write(p, []byte(text))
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

// sweep removes the files that belong to no record: the core's tasks of a
// record that is gone or was never written, and what a writing that was cut
// short left behind.
func (s *Store) sweep() {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, _ := os.ReadDir(s.Dir)
	for _, e := range entries {
		name := e.Name()
		id, isText := strings.CutSuffix(name, ".txt")
		switch {
		case strings.HasSuffix(name, ".tmp") && idForm.MatchString(name[:min(len(name), 15)]):
		case isText && idForm.MatchString(id):
			if _, err := os.Stat(filepath.Join(s.Dir, id+".json")); err == nil {
				continue
			}
		default:
			continue // not ours
		}
		os.Remove(filepath.Join(s.Dir, name))
	}
}

// Clear removes every record. (While a monitor runs on Dir, its Clear is
// the one to call: it knows of the stall that is going on.)
func (s *Store) Clear() { s.clear("") }

// clear removes every record but keep.
func (s *Store) clear(keep string) {
	for _, id := range s.ids() {
		if id != keep {
			s.remove(id)
		}
	}
	s.sweep()
}

// Prune keeps the newest keep records, and none older than maxAge.
func (s *Store) Prune(keep int, maxAge time.Duration, now time.Time) {
	oldest := now.Add(-maxAge).Format("20060102-150405")
	for i, id := range s.ids() {
		if i >= keep || id < oldest {
			s.remove(id)
		}
	}
	s.sweep()
}
