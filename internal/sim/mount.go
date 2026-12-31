package sim

import "gatepath/internal/nav"

// A hero that has been out of combat for a while can stand still and mount
// up. Mounted it is faster, until it is hurt, stunned, rooted, attacks, uses an ability
// or is moved by anything but its own feet.

// stepMount brings a hero ordered to mount up nearer to it, and reports
// whether it is busy with that. As with a return to spawn, one broken off
// takes another order to start again.
func (w *World) stepMount(u *Unit) bool {
	h := u.Hero
	if h.Order.Target != h.tried {
		h.tried = h.Order.Target
		if !h.mounted && h.fray <= 0 && !u.eff.root {
			h.mounting = w.Data.Rules.Mount.Channel
			w.emit(Event{Kind: EvMount, Unit: u.ID, Pos: u.Pos()})
		}
	}
	if h.fray > 0 {
		h.mounting = 0
	}
	if h.mounting <= 0 {
		return false
	}
	u.Move.Clear()
	if h.mounting -= w.Dt; h.mounting > 1e-9 {
		return true
	}
	h.mounting, h.mounted, h.Order = 0, true, nav.Order{}
	w.sum(u)
	w.emit(Event{Kind: EvMount, Unit: u.ID, Arg: 1, Pos: u.Pos()})
	return true
}

// dismount puts a hero back on foot, or breaks its mounting up off.
func (w *World) dismount(u *Unit) {
	h := u.Hero
	if h == nil {
		return
	}
	h.mounting = 0
	if h.mounted {
		h.mounted = false
		w.sum(u)
		w.emit(Event{Kind: EvMount, Unit: u.ID, Arg: 2, Pos: u.Pos()})
	}
}

// embroil notes that a hero is in combat now.
func (w *World) embroil(u *Unit) {
	if u.Hero != nil {
		u.Hero.fray = w.Data.Rules.Mount.Calm
	}
}

// Mounting is how much of mounting up a hero has done: 0 when it isn't at
// it, 1 once it is mounted.
func (w *World) Mounting(u *Unit) float64 {
	switch h := u.Hero; {
	case h == nil:
		return 0
	case h.mounted:
		return 1
	case h.mounting <= 0:
		return 0
	default:
		return min(0.99, max(0.004, 1-h.mounting/w.Data.Rules.Mount.Channel))
	}
}

// Fray is how much of the time until a hero counts as out of combat is still
// to go, 0 once it does.
func (w *World) Fray(u *Unit) float64 {
	if u.Hero == nil || u.Hero.fray <= 0 {
		return 0
	}
	return max(0.004, u.Hero.fray/w.Data.Rules.Mount.Calm)
}
