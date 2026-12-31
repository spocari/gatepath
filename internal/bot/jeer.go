package bot

import (
	"slices"

	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// Bots taunt as players do, and sometimes fall for a taunt: then they go
// after whoever made it, whatever the odds and whatever tower stands there.

// temper is what a bot has to do with taunts.
type temper struct {
	downs int           // takedowns it knows of
	heard float64       // when it last took notice of an enemy's taunt
	cool  float64       // no notice of another before this
	say   *sim.JeerKind // what it is about to say,
	sayAt float64       // and when
	mad   uint16        // whom it is after for a taunt
	madAt float64       // until when
}

// boast has a bot say what it was about to, and now and then taunt for a
// takedown. It is called dead or alive.
func (b *Brain) boast(w *sim.World, u *sim.Unit) {
	r, h, t := &w.Data.Rules.Jeers, u.Hero, &b.temper
	n := h.Score.Kills + h.Score.Assists
	more := n > t.downs
	t.downs = n
	if !u.Alive {
		t.say, t.mad = nil, 0
		return
	}
	if more && w.Rand().Float64() < r.Boast {
		b.plan(w, sim.Laugh, sim.Bye, sim.Yawn, sim.Tears)
	}
	if t.say != nil && w.Time >= t.sayAt {
		if w.Mounting(u) == 0 { // it won't get off for it
			w.Jeer(b.Seat, *t.say)
		}
		t.say = nil
	}
}

// plan has it say one of these in a moment.
func (b *Brain) plan(w *sim.World, ks ...sim.JeerKind) {
	k := ks[w.Rand().IntN(len(ks))]
	b.temper.say, b.temper.sayAt = &k, w.Time+0.4+0.8*w.Rand().Float64()
}

// provoked sees whether an enemy in sight taunted, and what comes of it: it
// goes for them, taunts back or lets it be. Safe under a tower of its own it
// may dare them itself.
func (b *Brain) provoked(w *sim.World, u *sim.Unit, foes []*sim.Unit) {
	r, t := &w.Data.Rules.Jeers, &b.temper
	for _, v := range foes {
		at := v.Hero.JeerAt
		if at <= t.heard || w.Time-at < 0.3 { // nobody reacts at once
			continue
		}
		t.heard = at
		if w.Time < t.cool || w.Time-at > 2 {
			continue
		}
		t.cool = w.Time + r.Cool
		switch x := w.Rand().Float64(); {
		case x < r.Bait:
			t.mad, t.madAt = v.ID, w.Time+r.Mad
			b.plan(w, sim.Dare)
		case x < r.Bait+r.Reply:
			b.plan(w, sim.Laugh, sim.Yawn, sim.Dare)
		}
		return
	}
	if len(foes) == 0 || w.Time < t.cool || !slices.ContainsFunc(w.Units, func(v *sim.Unit) bool {
		return v.Alive && v.Team == u.Team && v.Kind == sim.Tower && v.Pos().Dist(u.Pos()) < v.Stats.Range*0.6
	}) {
		return
	}
	t.cool = w.Time + r.Cool
	if w.Rand().Float64() < r.Reply {
		b.plan(w, sim.Dare)
	}
}

// baited sends it after whoever it is mad at, and reports whether it goes.
// Out of sight, out of mind.
func (b *Brain) baited(w *sim.World, u *sim.Unit, foes, friends []*sim.Unit) bool {
	t := &b.temper
	if t.mad == 0 {
		return false
	}
	i := slices.IndexFunc(foes, func(v *sim.Unit) bool { return v.ID == t.mad })
	if i < 0 || w.Time > t.madAt {
		t.mad = 0
		return false
	}
	foe := foes[i]
	d := foe.Pos().Dist(u.Pos())
	b.fight(w, u, foe, d, len(foes))
	w.Order(b.Seat, nav.Order{Kind: nav.Attack, Target: foe.ID})
	if d > u.Stats.Range+2 {
		b.spring(w, u, foe, friends)
	}
	return true
}
