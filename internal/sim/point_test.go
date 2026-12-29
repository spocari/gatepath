package sim

import (
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/maps"
)

func moor(t *testing.T) *World {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := mapfile.Load(maps.FS, "highmoor")
	if err != nil {
		t.Fatal(err)
	}
	w, err := New(set, m, []Seat{{0, 0}, {0, 1}, {1, 0}, {1, 1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	for _, u := range w.Heroes {
		u.Stats.Damage = 0
	}
	return w
}

func TestPoints(t *testing.T) {
	w := moor(t)
	p := &w.Points[0]
	take := w.Data.Rules.Points.Take
	put := func(seat int, on bool) {
		at := w.SpawnPoint(w.Heroes[seat].Team, seat)
		if on {
			at = p.Pos
		}
		w.Heroes[seat].Move.Place(at)
	}
	stay := func(seconds float64) []Event {
		return run(w, seconds)
	}
	if p.Team != -1 {
		t.Fatal("somebody's from the start")
	}
	put(0, true)
	if n := count(stay(take-0.5), EvPoint); n != 0 || p.Team != -1 || p.By != 0 || p.Share < 0.8 {
		t.Errorf("too early: %+v", p)
	}
	if n := count(stay(1), EvPoint); n != 1 || p.Team != 0 || p.Share != 0 {
		t.Errorf("%d events, %+v", n, p)
	}
	// Two are faster than one.
	put(0, false)
	put(2, true)
	put(3, true)
	stay(take / (1 + w.Data.Rules.Points.More) * 0.9)
	if p.Team != 0 || p.By != 1 {
		t.Errorf("%+v", p)
	}
	// With both teams there nothing moves.
	put(0, true)
	was := p.Share
	stay(1)
	if p.Share != was {
		t.Errorf("went from %g to %g while both were there", was, p.Share)
	}
	// Left alone it is forgotten.
	put(0, false)
	put(2, false)
	put(3, false)
	stay(w.Data.Rules.Points.Fade + 0.1)
	if p.Team != 0 || p.By != -1 || p.Share != 0 {
		t.Errorf("%+v", p)
	}
	w.SetPoint(0, -1)
	if p.Team != -1 {
		t.Error("a script can't take it back")
	}
}

// What stands on high ground is hidden from below, and not the other way.
func TestHighGround(t *testing.T) {
	w := moor(t)
	up, down := w.Heroes[0], w.Heroes[2]
	w.Heroes[1].Move.Place(w.SpawnPoint(0, 1))
	w.Heroes[3].Move.Place(w.SpawnPoint(1, 1))
	up.Move.Place(Vec{X: 22, Y: 52})
	down.Move.Place(Vec{X: 22, Y: 45})
	w.look()
	if up.Seen[1] || !down.Seen[0] {
		t.Errorf("the one on the hill is seen: %v; the one below: %v", up.Seen[1], down.Seen[0])
	}
}
