// Package account keeps players' accounts: a name, a password, and which
// browsers are signed in.
//
// A browser already has a session, a random secret it made itself. Signing
// in ties that session to an account; nothing new is handed out. The file
// holds only hashes of sessions, passwords and recovery codes.
package account

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"gatepath/internal/jsonfile"
)

// Error is a mistake to tell the player about, in words for them.
type Error string

func (e Error) Error() string { return string(e) }

// Wrong reports whether it was a wrong password or code, which may be a guess.
func (e Error) Wrong() bool { return e == errWrong || e == errCode }

const (
	errName  = Error("A name has 3 to 16 letters, digits, - or _.")
	errPass  = Error("A password has 8 to 128 characters.")
	errTaken = Error("That name is taken.")
	errWrong = Error("That name and password don't match.")
	errCode  = Error("That name and recovery code don't match.")
	errBusy  = Error("Too many people are signing in. Try again in a moment.")
)

const (
	rounds      = 600_000 // of PBKDF2-SHA256, new passwords
	maxSessions = 10      // browsers signed in to an account at once
	keepFor     = 90 * 24 * time.Hour
)

type account struct {
	ID       string           `json:"id"` // stays the same whatever else changes; ratings go by it
	Name     string           `json:"name"`
	Salt     []byte           `json:"salt"`
	Rounds   int              `json:"rounds"`
	Pass     []byte           `json:"pass"`
	Recover  []byte           `json:"recover"`
	Sessions map[string]int64 `json:"sessions,omitempty"` // hash of a session, and when it was last seen
	Made     int64            `json:"made"`
	circle
}

// circle is who an account knows, all by id. See friends.go.
type circle struct {
	Friends []string `json:"friends,omitempty"`
	Asks    []string `json:"asks,omitempty"`  // they asked and wait for an answer
	Asked   []string `json:"asked,omitempty"` // the other end of that
}

// Store holds the accounts. It can be used from several goroutines.
type Store struct {
	path  string // empty: only in memory
	now   func() time.Time
	slots chan bool // hashing passwords is slow on purpose: this many at once

	mu     sync.Mutex
	byName map[string]*account // name in lower case
	byID   map[string]*account
	bySess map[string]*account
}

// add and drop keep the two ways to find an account in step.
func (s *Store) add(a *account) {
	s.byName[strings.ToLower(a.Name)], s.byID[a.ID] = a, a
}

func (s *Store) drop(a *account) {
	delete(s.byName, strings.ToLower(a.Name))
	delete(s.byID, a.ID)
}

// Open reads the accounts from a file, which need not exist yet. An empty
// path makes a store that is never written down.
func Open(path string) (*Store, error) {
	s := &Store{path: path, now: time.Now, slots: make(chan bool, 2), byName: map[string]*account{}, byID: map[string]*account{}, bySess: map[string]*account{}}
	if path == "" {
		return s, nil
	}
	var all []*account
	if err := jsonfile.Read(path, &all); err != nil {
		return nil, err
	}
	for _, a := range all {
		s.add(a)
		if a.Sessions == nil {
			a.Sessions = map[string]int64{}
		}
		for h, seen := range a.Sessions {
			if s.now().Sub(time.Unix(seen, 0)) > keepFor {
				delete(a.Sessions, h)
				continue
			}
			s.bySess[h] = a
		}
	}
	return s, nil
}

// save writes the accounts down. s.mu is held.
func (s *Store) save() error {
	if s.path == "" {
		return nil
	}
	all := make([]*account, 0, len(s.byName))
	for _, a := range s.byName {
		all = append(all, a)
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return jsonfile.Write(s.path, b)
}

func digest(kind, s string) []byte {
	h := sha256.Sum256([]byte("gatepath " + kind + " " + s))
	return h[:]
}

func sessionKey(session string) string { return hex.EncodeToString(digest("session", session)) }

// stretch hashes a password, waiting its turn.
func (s *Store) stretch(ctx context.Context, pass string, salt []byte, n int) ([]byte, error) {
	select {
	case s.slots <- true:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, errBusy
	case <-time.After(5 * time.Second):
		return nil, errBusy
	}
	return pbkdf2.Key(sha256.New, pass, salt, n, 32)
}

func checkName(n string) error {
	if len(n) < 3 || len(n) > 16 {
		return errName
	}
	for _, r := range n {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return errName
		}
	}
	return nil
}

func checkPass(p string) error {
	if n := utf8.RuneCountInString(p); n < 8 || n > 128 || !utf8.ValidString(p) {
		return errPass
	}
	return nil
}

// newCode makes a recovery code: 80 bits, in letters that can't be mistaken
// for each other.
func newCode() (string, []byte) {
	const letters = "ACDEFHJKMNPRTWXY"
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%5 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(letters[x&15])
	}
	return sb.String(), digest("recover", plainCode(sb.String()))
}

