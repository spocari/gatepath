package sim

import "testing"

func TestJeers(t *testing.T) {
	w := arena(t, []string{"cinder"}, []string{"gloam"})
	me, r := w.Heroes[0], w.Data.Rules.Jeers
	if w.Jeer(0, JeerKinds) == OK || w.Jeer(9, Laugh) == OK || w.Jeer(-1, Laugh) == OK {
		t.Error("took nonsense")
	}
	// So many at once, and then one now and then.
	n := 0
	for range 10 {
		want := 0
		if w.Jeer(0, Yawn) == OK {
			n, want = n+1, 1
		}
		if got := count(run(w, w.Dt), EvJeer); got != want {
			t.Errorf("told of %d, not %d", got, want)
		}
	}
	if n != int(r.Burst) {
		t.Errorf("%d at once", n)
	}
	run(w, r.Every)
	if w.Jeer(0, Dare) != OK || w.Jeer(0, Dare) == OK {
		t.Error("should be one more by now, and only one")
	}
	run(w, r.Every+0.1)

	// It gets a hero off its mount, and breaks mounting up off, but it isn't
	// combat: the next try can come at once.
	w, me, _ = saddled(t)
	if w.Jeer(0, Laugh) != OK {
		t.Fatal("not while mounted")
	}
	if es := run(w, 0.1); w.Mounting(me) != 0 || w.Fray(me) != 0 || count(es, EvMount) != 1 {
		t.Errorf("mounted %v, in combat %v, told %d times", w.Mounting(me), w.Fray(me), count(es, EvMount))
	}
	mountUp(w, 2)
	run(w, 1)
	if w.Mounting(me) <= 0 {
		t.Error("it can't mount up again")
	}
	w.Jeer(0, Laugh)
	run(w, 0.1)
	if w.Mounting(me) != 0 {
		t.Error("it goes on mounting up")
	}
	run(w, r.Every)
	w.kill(nil, me)
	if w.Jeer(0, Tears) != OK || count(run(w, 0.1), EvJeer) != 1 {
		t.Error("the dead can't")
	}
}
