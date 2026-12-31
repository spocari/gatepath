package match

import (
	"context"
	"math"
	"reflect"
	"testing"

	"gatepath/internal/nav"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/replay"
	"gatepath/internal/sim"
)

// wire is a player's connection that writes down what comes over it.
type wire struct{ rec *replay.Recorder }

func (w *wire) Send(b []byte) error {
	if b[0] == proto.MsgWelcome {
		w.rec = replay.NewRecorder(b)
	} else {
		w.rec.Add(b)
	}
	return nil
}
func (w *wire) SendDatagram(b []byte) error              { return w.Send(b) }
func (w *wire) Recv(ctx context.Context) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }
func (w *wire) Close(string)                             {}
func (w *wire) Kind() string                             { return "wire" }

// A replay shows what the match was, and going to a place in it shows the
// same as watching up to there.
func TestReplay(t *testing.T) {
	m, _ := start(t)
	w := m.World()
	c := &wire{}
	m.take(incoming{seat: 0, conn: c})
	at := map[uint32]nav.Vec{}
	deaths := 0
	for range 30 * 150 {
		m.seats[0].brain.Think(w) // nobody plays
		m.Step()
		if w.Tick == 30*60 {
			w.ScriptDamage(w.Heroes[0].ID, 1e6)
		}
		m.send()
		at[uint32(w.Tick)] = w.Heroes[0].Pos()
		for _, e := range w.Events {
			if e.Kind == sim.EvDeath && e.Unit == w.Heroes[0].ID {
				deaths++
			}
		}
	}
	file := c.rec.Bytes()
	t.Logf("%d kB for %.0f s", len(file)/1024, w.Time)
	tape, err := replay.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	whole, err := netclient.Watch(tape)
	if err != nil {
		t.Fatal(err)
	}
	jumps, err := netclient.Watch(tape)
	if err != nil {
		t.Fatal(err)
	}
	heard := 0
	for {
		place, _, to := whole.Place()
		if place >= to {
			break
		}
		whole.Update(nav.Order{})
		for _, e := range whole.Events() {
			if sim.EventKind(e.Kind) == sim.EvDeath && e.Unit == w.Heroes[0].ID {
				heard++
			}
		}
		// Drawn as late as in a match, between ticks 0.4 apart.
		drawn := place + 1 - netclient.Delay*30
		if p, ok := at[uint32(drawn)]; ok && whole.Me().Dist(p) > 0.4 && whole.Last().Self.Alive {
			if q := at[uint32(drawn)+3]; q.Dist(p) < 1 { // or it was a jump
				t.Fatalf("tick %.0f: the hero is at %v, and was at %v", drawn, whole.Me(), p)
			}
		}
		if n := int(place) + 1; n%997 == 0 {
			jumps.Seek(float64(n))
			whole.Between(0.5)
			jumps.Between(0.5)
			if d := whole.Me().Dist(jumps.Me()); d > 1e-6 {
				t.Errorf("tick %d: %.2f tiles apart", n, d)
			}
			if !reflect.DeepEqual(whole.Last(), jumps.Last()) || !reflect.DeepEqual(whole.Scores, jumps.Scores) ||
				!reflect.DeepEqual(whole.Kit, jumps.Kit) || !reflect.DeepEqual(whole.Recap, jumps.Recap) {
				t.Errorf("tick %d: going there shows something else", n)
			}
			if a, b := whole.Units(), jumps.Units(); len(a) != len(b) {
				t.Errorf("tick %d: %d units, or %d", n, len(a), len(b))
			}
		}
	}
	if deaths == 0 || heard != deaths {
		t.Errorf("heard of %d deaths out of %d", heard, deaths)
	}
	_, from, to := jumps.Place()
	for _, x := range []float64{to + 1e9, -5, math.Inf(1), from} {
		jumps.Seek(x)
		if p, _, _ := jumps.Place(); p < from || p > to || jumps.Last() == nil {
			t.Errorf("went to %g for %g", p, x)
		}
	}
	if whole.Recap == nil || len(whole.Scores.Seats) != 6 {
		t.Error("the recap or the scores are missing")
	}
}