// plainCode takes a code as people type it.
func plainCode(c string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r
		}
		return -1
	}, strings.ToUpper(c))
}

// Who says whose session it is.
func (s *Store) Who(session string) (id, name string, ok bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := sessionKey(session)
	a := s.bySess[h]
	if a == nil {
		return "", "", false
	}
	if now := s.now(); now.Sub(time.Unix(a.Sessions[h], 0)) > 24*time.Hour { // once a day will do
		a.Sessions[h] = now.Unix()
		_ = s.save() // no harm if it fails: it is tried again tomorrow
	}
	return a.ID, a.Name, true
}

// Taken reports whether a name has an account.
func (s *Store) Taken(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.byName[strings.ToLower(name)] != nil
}

// tie signs a session in. s.mu is held.
func (s *Store) tie(a *account, session string) {
	h := sessionKey(session)
	if was := s.bySess[h]; was != nil {
		delete(was.Sessions, h)
	}
	for len(a.Sessions) >= maxSessions { // the one unseen for longest goes
		old := ""
		for k, t := range a.Sessions {
			if old == "" || t < a.Sessions[old] {
				old = k
			}
		}
		delete(a.Sessions, old)
		delete(s.bySess, old)
	}
	a.Sessions[h] = s.now().Unix()
	s.bySess[h] = a
}

// Register makes an account and signs the session in. The recovery code is
// shown once: only its hash is kept.
func (s *Store) Register(ctx context.Context, session, name, pass string) (id, code string, err error) {
	if err := checkName(name); err != nil {
		return "", "", err
	}
	if err := checkPass(pass); err != nil {
		return "", "", err
	}
	if s.Taken(name) {
		return "", "", errTaken
	}
	a := &account{Name: name, Salt: make([]byte, 16), Rounds: rounds, Sessions: map[string]int64{}, Made: s.now().Unix()}
	_, _ = rand.Read(a.Salt)
	var b [16]byte
	_, _ = rand.Read(b[:])
	a.ID = hex.EncodeToString(b[:])
	if a.Pass, err = s.stretch(ctx, pass, a.Salt, a.Rounds); err != nil {
		return "", "", err
	}
	code, a.Recover = newCode()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byName[strings.ToLower(name)] != nil { // somebody was quicker
		return "", "", errTaken
	}
	s.add(a)
	s.tie(a, session)
	if err := s.save(); err != nil {
		// Not kept, so not made.
		s.drop(a)
		delete(s.bySess, sessionKey(session))
		return "", "", err
	}
	return a.ID, code, nil
}

// Login signs a session in.
func (s *Store) Login(ctx context.Context, session, name, pass string) error {
	s.mu.Lock()
	a := s.byName[strings.ToLower(name)]
	salt, n, want := make([]byte, 16), rounds, make([]byte, 32)
	if a != nil {
		salt, n, want = a.Salt, a.Rounds, a.Pass
	}
	s.mu.Unlock()
	if len(pass) > 1024 {
		return errWrong
	}
	// An unknown name takes as long as a wrong password.
	got, err := s.stretch(ctx, pass, salt, n)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare(got, want) != 1 || a == nil {
		return errWrong
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if subtle.ConstantTimeCompare(a.Pass, want) != 1 { // changed meanwhile
		return errWrong
	}
	s.tie(a, session)
	return s.save()
}

// Logout signs a session out.
func (s *Store) Logout(session string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := sessionKey(session)
	a := s.bySess[h]
	if a == nil {
		return nil
	}
	delete(a.Sessions, h)
	delete(s.bySess, h)
	return s.save()
}

// Reset sets a new password with the recovery code, signs every other
// browser out, and gives a new code, as the old one is used up.
func (s *Store) Reset(ctx context.Context, session, name, code, pass string) (string, error) {
	if err := checkPass(pass); err != nil {
		return "", err
	}
	good := func() *account {
		a := s.byName[strings.ToLower(name)]
		if a == nil || subtle.ConstantTimeCompare(digest("recover", plainCode(code)), a.Recover) != 1 {
			return nil
		}
		return a
	}
	s.mu.Lock()
	a := good()
	s.mu.Unlock()
	if a == nil {
		return "", errCode
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt)
	p, err := s.stretch(ctx, pass, salt, rounds)
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if good() != a { // used meanwhile
		return "", errCode
	}
	next, h := newCode()
	a.Salt, a.Rounds, a.Pass, a.Recover = salt, rounds, p, h
	for k := range a.Sessions {
		delete(s.bySess, k)
	}
	a.Sessions = map[string]int64{}
	s.tie(a, session)
	return next, s.save()
}
