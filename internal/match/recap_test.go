package match

import (
	"testing"
	"time"

	"gatepath/internal/nav"
	"gatepath/internal/sim"
)

// Only the player who died is told of what, again after coming back.
func TestRecapIsSent(t *testing.T) {
	t.Parallel()
	m, ctx := start(t)
	a, b := join0(t, m, ctx, "a", nil), join0(t, m, ctx, "b", nil)
	u := m.World().Heroes[0]
	m.World().ScriptDamage(u.ID, 1e5)
	if u.Alive {
		t.Fatal("still alive")
	}
	go m.Run(ctx)
	tick(400*time.Millisecond, func() { a.Update(nav.Order{}); b.Update(nav.Order{}) })
	if b.Recap != nil {
		t.Errorf("somebody else was told %+v", b.Recap)
	}
	again := join(t, m, ctx, "a", nil)
	tick(400*time.Millisecond, func() { again.Update(nav.Order{}); b.Update(nav.Order{}) })
	if a.Recap == nil || again.Recap == nil {
		t.Fatalf("told %+v, then %+v", a.Recap, again.Recap)
	}
	if x := again.Recap.Blows; len(x) != 1 || x[0].How != sim.BlowMap || x[0].Damage != 1e5 || x[0].Seat != -1 {
		t.Errorf("told %+v", x)
	}
}
