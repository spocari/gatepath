package sim

import (
	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// stepSprings has the map's springs throw heroes of their team who stand still
// on one. Through the air it is a leap like any: over walls and gates, and
// nothing turns it aside. Nobody is thrown before the match begins.
func (w *World) stepSprings() {
	if len(w.Map.Springs) == 0 || w.Warming() {
		return
	}
	r := &w.Data.Rules.Springs
	for _, u := range w.Heroes {
		h := u.Hero
		at, to, on := w.springUnder(u)
		if !on || w.occupied(u) || u.eff.root {
			h.wind = 0
			continue
		}
		if h.wind += w.Dt; h.wind < r.Wait-1e-9 {
			continue
		}
		d := to.Sub(u.Pos())
		h.wind, h.Order = 0, nav.Order{}
		u.Move.Clear()
		u.Face = d.Angle()
		h.dash = &dashing{ab: data.Ability{Leap: true, Speed: r.Speed}, dir: d.Norm(), left: d.Len(), flung: true}
		w.emit(Event{Kind: EvSpring, Unit: u.ID, Pos: at})
	}
}

// springUnder is the spring of its team that a hero stands on.
func (w *World) springUnder(u *Unit) (at, to Vec, ok bool) {
	for _, s := range w.Map.Springs {
		if s.Team == u.Team && u.Pos().Dist(s.At.Vec()) <= w.Data.Rules.Springs.Radius {
			return s.At.Vec(), s.To.Vec(), true
		}
	}
	return at, to, false
}
