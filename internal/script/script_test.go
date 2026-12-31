package script

import (
	"errors"
	"strings"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/sim"
	"gatepath/maps"
)

func world(t *testing.T) (*sim.World, string) {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, src, err := mapfile.Load(maps.FS, maps.Default)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.New(set, m, []sim.Seat{{Team: 0}, {Team: 1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	return w, src
}

func run(t *testing.T, w *sim.World, e *Engine, seconds float64) (all []sim.Event) {
	t.Helper()
	var last []sim.Event
	for end := w.Time + seconds; w.Time < end; {
		last = append(last[:0], w.Events...)
		w.BeginStep()
		if err := e.Tick(last); err != nil {
			t.Fatal(err)
		}
		w.Step()
		all = append(all, w.Events...)
	}
	return all
}

func creeps(w *sim.World) (n int) {
	for _, u := range w.Units {
		if u.Kind == sim.Creep && u.Alive {
			n++
		}
	}
	return n
}

func TestDefaultMapSendsWaves(t *testing.T) {
	w, src := world(t)
	e, err := New(w, "map.js", src, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	run(t, w, e, 7)
	if n := creeps(w); n != 0 {
		t.Errorf("%d creeps before the first wave", n)
	}
	run(t, w, e, 2)
	if n := creeps(w); n != len(w.Data.Rules.Wave)*2*2 {
		t.Errorf("%d creeps after the first wave", n)
	}
}

func TestScriptAPI(t *testing.T) {
	w, _ := world(t)
	var logs []string
	e, err := New(w, "test.js", `
		match.after(0.5, () => {
			const [t] = match.units({kind: "tower", team: 1});
			match.damage(t.id, 1e6);
			const [h] = match.units({kind: "hero", team: 0});
			match.effect(h.id, {haste: 1, dur: 60});
			match.spawn("ram", 0, 1, 2);
		});
		match.on("death", (e) => match.log("died", match.unit(e.unit) === null));
		const id = match.every(0.1, () => match.log("never"));
		match.cancel(id);
		match.after(1, () => { throw new Error("oops"); });
		match.after(1.2, () => match.openGate(0));
		match.on("gate", (e) => match.win(1));
	`, func(s string) { logs = append(logs, s) })
	if err != nil {
		t.Fatal(err)
	}
	run(t, w, e, 2)
	all := strings.Join(logs, "\n")
	if !strings.Contains(all, "died true") || !strings.Contains(all, "oops") || strings.Contains(all, "never") {
		t.Errorf("log:\n%s", all)
	}
	if creeps(w) != 2 {
		t.Errorf("%d creeps", creeps(w))
	}
	if w.Heroes[0].Speed() < 1.9*w.Heroes[0].Stats.Speed {
		t.Error("no haste")
	}
	if w.Winner != 1 {
		t.Errorf("winner %d", w.Winner)
	}
}

func TestEndlessScriptIsStopped(t *testing.T) {
	w, _ := world(t)
	e, err := New(w, "test.js", `match.after(0.1, () => { for (;;); });`, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	var got error
	for range 30 {
		w.BeginStep()
		if got = e.Tick(nil); got != nil {
			break
		}
		w.Step()
	}
	if !errors.Is(got, ErrDead) || !e.Dead() {
		t.Errorf("error %v, dead %v", got, e.Dead())
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("took %v to stop it", d)
	}
}

func TestScriptsHaveNoWayOut(t *testing.T) {
	w, _ := world(t)
	_, err := New(w, "test.js", `
		for (const n of ["require", "process", "fetch", "__host", "XMLHttpRequest"])
			if (n in globalThis) throw new Error(n);`, func(string) {})
	if err != nil {
		t.Error(err)
	}
}

// Holding High Moor's stones is worth something.
func TestHighMoor(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, src, err := mapfile.Load(maps.FS, "highmoor")
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.New(set, m, []sim.Seat{{Team: 0}, {Team: 1}}, 1)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	e, err := New(w, "map.js", src, func(s string) { t.Error(s) })
	if err != nil {
		t.Fatal(err)
	}
	for i, p := range w.Points {
		if p.Name == "The Crown" || p.Pos.Y > 52 {
			w.SetPoint(i, 0)
		}
	}
	slow := w.Heroes[1].Speed()
	run(t, w, e, 9)
	rams := [2]int{}
	for _, u := range w.Units {
		if u.Kind == sim.Creep && w.Data.Units[u.Type].ID == "ram" {
			rams[u.Team]++
		}
	}
	if rams != [2]int{1, 0} {
		t.Errorf("rams in the first wave: %v", rams)
	}
	if a, b := w.Heroes[0].Speed(), w.Heroes[1].Speed(); a <= slow || b != slow {
		t.Errorf("speeds %g and %g, %g before", a, b, slow)
	}
}

// Whoever holds Moon Hollow's stone gets one Nightshift, in the lane where
// they do best.
func TestMoonHollow(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, src, err := mapfile.Load(maps.FS, "moonhollow")
	if err != nil {
		t.Fatal(err)
	}
	// Whoever has lost a tower in a lane, the other is the stronger there.
	for k := range 8 {
		team, lane, loser := k&1, k>>1&1, k>>2
		want := lane
		if loser != team {
			want = 1 - lane
		}
		w, err := sim.New(set, m, []sim.Seat{{Team: 0}, {Team: 1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		w.Begin()
		e, err := New(w, "map.js", src, func(s string) { t.Error(s) })
		if err != nil {
			t.Fatal(err)
		}
		hurt := false
		for _, u := range w.Units {
			if !hurt && u.Kind == sim.Tower && u.Team == loser && u.Lane == lane {
				w.ScriptDamage(u.ID, 1e6)
				hurt = true
			}
		}
		stone := &w.Points[0]
		w.Time = stone.From - 1
		run(t, w, e, 2)
		for _, u := range w.Units { // three minutes of waves came at once, to the most units there can be
			if u.Kind == sim.Creep {
				w.ScriptDamage(u.ID, 1e6)
			}
		}
		var got []*sim.Unit
		said := 0
		for range 32 {
			u := w.Heroes[team]
			u.HP = u.Stats.Health
			u.Move.Place(stone.Pos)
			for _, ev := range run(t, w, e, 1) {
				if ev.Kind == sim.EvAnnounce {
					said++
				}
			}
		}
		for _, u := range w.Units {
			if u.Kind == sim.Creep && set.Units[u.Type].ID == "nightshift" {
				got = append(got, u)
			}
		}
		if len(got) != 1 || got[0].Team != team || got[0].Lane != want || said != 1 {
			t.Errorf("team %d took it, %d weak in lane %d: %d of them, %d lines, %+v", team, loser, lane, len(got), said, got)
		}
		w.Heroes[team].Move.Place(w.SpawnPoint(team, team))
		w.Time = stone.Opens - 1
		woke := false
		for _, ev := range run(t, w, e, 3) {
			woke = woke || ev.Kind == sim.EvAnnounce && ev.Text == "The Nightstone wakes"
		}
		if !woke || stone.Team != -1 {
			t.Errorf("it didn't wake again: %+v", stone)
		}
	}
}

// Whoever holds Mainspring's cannon has it fire on the enemy: at the foremost
// buildings in either lane, evenly, and at those behind once they are gone.
func TestMainspring(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	m, src, err := mapfile.Load(maps.FS, "mainspring")
	if err != nil {
		t.Fatal(err)
	}
	for team := range 2 {
		w, err := sim.New(set, m, []sim.Seat{{Team: 0}, {Team: 1}}, 1)
		if err != nil {
			t.Fatal(err)
		}
		w.Begin()
		e, err := New(w, "map.js", src, func(s string) { t.Error(s) })
		if err != nil {
			t.Fatal(err)
		}
		gun := &w.Points[0]
		// volley has the team hold the cannon, and counts the shells that
		// come down on each building.
		volley := func() map[uint16]int {
			w.Time = gun.Opens
			hit := map[uint16]int{}
			for range int(gun.Take) + 14 {
				u := w.Heroes[team]
				u.HP = u.Stats.Health
				u.Move.Place(gun.Pos)
				for _, ev := range run(t, w, e, 1) {
					if ev.Kind == sim.EvShell {
						hit[ev.Unit]++
						if int(ev.Arg) != team {
							t.Errorf("a shell of team %d's", ev.Arg)
						}
					}
				}
			}
			return hit
		}
		front := map[uint16]bool{} // the towers of the gatepaths nearest to the middle
		for _, u := range w.Units {
			if u.Kind == sim.Tower && u.Team != team && u.Pos().Dist(gun.Pos) < 25 {
				front[u.ID] = true
			}
		}
		hit := volley()
		if len(front) != 4 || len(hit) != 4 {
			t.Errorf("team %d: %d forward towers, %d hit", team, len(front), len(hit))
		}
		for id := range hit {
			if !front[id] {
				t.Errorf("team %d: hit %+v first", team, w.Unit(id))
			}
		}
		if gun.Team != team || w.Open(gun) {
			t.Errorf("team %d: afterwards the cannon is %+v", team, gun)
		}
		for id := range front {
			w.ScriptDamage(id, 1e6)
		}
		for id := range volley() {
			if u := w.Unit(id); front[id] || u != nil && u.Kind != sim.Tower {
				t.Errorf("team %d: hit %+v second", team, u)
			}
		}
	}
}
