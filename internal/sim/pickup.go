package sim

import (
	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// Pickups lie at the map's spots for a hero to take by standing still on
// one. Whoever took one holds an ability to cast once, and only one of them.

// HeldSlot is the slot that casts the pickup a hero holds. Once cast it goes
// by HeldSlot and the pickup's index in Set.Pickups, clear of the slots of
// heroes' own abilities.
const HeldSlot = 20

// Spot is a place where pickups appear.
type Spot struct {
	Pos  Vec
	Kind int // what lies there, an index in Set.Pickups, or -1
	// Known is what each team takes to lie there: what it last saw, or was
	// told when all spots were filled.
	Known [2]int
}

// stepPickups fills the spots when it is time and sees who is taking what
// lies there. It comes last in a step, so that whatever a hero did or
// suffered in it breaks the taking off.
func (w *World) stepPickups() {
	r := &w.Data.Rules.Pickups
	if len(w.Spots) == 0 || len(w.Data.Pickups) == 0 {
		return
	}
	if w.Time >= w.nextLay {
		w.nextLay += r.Every
		w.layPickups()
	}
	for i := range w.Heroes {
		u := w.Heroes[w.turn(i, len(w.Heroes))]
		h := u.Hero
		still := u.Pos() == h.stood
		h.stood = u.Pos()
		s := w.spotUnder(u)
		if s == nil || !still || h.Held >= 0 || w.occupied(u) {
			h.take = 0
			continue
		}
		if h.take += w.Dt; h.take < r.Take-1e-9 {
			continue
		}
		h.take, h.Held = 0, s.Kind
		s.Kind = -1
		w.emit(Event{Kind: EvTook, Unit: u.ID, Arg: uint8(h.Held), Pos: s.Pos})
	}
}

// layPickups puts the same pickup on every spot, so that chance favours
// neither team, and another than the last time.
func (w *World) layPickups() {
	k := w.laid
	if n := len(w.Data.Pickups); k < 0 {
		k = w.rng.IntN(n)
	} else if n > 1 {
		k = (k + 1 + w.rng.IntN(n-1)) % n
	}
	w.laid = k
	for i := range w.Spots {
		w.Spots[i].Kind, w.Spots[i].Known = k, [2]int{k, k}
	}
	w.emit(Event{Kind: EvLaid, Arg: uint8(k)})
}

// spotUnder is the spot with a pickup that a hero stands on, or nil.
func (w *World) spotUnder(u *Unit) *Spot {
	for i := range w.Spots {
		if s := &w.Spots[i]; s.Kind >= 0 && u.Pos().Dist(s.Pos) <= w.Data.Rules.Pickups.Radius {
			return s
		}
	}
	return nil
}

// occupied reports whether a hero does or suffers something that keeps it
// from taking a pickup.
func (w *World) occupied(u *Unit) bool {
	h := u.Hero
	return !u.Alive || u.Walking || u.Swing > 0 || h.cast != nil || h.dash != nil || h.recall > 0 ||
		u.shove != (Vec{}) || u.eff.stun || u.eff.taunt != 0 || u.eff.hide
}

// Taking is how much of taking a pickup a hero has done, 0 without one.
func (w *World) Taking(u *Unit) float64 {
	if u.Hero == nil || u.Hero.take <= 0 {
		return 0
	}
	return max(0.004, u.Hero.take/w.Data.Rules.Pickups.Take)
}

// useHeld does what a pickup does beyond what any ability can.
func (w *World) useHeld(u *Unit, p *data.Pickup, at Vec) {
	if s := p.Summon; s != nil {
		for i := range s.Count {
			// Side by side, if there are several.
			w.summon(u, s, at.Add(Vec{X: (float64(i) - float64(s.Count-1)/2) * 0.9}))
		}
	}
	if p.Home {
		w.emit(Event{Kind: EvRecall, Unit: u.ID, Arg: 1, Pos: u.Pos()})
		u.shove, u.Hero.Order = Vec{}, nav.Order{}
		u.Move.Place(w.SpawnPoint(u.Team, u.Hero.Seat))
		w.emit(Event{Kind: EvRecall, Unit: u.ID, Arg: 1, Pos: u.Pos()})
	}
}

// summon puts a unit on the ground that is a hero's, for a while.
func (w *World) summon(by *Unit, s *data.Summon, at Vec) {
	if u := w.muster(w.Data.Unit(s.Unit), by.Team, at); u != nil {
		u.Owner, u.life, u.Face = by.ID, s.Life, by.Face
	}
}

// expire takes a summoned unit away when its time is up. Nobody is paid.
func (w *World) expire(u *Unit) {
	u.Alive, u.HP, u.Swing, u.Buffs = false, 0, 0, nil
	w.emit(Event{Kind: EvDeath, Unit: u.ID, Pos: u.Pos()})
}

// leash is how far from its hero a summoned creep goes after somebody.
const leash = 7

// guardTarget picks whom a summoned creep fights: whom its hero does, or
// else whoever a creep would. Too far from its hero it lets go.
func (w *World) guardTarget(u *Unit) uint16 {
	o := w.byID[u.Owner]
	if o == nil || !o.Alive {
		return w.creepTarget(u)
	}
	if u.Pos().Dist(o.Pos()) > leash {
		return 0
	}
	if v := w.byID[o.Target]; v != nil && w.CanTarget(u, v) && v.Pos().Dist(o.Pos()) < leash {
		return v.ID
	}
	return w.creepTarget(u)
}

// attend has a summoned creep with nobody to fight keep to its hero.
func (w *World) attend(u *Unit) {
	if o := w.byID[u.Owner]; o != nil && o.Alive {
		w.walk(u, o.Pos(), 1.4)
	}
}
