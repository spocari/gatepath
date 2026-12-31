package sim

import (
	"testing"

	"gatepath/internal/nav"
)

// Each side has a spring at home that throws its own heroes onto the cannon's
// ring, over shut gates, and nobody else.
func TestSpring(t *testing.T) {
	w := on(t, "mainspring")
	gun := &w.Points[0]
	if len(w.Map.Springs) != 2 {
		t.Fatalf("%d springs", len(w.Map.Springs))
	}
	for _, s := range w.Map.Springs {
		own, foe := w.Heroes[s.Team*2], w.Heroes[2-s.Team*2]
		if d := s.At.Vec().Dist(w.SpawnPoint(s.Team, 0)); d > 12 || d < w.Data.Rules.Springs.Radius+w.Data.Rules.FountainRadius {
			t.Errorf("team %d's is %.1f from where its heroes appear", s.Team, d)
		}
		// One who only walks over it goes on walking.
		over := s.At.Vec().Add(Vec{X: 5})
		own.Move.Place(s.At.Vec().Sub(Vec{X: 2}))
		own.Hero.Order = nav.Order{Kind: nav.Point, At: over}
		if n := count(run(w, 3), EvSpring); n != 0 || own.Pos().Dist(over) > 0.1 {
			t.Errorf("team %d: walked over it to %v, thrown %d times", s.Team, own.Pos(), n)
		}
		own.Move.Place(s.At.Vec())
		foe.Move.Place(s.At.Vec().Add(Vec{X: 0.3}))
		own.Hero.Order, foe.Hero.Order = nav.Order{}, nav.Order{}
		if n := count(run(w, 1), EvSpring); n != 1 || own.Hold() >= 0 {
			t.Errorf("team %d: %d thrown", s.Team, n)
		}
		if r := w.Cast(own.Hero.Seat, 0, gun.Pos, 0); r != Busy {
			t.Errorf("cast in the air: %v", r)
		}
		es := run(w, 2)
		if count(es, EvSpring) != 1 || own.Pos().Dist(gun.Pos) > gun.Radius || own.Hold() < 0 {
			t.Errorf("team %d: came down at %v", s.Team, own.Pos())
		}
		if foe.Alive && foe.Pos().Dist(s.At.Vec()) > 3 {
			t.Errorf("team %d's threw an enemy to %v", s.Team, foe.Pos())
		}
	}
}

func TestNoSpringBeforeTheMatch(t *testing.T) {
	w := on(t, "mainspring")
	w.Grid.Shut, w.Time = true, -5
	w.Heroes[0].Move.Place(w.Map.Springs[0].At.Vec())
	if n := count(run(w, 3), EvSpring); n != 0 {
		t.Error("thrown while warming up")
	}
}
