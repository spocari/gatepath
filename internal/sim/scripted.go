package sim

import (
	"gatepath/internal/data"
	"gatepath/internal/nav"
)

// What map scripts can do to units beyond the rules. All of these ignore
// ids that are gone, since a script may hold on to one.

// ScriptDamage hurts a unit without anyone being to blame.
func (w *World) ScriptDamage(id uint16, amount float64) {
	if u := w.byID[id]; u != nil {
		w.damage(nil, u, amount, shared)
	}
}

// ScriptHeal heals a unit.
func (w *World) ScriptHeal(id uint16, amount float64) {
	if u := w.byID[id]; u != nil {
		w.heal(nil, u, amount, false)
	}
}

// ScriptEffect puts an effect on a unit, as if from itself.
func (w *World) ScriptEffect(id uint16, e data.Effect) {
	if u := w.byID[id]; u != nil && u.Alive {
		w.apply(u, u, []data.Effect{e}, 1, scriptTag, u.Pos())
	}
}

// Shell fires at a building of the other team's from a place on the map, for
// a team and nobody in it. Everyone sees it fly: it says nothing about where
// anybody is, which is why it is for buildings only. It reports whether there
// was something to fire at.
func (w *World) Shell(team int, from Vec, id uint16, damage, speed float64) bool {
	u := w.byID[id]
	if u == nil || !u.Alive || !u.Kind.Structure() || u.Kind == Turret || u.Team != 1-team || !nav.Finite(from) || damage <= 0 || speed <= 0 {
		return false
	}
	w.shoot(&Projectile{Team: team, Look: ShellLook, Pos: from, Target: id, Dir: u.Pos().Sub(from).Norm(),
		Speed: speed, Damage: damage, unit: -1})
	w.emit(Event{Kind: EvFire, Unit: id, Arg: uint8(team), Pos: from})
	return true
}
