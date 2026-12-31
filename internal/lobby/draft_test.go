package lobby

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"gatepath/internal/data"
)

func you(s Status) (x Seat) {
	for _, y := range s.Pick.Seats {
		if y.You {
			x = y
		}
	}
	return x
}

func TestPickAnyHeroUnseenByTheOthers(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{BotsAfter: 200 * time.Millisecond})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	a.ask(Request{Type: "queue", Hero: "wick"})
	b.ask(Request{Type: "queue", Hero: "wick"})
	s := a.until("picking", picking)
	if s.Pick.Left < 28000 || s.Pick.Left > 30000 || len(s.Pick.Seats) != 6 || you(s).Hero != "wick" {
		t.Errorf("began with %+v", s.Pick)
	}
	b.until("picking", picking)
	b.ask(Request{Type: "hero", Hero: "basalt"})
	b.until("own pick", func(s Status) bool { return you(s).Hero == "basalt" })
	b.ask(Request{Type: "ready", Ready: true})
	s = a.until("the other being ready", func(s Status) bool {
		for _, x := range s.Pick.Seats {
			if x.Ready && !x.You {
				return true
			}
		}
		return false
	})
	set, _ := data.Load()
	bots := map[string]bool{}
	for _, x := range s.Pick.Seats {
		if x.Team != s.Pick.Team && x.Hero != "" {
			t.Errorf("sees the other team's %+v", x)
		}
		if x.Team == s.Pick.Team && x.Bot {
			bots[set.Heroes[set.Hero(x.Hero)].Role] = true
		}
	}
	if !bots["tank"] || !bots["damage"] {
		t.Errorf("bots don't fill the roles left: %v", bots)
	}
	// Changing one's mind takes the ready back.
	b.ask(Request{Type: "hero", Hero: "wick"})
	b.until("not ready any more", func(s Status) bool { return you(s).Hero == "wick" && !you(s).Ready })
	b.ask(Request{Type: "ready", Ready: true})
	a.ask(Request{Type: "ready", Ready: true})
	b.until("the match", inMatch)
	if c := b.play(); c.Hero.ID != "wick" {
		t.Errorf("plays %s", c.Hero.ID)
	}
}

// Practice is on the map asked for; the queue plays them all.
func TestMaps(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{PickFor: 100 * time.Millisecond, BotsAfter: time.Millisecond})
	if len(l.maps) < 2 {
		t.Fatal(l.maps)
	}
	for _, id := range l.maps {
		u := connect(t, base, id+sess)
		u.ask(Request{Type: "bots", Map: id})
		if s := u.until("picking", picking); s.Pick.Map != id {
			t.Errorf("asked for %s, got %s", id, s.Pick.Map)
		}
		u.until("the match", inMatch)
		if c := u.play(); c.Welcome.Map.ID != id {
			t.Errorf("asked for %s, plays %s", id, c.Welcome.Map.ID)
		}
	}
	// In a room the leader says.
	a, b := connect(t, base, "roomA"+sess), connect(t, base, "roomB"+sess)
	a.ask(Request{Type: "create", Map: "nowhere"})
	s := a.until("a room", func(s Status) bool { return s.Room != nil })
	if s.Room.Map != "" {
		t.Errorf("made up a map: %q", s.Room.Map)
	}
	b.ask(Request{Type: "join", Code: s.Room.Code})
	b.until("in it", func(s Status) bool { return s.Room != nil })
	b.ask(Request{Type: "map", Map: l.maps[1]})
	a.ask(Request{Type: "map", Map: l.maps[0]})
	b.until("the leader's map", func(s Status) bool {
		if s.Room.Map == l.maps[1] {
			t.Error("not the leader's to say")
		}
		return s.Room.Map == l.maps[0]
	})
	seen := map[string]bool{}
	for i := range 60 {
		u := connect(t, base, fmt.Sprintf("queue%02d", i)+sess)
		u.ask(Request{Type: "bots"})
		seen[u.until("picking", picking).Pick.Map] = true
		u.ask(Request{Type: "leave"})
	}
	for _, id := range l.maps { // one for ARAM has to be asked for
		if seen[id] == slices.Contains(l.arams, id) {
			t.Errorf("any map: %v, with %v for ARAM", seen, l.arams)
		}
	}
}

// Whoever does nothing plays what they played last.
func TestPickTimeRunsOut(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{PickFor: 300 * time.Millisecond})
	u := connect(t, base, "abc"+sess)
	u.ask(Request{Type: "bots", Hero: "cinder"})
	u.until("the match", inMatch)
	if c := u.play(); c.Hero.ID != "cinder" {
		t.Errorf("plays %s", c.Hero.ID)
	}
}

func TestLeavingWhilePicking(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: time.Second})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	a.ask(Request{Type: "queue"})
	b.ask(Request{Type: "queue"})
	a.until("picking", picking)
	b.until("picking", picking)
	l.mu.Lock()
	l.cfg.BotsAfter = time.Hour
	l.mu.Unlock()
	a.ask(Request{Type: "leave"})
	a.until("being out", func(s Status) bool { return s.State == "idle" })
	b.until("being told", func(s Status) bool { return s.State == "queue" && s.Error != "" })
	if b.last.Waited < 1 {
		t.Error("lost the time already waited")
	}
}

func TestLeavingARoomsPick(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	a, b, c := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess), connect(t, base, "ccc"+sess)
	a.ask(Request{Type: "create"})
	code := a.until("a room", func(s Status) bool { return s.Room != nil }).Room.Code
	b.ask(Request{Type: "join", Code: code})
	a.until("both", func(s Status) bool { return len(s.Room.Members) == 2 })
	a.ask(Request{Type: "start"})
	b.until("picking", picking)
	c.ask(Request{Type: "join", Code: code})
	c.until("a refusal", func(s Status) bool { return s.Error != "" && s.State == "idle" })
	b.ask(Request{Type: "leave"})
	for _, u := range []*user{a, b} {
		u.until("the room again", func(s Status) bool { return s.State == "room" && len(s.Room.Members) == 2 })
	}
	a.ask(Request{Type: "start"})
	a.until("picking again", picking)
}

// A page that reloads finds its pick again; one that stays away calls the
// match off.
func TestGoneWhilePicking(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: 200 * time.Millisecond})
	a, b := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess)
	a.ask(Request{Type: "queue"})
	b.ask(Request{Type: "queue"})
	a.until("picking", picking)
	a.ask(Request{Type: "hero", Hero: "wick"})
	a.until("own pick", func(s Status) bool { return you(s).Hero == "wick" })
	a.c.Close("")
	a = connect(t, base, "aaa"+sess)
	if h := you(a.until("picking still", picking)).Hero; h != "wick" {
		t.Errorf("came back to %q", h)
	}
	a.c.Close("")
	for i := 0; ; i++ {
		time.Sleep(1100 * time.Millisecond) // the clock notices
		l.mu.Lock()
		noticed := false
		for d := range l.drafts {
			for _, m := range d.members {
				if !m.gone.IsZero() {
					m.gone, noticed = m.gone.Add(-patience), true
				}
			}
		}
		l.cfg.BotsAfter = time.Hour
		l.mu.Unlock()
		if noticed {
			break
		}
		if i > 4 {
			t.Fatal("nobody noticed")
		}
	}
	b.until("the queue again", func(s Status) bool { return s.State == "queue" })
}
