package lobby

import (
	"fmt"
	"math"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/match"
	"gatepath/internal/proto"
	"gatepath/internal/rating"
)

type waiting struct {
	rating float64
	hero   string
	waited float64 // seconds
	anyone bool
}

// queueOf is a lobby whose clock doesn't run, with people in its queue.
func queueOf(t *testing.T, ws ...waiting) *Lobby {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	l := New(Config{Set: set})
	l.stop()
	size := set.Rules.TeamSize
	for i, w := range ws {
		p := &player{session: fmt.Sprintf("player %d", i), hero: w.hero, anyone: w.anyone,
			since: time.Now().Add(-time.Duration(w.waited * float64(time.Second)))}
		// Play against a stand-in until the rating is about right.
		for n := 0; n < 3000 && math.Abs(l.rating(p).Rating-w.rating) > 8; n++ {
			win := 0
			if l.rating(p).Rating > w.rating {
				win = 1
			}
			foe := fmt.Sprintf("foe %d %d", i, n)
			l.cfg.Book.Record([]rating.Seat{{Key: rating.Key(p.session)}, {Key: foe, Team: 1}}, win, size)
		}
		l.queue = append(l.queue, p)
	}
	return l
}

func TestPickByRating(t *testing.T) {
	trio := []string{"basalt", "cinder", "wick"}
	near, far := 1000.0, 1300.0
	var ws []waiting
	for i := range 9 { // six near, three far, mixed
		r := near
		if i%3 == 2 {
			r = far
		}
		ws = append(ws, waiting{rating: r, hero: trio[i/3], waited: 5})
	}
	l := queueOf(t, ws...)
	ps, teams := l.pick()
	if len(ps) != 6 {
		t.Fatalf("picked %d", len(ps))
	}
	n := 0
	for i, p := range ps {
		if l.rating(p).Rating > 1150 {
			t.Error("picked a player far stronger than the rest")
		}
		n += teams[i]
	}
	if n != 3 {
		t.Errorf("%d on team 1", n)
	}
}

func TestReachGrows(t *testing.T) {
	build := func(waited float64, anyone, all bool) *Lobby {
		var ws []waiting
		for i := range 6 {
			w := waiting{rating: 1000, hero: []string{"basalt", "cinder", "wick"}[i%3], waited: waited, anyone: all}
			if i == 5 {
				w.rating, w.anyone = 1300, anyone
			}
			ws = append(ws, w)
		}
		return queueOf(t, ws...)
	}
	for _, c := range []struct {
		waited      float64
		anyone, all bool
		want        bool
	}{
		{5, false, false, false}, // 300 apart, too soon
		{90, false, false, true}, // everyone's reach has grown to them
		{5, true, false, false},  // one doesn't mind, but the others do
		{5, false, true, false},  // the same the other way round
		{5, true, true, true},    // nobody minds
	} {
		ps, _ := build(c.waited, c.anyone, c.all).pick()
		if (len(ps) == 6) != c.want {
			t.Errorf("waited %v, anyone %v, all %v: picked %d", c.waited, c.anyone, c.all, len(ps))
		}
	}
}

func TestOneFarOffHoldsNobodyUp(t *testing.T) {
	ws := []waiting{{rating: 1700, hero: "wick", waited: 60}}
	for i := range 6 {
		ws = append(ws, waiting{rating: 1000, hero: []string{"basalt", "cinder", "wick"}[i%3], waited: 2})
	}
	if ps, _ := queueOf(t, ws...).pick(); len(ps) != 6 {
		t.Errorf("picked %d", len(ps))
	}
}

func TestBotsAfterThreeMinutes(t *testing.T) {
	for _, c := range []struct {
		waited float64
		want   int
	}{{170, 0}, {181, 2}} { // the third is out of everyone's reach
		l := queueOf(t, waiting{1000, "wick", c.waited, false}, waiting{1050, "wick", 3, false}, waiting{1700, "wick", 3, false})
		ps, teams := l.pick()
		if len(ps) != c.want {
			t.Errorf("after %v s picked %d, not %d", c.waited, len(ps), c.want)
		}
		if len(ps) == 2 && teams[0] == teams[1] {
			t.Error("both on one team")
		}
	}
}

func TestSplitIsFair(t *testing.T) {
	var ws []waiting
	for i, r := range []float64{1200, 1000, 1200, 1000, 1200, 1000} {
		ws = append(ws, waiting{rating: r, hero: []string{"basalt", "cinder", "wick"}[i/2], waited: 100, anyone: true})
	}
	l := queueOf(t, ws...)
	ps, teams := l.pick()
	sum, roles := [2]float64{}, [2]map[string]bool{{}, {}}
	for i, p := range ps {
		sum[teams[i]] += l.rating(p).Rating
		roles[teams[i]][l.role(p)] = true
	}
	if d := math.Abs(sum[0]-sum[1]) / 3; d > 90 || len(roles[0]) != 3 || len(roles[1]) != 3 {
		t.Errorf("teams %.0f apart on average, roles %v", d, roles)
	}
}

// From the queue to a match to new ratings on the page.
func TestRatedMatch(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: 200 * time.Millisecond})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	idle := a.until("a rating", func(s Status) bool { return s.Rank != "" })
	if idle.Rating != 1000 || idle.Games != 0 {
		t.Errorf("started at %+v", idle)
	}
	a.ask(Request{Type: "queue", Hero: "cinder", Anyone: true})
	b.ask(Request{Type: "queue", Hero: "cinder"})
	id := a.until("a match", inMatch).Ticket.Match
	b.until("a match", inMatch)
	l.mu.Lock()
	m := l.matches[id]
	l.mu.Unlock()
	if len(m.rated) != 2 {
		t.Fatalf("%d players to rate", len(m.rated))
	}
	l.rate(m, match.Result{ID: id, Winner: 0, Seats: make([]proto.Score, 6)})
	for i, x := range m.rated {
		p := l.cfg.Book.Get(x.key)
		if won := x.seat < 3; p.Games != 1 || won != (p.Last > 0) {
			t.Errorf("player %d of seat %d is at %+v after team 0 won", i, x.seat, p)
		}
	}
}

// The same person in two tabs can't meet themselves.
func TestTwoTabs(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "aaa"+sess)
	a.ask(Request{Type: "queue"})
	a.until("the queue", func(s Status) bool { return s.State == "queue" })
	b.ask(Request{Type: "queue"})
	b.until("the queue", func(s Status) bool { return s.State == "queue" })
	a.until("being sent off", func(s Status) bool { return s.State == "idle" && s.Error != "" })
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.queue) != 1 {
		t.Errorf("%d in the queue", len(l.queue))
	}
}

func BenchmarkPick(b *testing.B) {
	set, _ := data.Load()
	l := New(Config{Set: set})
	l.stop()
	for i := range 1000 { // all of one role: no match, so the most work
		l.queue = append(l.queue, &player{session: fmt.Sprint(i), hero: "wick", since: time.Now()})
	}
	for b.Loop() {
		l.pick()
	}
}
