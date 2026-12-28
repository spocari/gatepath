package sim

import (
	"math"
	"testing"
)

func TestCalls(t *testing.T) {
	w := arena(t, []string{"cinder", "wick"}, []string{"gloam"})
	foe := w.Heroes[2]
	told := func() (out []Event) {
		w.BeginStep()
		w.Step()
		for _, e := range w.Events {
			if e.Kind == EvCall {
				out = append(out, e)
			}
		}
		return out
	}
	told()
	// On a unit in sight it goes to where that is.
	if r := w.Call(0, Attack, Vec{X: 1, Y: 1}, foe.ID); r != OK {
		t.Fatal(r)
	}
	es := told()
	if len(es) != 1 || es[0].Unit != w.Heroes[0].ID || es[0].Src != foe.ID || CallKind(es[0].Arg) != Attack || es[0].Pos.Dist(foe.Pos()) > 0.1 {
		t.Errorf("told %+v", es)
	}
	if len(told()) != 0 {
		t.Error("told twice")
	}
	// Naming one that nobody sees gives nothing away.
	foe.Move.Place(w.SpawnPoint(1, 0))
	for range 60 {
		told()
	}
	if foe.Seen[0] {
		t.Fatal("still seen")
	}
	at := Vec{X: 9, Y: 50}
	if r := w.Call(0, Attack, at, foe.ID); r != OK {
		t.Fatal(r)
	}
	if es := told(); len(es) != 1 || es[0].Src != 0 || es[0].Pos != at {
		t.Errorf("told %+v", es)
	}
	// Nonsense is turned down, and so is too much of it.
	if w.Call(0, CallKinds, at, 0) == OK || w.Call(0, Look, Vec{X: math.NaN()}, 0) == OK || w.Call(9, Look, at, 0) == OK {
		t.Error("took nonsense")
	}
	n := 0
	for range 20 {
		if w.Call(1, Look, at, 0) == OK {
			n++
		}
	}
	if n != int(w.Data.Rules.Pings.Burst) {
		t.Errorf("%d at once", n)
	}
	for range int((w.Data.Rules.Pings.Every + 0.1) / w.Dt) {
		told()
	}
	if w.Call(1, Look, at, 0) != OK || w.Call(1, Look, at, 0) == OK {
		t.Error("should be one more by now, and only one")
	}
	for range int(30 / w.Dt) {
		told()
	}
	if len(w.Calls) != 0 {
		t.Errorf("%d calls never end", len(w.Calls))
	}
}
