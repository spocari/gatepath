package stats

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sync"
)

// Store keeps matches in a file that only grows, a JSON object to a line:
// a patch before the first match played in it, and matches. Another program
// may add to it at the same time, as cmd/botmatch does.
type Store struct {
	path string // empty: only in memory

	mu      sync.Mutex
	read    int64 // how far into the file
	bad     int   // lines that made no sense
	patches []*Patch
	byID    map[string]*Patch
	matches []Match
	seen    map[string]bool // Patch and ID of matches
	words   map[string]string
	reports map[Filter][]byte // since the last match
}

type line struct {
	Patch *Patch `json:"patch,omitempty"`
	Match *Match `json:"match,omitempty"`
}

// Open reads a file, which need not exist yet. An empty path makes a store
// that is never written down.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	s.forget()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s, s.catchUp()
}

func (s *Store) forget() {
	s.read, s.bad, s.patches, s.matches = 0, 0, nil, nil
	s.byID, s.seen, s.words, s.reports = map[string]*Patch{}, map[string]bool{}, map[string]string{}, map[Filter][]byte{}
}

// catchUp takes in what is new in the file. s.mu is held.
func (s *Store) catchUp() error {
	if s.path == "" {
		return nil
	}
	f, err := os.Open(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		if s.read > 0 {
			s.forget()
		}
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < s.read {
		s.forget() // it is another file
	}
	if st.Size() == s.read {
		return nil
	}
	b, err := io.ReadAll(io.NewSectionReader(f, s.read, st.Size()-s.read))
	if err != nil {
		return err
	}
	b = b[:bytes.LastIndexByte(b, '\n')+1] // the rest is still being written
	s.read += int64(len(b))
	for l := range bytes.Lines(b) {
		if len(bytes.TrimSpace(l)) == 0 {
			continue
		}
		var x line
		if json.Unmarshal(l, &x) != nil || x.Patch == nil && x.Match == nil {
			s.bad++ // cut short by a crash; the others are none the worse
			continue
		}
		s.take(x)
	}
	return nil
}

func (s *Store) take(x line) {
	if p := x.Patch; p != nil && s.byID[p.ID] == nil {
		s.byID[p.ID] = p
		s.patches = append(s.patches, p)
		clear(s.reports)
	}
	m := x.Match
	if m == nil || m.Winner != 0 && m.Winner != 1 || s.byID[m.Patch] == nil || s.seen[m.Patch+" "+m.ID] {
		return
	}
	s.seen[m.Patch+" "+m.ID] = true
	// The same few words come in every match: keep each once.
	for _, w := range []*string{&m.Patch, &m.Map, &m.Mode} {
		*w = s.word(*w)
	}
	for i := range m.Seats {
		t := &m.Seats[i]
		t.Hero = s.word(t.Hero)
		for j := range t.Talents {
			t.Talents[j] = s.word(t.Talents[j])
		}
	}
	s.matches = append(s.matches, *m)
	clear(s.reports)
}

func (s *Store) word(w string) string {
	if k, ok := s.words[w]; ok {
		return k
	}
	s.words[w] = w
	return w
}

// Add writes matches of a patch down. Those nobody won, and those it has, are
// left out.
func (s *Store) Add(p *Patch, ms ...Match) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.catchUp(); err != nil {
		return err
	}
	var add []line
	if s.byID[p.ID] == nil {
		add = append(add, line{Patch: p})
	}
	for i := range ms {
		m := &ms[i]
		if m.Patch != p.ID {
			return fmt.Errorf("a match of patch %s, not %s", m.Patch, p.ID)
		}
		if (m.Winner == 0 || m.Winner == 1) && !s.seen[m.Patch+" "+m.ID] {
			add = append(add, line{Match: m})
		}
	}
	if s.path == "" {
		for _, x := range add {
			s.take(x)
		}
		return nil
	}
	var b bytes.Buffer
	for _, x := range add {
		if err := json.NewEncoder(&b).Encode(x); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(s.path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	out := b.Bytes()
	if st, err := f.Stat(); err == nil && st.Size() > 0 {
		last := []byte{0}
		if _, err := f.ReadAt(last, st.Size()-1); err == nil && last[0] != '\n' {
			out = append([]byte("\n"), out...) // after a line cut short
		}
	}
	if _, err := f.Write(out); err != nil { // at once, so that programs don't mix theirs
		return err
	}
	return s.catchUp()
}

// Size is how many matches there are, and how many lines made no sense.
func (s *Store) Size() (matches, bad int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.matches), s.bad
}
