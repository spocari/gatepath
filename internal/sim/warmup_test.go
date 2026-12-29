package sim_test

import (
	"testing"

	"gatepath/internal/bot"
	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/internal/sim"
	"gatepath/maps"
)

// Before a match begins heroes walk about, but not past their first gates,
// and nothing else goes on. Then the gates let them through.
func TestWarmUp(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"twinroads", "highmoor"} {
		m, _, err := mapfile.Load(maps.FS, id)
		if err != nil {
			t.Fatal(err)
		}
		w, err := sim.New(set, m, full(set), 1)
		if err != nil {
			t.Fatal(err)
		}
		// The inner gates; team 1's are team 0's turned half around.
		inner := 0
		for _, g := range m.Gatepaths {
			if g.Team == 0 {
				inner = max(inner, g.Gate[3]+1)
			}
		}
		past := func(u *sim.Unit) bool {
			y := u.Pos().Y
			if u.Team == 1 {
				y = float64(w.Grid.H) - y
			}
			return y < float64(inner)
		}
		// Straight for the enemy, but for one bot on each team.
		order := func() {
			for i, u := range w.Heroes {
				if i%3 == 2 {
					(&bot.Brain{Seat: i}).Think(w)
					continue
				}
				to := m.Core1
				if u.Team == 1 {
					to = m.Core
				}
				w.Order(i, nav.Order{Kind: nav.Point, At: to.Vec()})
			}
		}
		if r := w.Cast(0, 0, w.Heroes[0].Pos(), 0); r != sim.NotYet {
			t.Errorf("%s: a cast before the start: %q", id, r)
		}
		began, ticks := 0, 0
		for ; began == 0 && ticks < 1000; ticks++ {
			w.BeginStep()
			order()
			w.Step()
			for _, e := range w.Events {
				if e.Kind == sim.EvBegin {
					began++
				}
			}
			for i, u := range w.Heroes {
				if past(u) {
					t.Fatalf("%s: seat %d is past its gate with %.1f s to go", id, i, w.Wait())
				}
				if began == 0 && u.Hero.XPAll != 0 {
					t.Fatalf("%s: experience before the start", id)
				}
			}
		}
		if got, want := float64(ticks-1)*w.Dt, set.Rules.WarmUp; got < want-0.05 || got > want+0.05 {
			t.Errorf("%s: began after %.2f s, not %g", id, got, want)
		}
		if w.Time != w.Dt || w.Wait() != 0 || w.Warming() {
			t.Errorf("%s: the match begins at %g s, with %g to wait", id, w.Time, w.Wait())
		}
		for i, u := range w.Heroes {
			if u.Pos().Dist(w.SpawnPoint(u.Team, i)) < 3 {
				t.Errorf("%s: seat %d never left", id, i)
			}
		}
		// The same orders now lead on.
		for range 90 {
			w.BeginStep()
			order()
			w.Step()
		}
		for i, u := range w.Heroes {
			if i%3 != 2 && !past(u) {
				t.Errorf("%s: seat %d still stands at %v", id, i, u.Pos())
			}
		}
	}
}
