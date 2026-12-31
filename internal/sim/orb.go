package sim

// Orb is what a priest leaves when it is killed. For a while only the side
// that killed it may take it, then either. Whoever touches it has it heal the
// heroes of their side around them.
type Orb struct {
	Pos  Vec
	Team int     // who may take it, -1 for either
	Age  float64 // seconds as that
}

// OrbLeft is how much of its time an orb has left, before it is anybody's or
// before it is gone.
func (w *World) OrbLeft(o *Orb) float64 {
	r := &w.Data.Rules.Orbs
	if o.Team < 0 {
		return max(0, 1-o.Age/r.Free)
	}
	return max(0, 1-o.Age/r.Own)
}

func (w *World) stepOrbs() {
	keep := w.Orbs[:0]
	for _, o := range w.Orbs {
		if w.touched(&o) {
			continue
		}
		o.Age += w.Dt
		if w.OrbLeft(&o) <= 1e-9 {
			if o.Team < 0 {
				continue
			}
			o.Team, o.Age = -1, 0
		}
		keep = append(keep, o)
	}
	w.Orbs = keep
}

// touched has a hero on an orb take it. Of several the nearest does,
// and of two as near the one whose turn it is.
func (w *World) touched(o *Orb) bool {
	r := &w.Data.Rules.Orbs
	var by *Unit
	for i := range w.Heroes {
		u := w.Heroes[w.turn(i, len(w.Heroes))]
		if u.Alive && (o.Team < 0 || u.Team == o.Team) && edge(u, o.Pos) <= r.Touch && (by == nil || edge(u, o.Pos) < edge(by, o.Pos)) {
			by = u
		}
	}
	if by == nil {
		return false
	}
	w.emit(Event{Kind: EvOrb, Unit: by.ID, Pos: o.Pos})
	for _, u := range w.Heroes {
		if u.Team == by.Team && u.Pos().Dist(by.Pos()) <= r.Reach {
			w.heal(nil, u, u.Stats.Health*r.Heal, false)
		}
	}
	return true
}

// edge is the distance between a unit's edge and a place.
func edge(u *Unit, p Vec) float64 { return u.Pos().Dist(p) - u.Size }
