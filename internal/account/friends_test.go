package account

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// people adds accounts without the slow hashing.
func people(s *Store, names ...string) {
	for _, n := range names {
		s.add(&account{ID: "id-" + n, Name: n, Sessions: map[string]int64{}})
	}
}

func list(s *Store, id string) string {
	var out []string
	for _, f := range s.Friends(id) {
		n := f.Name
		if f.Asks {
			n += " asks"
		}
		if f.Asked {
			n += " asked"
		}
		out = append(out, n)
	}
	return fmt.Sprint(out)
}

func TestFriends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	s, _ := Open(path)
	people(s, "Kay", "Kim", "ann")
	see := func(kay, kim string) {
		t.Helper()
		if a, b := list(s, "id-Kay"), list(s, "id-Kim"); a != kay || b != kim {
			t.Errorf("Kay has %s and Kim %s, not %s and %s", a, b, kay, kim)
		}
	}
	must := func(_ string, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(s.Befriend("id-Kay", " kim "))
	see("[Kim asked]", "[Kay asks]")
	for name, want := range map[string]error{"kim": errAsked, "KAY": errSelf, "nobody": errNobody} {
		if _, err := s.Befriend("id-Kay", name); err != want {
			t.Errorf("asking %s: %v", name, err)
		}
	}
	must(s.Unfriend("id-Kim", "Kay")) // no, thanks
	see("[]", "[]")
	must(s.Befriend("id-Kay", "Kim"))
	must(s.Befriend("id-Kim", "Kay")) // yes
	see("[Kim]", "[Kay]")
	if _, err := s.Befriend("id-Kay", "Kim"); err != errKnown {
		t.Errorf("friends asking again: %v", err)
	}
	must(s.Befriend("id-ann", "Kay"))
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	see("[ann asks Kim]", "[Kay]")
	must(s.Unfriend("id-Kay", "Kim"))
	see("[ann asks]", "[]")
}

func TestFriendsHaveLimits(t *testing.T) {
	s, _ := Open("")
	people(s, "Kay", "Late")
	for i := range maxFriends {
		n := fmt.Sprintf("fan%d", i)
		people(s, n)
		if _, err := s.Befriend("id-"+n, "Kay"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Befriend("id-Late", "Kay"); err != errFull {
		t.Errorf("one request too many: %v", err)
	}
	for i := range maxFriends {
		if _, err := s.Befriend("id-Kay", fmt.Sprintf("fan%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Befriend("id-Kay", "Late"); err != errMany {
		t.Errorf("one friend too many: %v", err)
	}
}

// What can't be written down hasn't happened.
func TestFriendsNotSaved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "gone")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s, _ := Open(filepath.Join(dir, "accounts.json"))
	people(s, "Kay", "Kim")
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Befriend("id-Kay", "Kim"); err == nil {
		t.Fatal("saved where there is no folder")
	}
	if len(s.Friends("id-Kay"))+len(s.Friends("id-Kim")) != 0 {
		t.Error("one of them believes it")
	}
}

func TestWithLeavesOldAlone(t *testing.T) {
	was := append(make([]string, 0, 8), "a", "b")
	_, _ = with(was, "c"), without(was, "a")
	if !slices.Equal(was[:3], []string{"a", "b", ""}) {
		t.Error(was[:3])
	}
}
