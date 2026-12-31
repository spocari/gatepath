package bot

import (
	"testing"

	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// taunted counts the taunts a hero makes.
func taunted(w *sim.World, seat int, n *int) func() {
	return func() {
		for _, e := range w.Events {
			if e.Kind == sim.EvJeer && e.Unit == w.Heroes[seat].ID {
				*n++
			}
		}
	}
}

// lure puts an enemy under its tower, with a bot in sight of it, and returns
// how close the bot comes after a taunt.
func lure(t *testing.T, bait float64, taunt bool) (near float64, said int) {
	w, run := team(t)
	w.Data.Rules.Jeers.Bait, w.Data.Rules.Jeers.Reply = bait, 0
	var gate sim.Vec // the foremost of the other team's, between two towers
	for _, g := range w.Map.Gatepaths {
		if at := (sim.Vec{X: float64(g.Gate[0]+g.Gate[2]+1) / 2, Y: float64(g.Gate[3])}); g.Team == 1 && at.Y > gate.Y {
			gate = at
		}
	}
	foe := w.Heroes[3]
	foe.HP, foe.Stats.Health = 5000, 5000 // too much to take on
	put(w, 3, gate.Add(sim.Vec{Y: 2}))
	foe.Hero.Order = nav.Order{Kind: nav.Stop}
	put(w, 2, west)
	put(w, 1, foe.Pos().Add(sim.Vec{Y: 6.5}))
	run(0.2, nil)
	if !foe.Seen[0] {
		t.Fatal("the bot does not see it")
	}
	if taunt && w.Jeer(3, sim.Laugh) != sim.OK {
		t.Fatal("no taunt")
	}
	near = 99
	count := taunted(w, 1, &said)
	run(3, func() {
		count()
		near = min(near, w.Heroes[1].Pos().Dist(foe.Pos()))
	})
	return near, said
}

func TestBotsAreBaited(t *testing.T) {
	calm, _ := lure(t, 1, false)
	cool, _ := lure(t, 0, true)
	mad, said := lure(t, 1, true)
	if calm < 5 || cool < 5 {
		t.Errorf("it goes under the tower unprovoked: within %.1f, and %.1f of who can't bait it", calm, cool)
	}
	if mad > 2.5 || said != 1 {
		t.Errorf("baited it comes within %.1f and taunts back %d times", mad, said)
	}
}

// It takes no notice of a taunt it can't see, comes to its senses again, and
// isn't baited time after time.
func TestBaitWearsOff(t *testing.T) {
	w, run := team(t)
	r := &w.Data.Rules.Jeers
	r.Bait, r.Reply = 1, 0
	u, foe := w.Heroes[1], w.Heroes[3]
	b := &Brain{Seat: 1}
	run(1, nil)
	w.Jeer(3, sim.Laugh) // from its spawn
	run(0.5, nil)
	b.provoked(w, u, nil)
	if b.temper.mad != 0 {
		t.Error("mad at nobody in sight")
	}
	foes := []*sim.Unit{foe}
	b.provoked(w, u, foes)
	if b.temper.mad != foe.ID || !b.baited(w, u, foes, nil) {
		t.Fatal("not baited")
	}
	if b.baited(w, u, nil, nil) || b.temper.mad != 0 {
		t.Error("still after somebody out of sight")
	}
	run(r.Every, nil)
	w.Jeer(3, sim.Laugh)
	run(0.5, nil)
	b.provoked(w, u, foes)
	if b.temper.mad != 0 {
		t.Error("baited again right away")
	}
	run(r.Cool, nil)
	w.Jeer(3, sim.Laugh)
	run(0.5, nil)
	b.provoked(w, u, foes)
	if b.temper.mad == 0 {
		t.Error("never baited again")
	}
	run(r.Mad+0.1, nil)
	if b.baited(w, u, foes, nil) {
		t.Error("mad for ever")
	}
}

func TestBotsBoast(t *testing.T) {
	for _, chance := range []float64{0, 1} {
		w, run := team(t)
		w.Data.Rules.Jeers.Boast, w.Data.Rules.Jeers.Reply = chance, 0
		n := 0
		run(1, taunted(w, 1, &n))
		w.Heroes[1].Hero.Score.Kills++
		run(3, taunted(w, 1, &n))
		if n != int(chance) {
			t.Errorf("chance %.0f: it taunts %d times for a kill", chance, n)
		}
	}
}

func TestBotsTauntBack(t *testing.T) {
	w, run := team(t)
	w.Data.Rules.Jeers.Bait, w.Data.Rules.Jeers.Reply = 0, 1
	put(w, 1, west)
	put(w, 3, west.Add(sim.Vec{Y: -4}))
	n := 0
	run(0.2, nil)
	w.Jeer(3, sim.Laugh)
	run(2, taunted(w, 1, &n))
	if n != 1 {
		t.Errorf("it answers %d times", n)
	}
}
