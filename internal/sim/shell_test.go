package sim

import "testing"

// A cannon's shell is for the other team's buildings and nothing else.
func TestShell(t *testing.T) {
	w := on(t, "mainspring")
	w.Begin()
	at := w.Points[0].Pos
	var tower, own *Unit
	for _, u := range w.Units {
		if u.Kind == Tower && u.Team == 1 {
			tower = u
		} else if u.Kind == Tower {
			own = u
		}
	}
	for _, u := range []*Unit{own, w.Heroes[len(w.Heroes)-1]} {
		if w.Shell(0, at, u.ID, 100, 20) {
			t.Errorf("fired at %+v", u)
		}
	}
	if w.Shell(0, at, 60000, 100, 20) || !w.Shell(0, at, tower.ID, 100, 20) {
		t.Fatal("didn't fire at a tower, or did at nothing")
	}
	hp, fell := tower.HP, 0
	for range 90 {
		w.BeginStep()
		w.Step()
		for _, e := range w.Events {
			if e.Kind == EvShell && e.Unit == tower.ID && e.Global() {
				fell++
			}
		}
	}
	if want := hp - 100*100/(100+tower.Stats.Armor); fell != 1 || tower.HP < want-1e-6 || tower.HP > want+1e-6 {
		t.Errorf("%d fell, %g health left, not %g", fell, tower.HP, want)
	}
}
