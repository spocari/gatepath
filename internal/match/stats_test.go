package match

import (
	"encoding/json"
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/stats"
	"gatepath/maps"
)

// What a match says for the balance page is what happened in it, also after
// a match process has printed it.
func TestResultStats(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	if m.result().Stats != nil {
		t.Error("stats of a match nobody won")
	}
	m.take(incoming{seat: 0, conn: &wire{}}) // Ann is there, Bo isn't
	for w.Heroes[1].Hero.Level < 4 {
		m.seats[0].brain.Think(w)
		m.Step()
	}
	w.Winner = 1
	b, err := json.Marshal(m.result())
	if err != nil {
		t.Fatal(err)
	}
	var r Result
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	set, _ := data.Load()
	p, err := stats.PatchOf(set, maps.FS)
	if err != nil {
		t.Fatal(err)
	}
	s := r.Stats
	if s == nil || s.Patch != p.ID || s.Map != maps.Default || s.Winner != 1 || s.Seconds != w.Clock() || len(s.Seats) != 6 {
		t.Fatalf("%+v", s)
	}
	for i, x := range s.Seats {
		h := w.Heroes[i].Hero
		if bot, left := i%3 != 0, i == 3; x.Bot != bot || x.Left != left {
			t.Errorf("seat %d: bot %v, left %v", i, x.Bot, x.Left)
		}
		if x.Hero != seats()[i].Hero || x.Team != i/3 || x.Level != h.Level || x.Kills != h.Score.Kills || len(x.Talents) != len(h.Taken) {
			t.Errorf("seat %d: %+v", i, x)
		}
	}
	if len(s.Seats[1].Talents) == 0 { // the second choice may still be ahead
		t.Errorf("at level 4 the bot has %v", s.Seats[1].Talents)
	}
}
