package account

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var ctx = context.Background()

func TestAccount(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "accounts.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	const phone, desk, thief = "phone-session-0001", "desk-session-00001", "thief-session-0001"
	id, code, err := s.Register(ctx, phone, "Kay", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Register(ctx, desk, "KAY", "another password"); err != errTaken {
		t.Errorf("the same name again: %v", err)
	}
	if err := s.Login(ctx, desk, "kay", "wrong horse"); err != errWrong {
		t.Errorf("a wrong password: %v", err)
	}
	if err := s.Login(ctx, desk, "nobody", "correct horse"); err != errWrong {
		t.Errorf("an unknown name: %v", err)
	}
	if err := s.Login(ctx, desk, "kay", "correct horse"); err != nil {
		t.Fatal(err)
	}

	// All of it outlives the program, and none of it is there to read.
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{phone, desk} {
		if i, n, ok := s.Who(x); !ok || i != id || n != "Kay" {
			t.Errorf("%s is %q %q %v", x, i, n, ok)
		}
	}
	b, _ := os.ReadFile(path)
	for _, x := range []string{phone, desk, "correct horse", code, plainCode(code)} {
		if strings.Contains(string(b), x) {
			t.Errorf("the file has %q in it", x)
		}
	}
	if st, _ := os.Stat(path); st.Mode().Perm()&0o077 != 0 {
		t.Errorf("others can read the file: %v", st.Mode())
	}

	if err := s.Logout(phone); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := s.Who(phone); ok {
		t.Error("still signed in after signing out")
	}

	// Recovery, typed carelessly.
	if _, err := s.Reset(ctx, thief, "kay", "AAAAA-AAAAA-AAAAA-AAAAA", "new password"); err != errCode {
		t.Errorf("a wrong code: %v", err)
	}
	next, err := s.Reset(ctx, phone, "kay", strings.ToLower(strings.ReplaceAll(code, "-", " ")), "new password")
	if err != nil || next == code {
		t.Fatalf("recovery: %q, %v", next, err)
	}
	if _, _, ok := s.Who(desk); ok {
		t.Error("recovery left another browser signed in")
	}
	if _, _, ok := s.Who(phone); !ok {
		t.Error("recovery didn't sign this browser in")
	}
	if _, err := s.Reset(ctx, thief, "kay", code, "new password"); err != errCode {
		t.Errorf("the code worked twice: %v", err)
	}
	if err := s.Login(ctx, desk, "kay", "correct horse"); err != errWrong {
		t.Errorf("the old password: %v", err)
	}
	if err := s.Login(ctx, desk, "kay", "new password"); err != nil {
		t.Errorf("the new password: %v", err)
	}
}

func TestRefused(t *testing.T) {
	s, _ := Open("")
	for _, n := range []string{"", "ab", "has space", "seventeen-letters", "<b>x</b>", "Kау"} { // the last in Cyrillic
		if _, _, err := s.Register(ctx, "s", n, "good password"); err != errName {
			t.Errorf("name %q: %v", n, err)
		}
	}
	for _, p := range []string{"", "seven77", strings.Repeat("x", 129), "bad\xff\xff\xffbytes"} {
		if _, _, err := s.Register(ctx, "s", "Kay", p); err != errPass {
			t.Errorf("password %q: %v", p, err)
		}
	}
}

func TestSessionsEnd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	s, _ := Open(path)
	clock := time.Now()
	s.now = func() time.Time { return clock }
	a := &account{ID: "1", Name: "Kay", Sessions: map[string]int64{}}
	s.byName["kay"] = a
	for i := range maxSessions + 1 {
		clock = clock.Add(time.Minute)
		s.tie(a, fmt.Sprint(i))
	}
	if _, _, ok := s.Who("0"); ok || len(a.Sessions) != maxSessions {
		t.Errorf("%d browsers signed in, the first still: %v", len(a.Sessions), ok)
	}
	for h := range a.Sessions {
		a.Sessions[h] = time.Now().Add(-keepFor - time.Hour).Unix()
	}
	a.Sessions[sessionKey("5")] = time.Now().Unix()
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	s, _ = Open(path)
	if _, _, ok := s.Who("5"); !ok || len(s.bySess) != 1 {
		t.Errorf("%d sessions after a long time", len(s.bySess))
	}
}
