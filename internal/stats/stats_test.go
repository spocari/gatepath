package stats

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/maps"
)

func load(t *testing.T) *data.Set {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func patchOf(t *testing.T, set *data.Set, m fs.FS) *Patch {
	t.Helper()
	p, err := PatchOf(set, m)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A patch changes with its numbers, maps and name, not with its words or
// with how Git ends lines.
func TestPatchOf(t *testing.T) {
	was := patchOf(t, load(t), maps.FS)
	change := func(f func(*data.Set)) string {
		s := load(t)
		f(s)
		return patchOf(t, s, maps.FS).ID
	}
	if id := change(func(s *data.Set) { s.Heroes[0].Name, s.Heroes[0].Tiers[0][0].Text = "X", "Y" }); id != was.ID {
		t.Error("new words made a new patch")
	}
	for what, f := range map[string]func(*data.Set){
		"a hero's health": func(s *data.Set) { s.Heroes[0].Stats.Health++ },
		"a rule":          func(s *data.Set) { s.Rules.XPPassive++ },
		"a creep":         func(s *data.Set) { s.Units[0].Sight++ },
		"the name":        func(s *data.Set) { s.Patch = "other" },
		"the order of options": func(s *data.Set) {
			o := s.Heroes[0].Tiers[0]
			o[0], o[1] = o[1], o[0]
		},
	} {
		if change(f) == was.ID {
			t.Errorf("%s changed, and the patch didn't", what)
		}
	}
	other := func(f func(string) string) string {
		m := fstest.MapFS{}
		for _, id := range mapfile.List(maps.FS) {
			es, _ := fs.ReadDir(maps.FS, id)
			for _, e := range es {
				b, err := fs.ReadFile(maps.FS, id+"/"+e.Name())
				if err != nil {
					t.Fatal(err)
				}
				m[id+"/"+e.Name()] = &fstest.MapFile{Data: []byte(f(string(b)))}
			}
		}
		return patchOf(t, load(t), m).ID
	}
	unix := func(s string) string { return strings.ReplaceAll(s, "\r", "") }
	if a, b := other(unix), other(func(s string) string { return strings.ReplaceAll(unix(s), "\n", "\r\n") }); a != was.ID || b != was.ID {
		t.Errorf("line ends made a new patch: %s, %s, %s", was.ID, a, b)
	}
	if other(func(s string) string { return s + "\n " }) == was.ID {
		t.Error("a map changed, and the patch didn't")
	}
}

func small(id string) *Patch {
	return &Patch{ID: id, Name: id, Maps: []Map{{"m", "Em"}, {"o", "Oh"}}, Heroes: []Hero{
		{ID: "a", Name: "A", Tiers: []Tier{
			{Level: 2, Options: []Option{{ID: "a1"}, {ID: "a2"}}},
			{Level: 6, Options: []Option{{ID: "u1"}, {ID: "u2"}}},
			{Level: 12, Options: []Option{{ID: "f1", Needs: "u1"}, {ID: "f2", Needs: "u2"}, {ID: "x"}}}}},
		{ID: "b", Name: "B"}}}
}

func game(id, patch, where string, winner int, seats ...Seat) Match {
	return Match{ID: id, Patch: patch, Map: where, Mode: Queue, When: 100, Seconds: 60, Winner: winner, Seats: seats}
}

func TestReport(t *testing.T) {
	s, _ := Open("")
	p := small("1")
	err := s.Add(p,
		game("1", "1", "m", 0, Seat{Team: 0, Hero: "a", Talents: []string{"a1", "u1", "f1"}}, Seat{Team: 1, Hero: "b", Bot: true}),
		game("2", "1", "m", 1, Seat{Team: 0, Hero: "a", Talents: []string{"a1", "u2", "x"}}, Seat{Team: 1, Hero: "b", Left: true}),
		game("3", "1", "o", 1, Seat{Team: 0, Hero: "a", Talents: []string{"a2"}}, Seat{Team: 1, Hero: "a"}),
		game("4", "1", "o", -1, Seat{Hero: "a"}),
		game("3", "1", "o", 1, Seat{Hero: "a"}))
	if err != nil {
		t.Fatal(err)
	}
	r := s.Report(Filter{})
	if r.Matches != 3 {
		t.Errorf("%d matches: one was won by nobody and one is there twice", r.Matches)
	}
	if a := r.Rows[0]; a.Tally != (Tally{4, 2}) || *a.Maps["m"] != (Tally{2, 1}) || *a.Against["b"] != (Tally{2, 1}) || *a.Against["a"] != (Tally{2, 1}) || len(a.With) != 0 {
		t.Errorf("hero a: %+v", a)
	}
	want := map[string]Taken{
		"a1": {Tally{2, 1}, Tally{3, 1}}, "a2": {Tally{1, 0}, Tally{3, 1}},
		"u1": {Tally{1, 1}, Tally{2, 1}}, "u2": {Tally{1, 0}, Tally{2, 1}},
		"f1": {Tally{1, 1}, Tally{1, 1}}, "f2": {Tally{0, 0}, Tally{1, 0}}, // each only offered to one of the two
		"x": {Tally{1, 0}, Tally{2, 1}},
	}
	for _, x := range r.Talents {
		if x.Taken != want[x.ID] {
			t.Errorf("%s: %+v, not %+v", x.ID, x.Taken, want[x.ID])
		}
		delete(want, x.ID)
	}
	if len(want) > 0 {
		t.Errorf("no row for %v", want)
	}
	for f, n := range map[Filter][2]int{
		{Who: "people"}: {3, 4}, {Who: "bots"}: {1, 1}, {Map: "o"}: {1, 2}, {Mode: Custom}: {0, 0}, {Patch: "2"}: {0, 0},
	} {
		r, picks := s.Report(f), 0
		for _, x := range r.Rows {
			picks += x.N
		}
		if r.Matches != n[0] || picks != n[1] {
			t.Errorf("%+v: %d matches and %d picks, not %v", f, r.Matches, picks, n)
		}
	}
}

// An old patch keeps its numbers and its names when a new one comes.
func TestHistory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.jsonl")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old, now := small("1"), small("2")
	now.Heroes[0].Name = "New A"
	now.Heroes[0].Tiers[0].Options[1] = Option{ID: "a3"}
	a := game("1", "1", "m", 0, Seat{Hero: "a", Talents: []string{"a2"}})
	b := game("1", "2", "m", 1, Seat{Hero: "a", Talents: []string{"a3"}})
	b.When = 200
	if err := s.Add(old, a); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(now, b); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	r := s.Report(Filter{Patch: "2"})
	if len(r.Patches) != 2 || r.Patches[0].ID != "2" || *r.Patches[1].Heroes["a"] != (Tally{1, 1}) || r.Patches[1].Talents["a/a2"].N != 1 || r.Patches[0].Talents["a/a2"] != nil {
		t.Errorf("%+v", r.Patches)
	}
	if r.Matches != 1 || r.Rows[0].Tally != (Tally{1, 0}) {
		t.Errorf("patch 2: %+v", r.Rows[0])
	}
	if o := s.Report(Filter{Patch: "1"}).Heroes[0]; o.Name != "A" || o.Tiers[0].Options[1].ID != "a2" {
		t.Errorf("patch 1 has %+v", o)
	}
	if o := r.Every[0]; o.Name != "New A" || len(o.Tiers[0].Options) != 3 {
		t.Errorf("all patches have %+v", o)
	}
}

// A line cut short by a crash costs that line only, and what another program
// adds is seen.
func TestStoreFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "m.jsonl")
	open := func() *Store {
		s, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	a, b := open(), open()
	p := small("1")
	add := func(s *Store, id string) {
		if err := s.Add(p, game(id, "1", "m", 0, Seat{Hero: "a"})); err != nil {
			t.Fatal(err)
		}
	}
	add(a, "1")
	add(b, "2")
	add(b, "1")
	add(a, "3")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"match":{"id":"4","pa`)
	f.Close()
	c := open()
	add(c, "5")
	for i, s := range []*Store{a, b, c, open()} {
		if _, err := s.answer(Filter{}); err != nil {
			t.Fatal(err)
		}
		if n, bad := s.Size(); n != 4 || bad != 1 {
			t.Errorf("store %d: %d matches and %d bad lines", i, n, bad)
		}
	}
	if err := a.Add(p, game("6", "2", "m", 0)); err == nil {
		t.Error("took a match of another patch")
	}
}

func TestPage(t *testing.T) {
	s, _ := Open("")
	mux := http.NewServeMux()
	s.Routes(mux)
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 {
			t.Errorf("%s: %d", path, w.Code)
		}
		return w
	}
	if b := get("/balance").Body.String(); !strings.Contains(b, "/balance/data") {
		t.Error("no page")
	}
	ask := func(q string) (r Report) {
		if err := json.Unmarshal(get("/balance/data?"+q).Body.Bytes(), &r); err != nil {
			t.Error(err)
		}
		return r
	}
	ask("patch=latest")
	_ = s.Add(small("1"), game("1", "1", "m", 0, Seat{Hero: "a"}))
	_ = s.Add(small("2"), game("2", "2", "m", 0, Seat{Hero: "a"}), game("3", "2", "m", 0, Seat{Hero: "a"}))
	if r := ask("patch=latest"); r.Patch != "2" || r.Matches != 2 {
		t.Errorf("latest: %s, %d matches", r.Patch, r.Matches)
	}
	if r := ask(""); r.Matches != 3 {
		t.Errorf("all: %d matches", r.Matches)
	}
	// Made-up questions aren't kept.
	for _, q := range []string{"patch=x1", "patch=x2", "map=x3", "mode=x4", "map=x5"} {
		if r := ask(q); r.Matches != 0 {
			t.Errorf("%s: %d matches", q, r.Matches)
		}
	}
	if n := len(s.reports); n > 5 {
		t.Errorf("%d reports kept", n)
	}
}
