package sim

import "gatepath/internal/data"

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
