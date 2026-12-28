package play

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/lobby"
	"gatepath/internal/proto"
)

func TestAccount(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	lobby.New(lobby.Config{Set: set}).Routes(mux)
	srv := httptest.NewServer(mux)
	defer srv.Close()
	mine, other := proto.NewSession(), proto.NewSession()

	code, err := account(srv.URL, mine, "register", " Kay ", "", "correct horse")
	if err != nil || code == "" {
		t.Fatalf("register: %q, %v", code, err)
	}
	if _, err := account(srv.URL, other, "login", "kay", "", "wrong horse"); err == nil || err.Error() == cantReach {
		t.Errorf("a wrong password: %v", err)
	}
	if _, err := account(srv.URL, other, "login", "kay", "", "correct horse"); err != nil {
		t.Error(err)
	}
	if again, err := account(srv.URL, other, "reset", "Kay", code, "battery staple"); err != nil || again == "" || again == code {
		t.Errorf("reset: %q, %v", again, err)
	}
	if _, err := account(srv.URL, other, "logout", "", "", ""); err != nil {
		t.Error(err)
	}
	srv.Close()
	if _, err := account(srv.URL, other, "login", "kay", "", "battery staple"); err == nil || err.Error() != cantReach {
		t.Errorf("no server: %v", err)
	}
}

// An answer goes to the box it was written in, once.
func TestAnswer(t *testing.T) {
	var s shell
	var got string
	s.asked, s.then = 2, func(x string) { got += x }
	s.later(1, "old")
	s.later(2, "new")
	s.later(2, "again")
	for _, f := range s.ready {
		f()
	}
	if got != "new" {
		t.Errorf("got %q", got)
	}
}
