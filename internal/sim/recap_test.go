package sim

import (
	"math"
	"testing"

	"gatepath/internal/data"
)

func hows(r Recap) (out []int) {
	for _, b := range r.Blows {
		out = append(out, b.How)
	}
	return out
}

func TestRecap(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	for range 12 {
		w.damage(foe, me, 1, basic)
		w.Time++
	}
	w.apply(foe, me, []data.Effect{{Damage: 10}, {Missing: 0.1}}, 1, 2, foe.Pos())
	w.Time += 0.5
	w.damage(foe, me, 1e6, basic)
	r := me.Hero.Recap
	if me.Alive || len(r.Blows) != 6 { // the older ones are too long ago
		t.Fatalf("alive %v, %+v", me.Alive, r)
	}
	if math.Abs(r.Span-4.5) > 1e-6 {
		t.Errorf("it took %g s", r.Span)
	}
	// The two parts of the spell are one blow.
	if h := hows(r); h[3] != BlowBasic || h[4] != 0 || h[5] != BlowBasic {
		t.Errorf("blows %v", h)
	}
	for _, b := range r.Blows {
		if b.Seat != 1 || b.Unit != -1 {
			t.Errorf("%+v isn't put down to the enemy", b)
		}
	}
	// The next life starts afresh.
	w.revive(me)
	w.damage(nil, me, 1e6, shared)
	if r := me.Hero.Recap; len(r.Blows) != 1 || r.Blows[0].How != BlowMap || r.Blows[0].Seat != -1 || r.Span != 0 {
		t.Errorf("second death: %+v", r)
	}
}

// A burn is one blow, from its start, also with other blows in between.
func TestRecapBurn(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	foe.Hero.Ult = 1
	w.apply(foe, me, []data.Effect{{Burn: 10, Dur: 5}}, 1, 6, foe.Pos())
	run(w, 1)
	w.damage(foe, me, 1, basic)
	run(w, 1)
	w.damage(foe, me, 1e6, basic)
	r := me.Hero.Recap
	if h := hows(r); len(h) != 3 || h[1] != 4 {
		t.Fatalf("blows %v", h)
	}
	if b := r.Blows[1]; b.Amount < 12 || r.Span < 1.9 {
		t.Errorf("burn of %g over %g s", b.Amount, r.Span)
	}
}

func TestRecapLimits(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	for range 12 {
		w.damage(foe, me, 1, basic)
		w.Time += 0.1
	}
	w.damage(foe, me, 1e6, basic)
	if r := me.Hero.Recap; len(r.Blows) != maxBlows || math.Abs(r.Span-0.7) > 1e-6 {
		t.Errorf("%d blows in %g s", len(r.Blows), r.Span)
	}
	// Of a long burn only the last seconds count.
	w.revive(me)
	w.apply(foe, me, []data.Effect{{Burn: 10, Dur: 9}}, 1, 2, foe.Pos())
	run(w, 8)
	if !me.Alive {
		t.Fatal("dead too soon")
	}
	n := 0.0
	for _, p := range me.Hero.blows[0].parts {
		n += p.amount
	}
	w.damage(foe, me, 1e6, basic)
	r := me.Hero.Recap
	limit := w.Data.Rules.RecapTime
	if len(r.Blows) != 2 || r.Span > limit+1e-6 || r.Span < limit-0.1 || math.Abs(r.Blows[0].Amount-n) > 0.5 || n > 10*limit+1 {
		t.Errorf("%+v, burn of %g", r, n)
	}
}

func TestRecapSources(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"cinder"})
	me, foe := w.Heroes[0], w.Heroes[1]
	for i := range w.Data.Pickups {
		if s := w.Data.Pickups[i].Summon; s != nil {
			w.summon(foe, s, foe.Pos(), HeldSlot+i, 1)
			u := w.Units[len(w.Units)-1]
			w.damage(u, me, 1, basic)
			if b := me.Hero.blows[len(me.Hero.blows)-1]; b.Seat != 1 || b.How != HeldSlot+i {
				t.Errorf("%s: %+v", s.Unit, b)
			}
		}
	}
	tower := w.find(Tower, 1, 0)[0]
	w.damage(tower, me, 1, basic)
	if b := me.Hero.blows[len(me.Hero.blows)-1]; b.Seat != -1 || b.Unit != tower.Type || b.How != BlowBasic {
		t.Errorf("tower: %+v", b)
	}
	w.land(nil, me, 1, tower.Type) // its shot outlived it
	if b := me.Hero.blows[len(me.Hero.blows)-1]; b.Unit != tower.Type || b.How != BlowBasic {
		t.Errorf("tower that is gone: %+v", b)
	}
	// Somebody hiding is named too.
	foe.eff.hide, foe.Seen[0] = true, false
	w.hit(foe, me, 1, cause{how: burn, tag: 2, unit: -1})
	if b := me.Hero.blows[len(me.Hero.blows)-1]; b.Seat != 1 || b.How != 0 {
		t.Errorf("hidden: %+v", b)
	}
}
