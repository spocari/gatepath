package lobby

import (
	"slices"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/match"
)

// Both teams are offered each role as often, and neither seat across from
// the other has it better; still a team can go without a role.
func TestDeal(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	size, n := set.Rules.TeamSize, 4000
	without, dealt := 0, [2]map[string]int{{}, {}}
	for seed := range uint64(n) {
		offers := Deal(set, seed)
		if len(offers) != 2*size {
			t.Fatalf("%d offers", len(offers))
		}
		all := map[string]int{}
		for i, o := range offers {
			roles := map[string]int{}
			if len(o) != set.Rules.ARAMChoices {
				t.Fatalf("seed %d: seat %d gets %v", seed, i, o)
			}
			for j, id := range o {
				if slices.Contains(o[:j], id) {
					t.Fatalf("seed %d: seat %d gets %v", seed, i, o)
				}
				role := set.Heroes[set.Hero(id)].Role
				roles[role]++
				all[role]++
				dealt[i/size][id]++
				if i >= size { // take away what the seat across has
					roles[role] -= 2
				}
			}
			if i < size {
				continue
			}
			for _, id := range offers[i-size] {
				roles[set.Heroes[set.Hero(id)].Role]++
			}
			for role, d := range roles {
				if d != 0 {
					t.Fatalf("seed %d: seats %d and %d aren't offered %s alike: %v, %v", seed, i-size, i, role, offers[i-size], o)
				}
			}
		}
		if len(all) < 3 {
			without++
		}
	}
	if without == 0 {
		t.Error("no team ever goes without a role")
	}
	// Every hero turns up as often as any other, on both sides.
	want := float64(n*size*set.Rules.ARAMChoices) / float64(len(set.Heroes))
	for team := range dealt {
		for i := range set.Heroes {
			id := set.Heroes[i].ID
			if x := float64(dealt[team][id]) / want; x < 0.93 || x > 1.07 {
				t.Errorf("team %d is dealt %s %.2f times as often as it should be", team, id, x)
			}
		}
	}
}

// Bots keep to what their seats are dealt, and take the roles left over.
func TestBotsKeepToTheDeal(t *testing.T) {
	set, _ := data.Load()
	for seed := range uint64(200) {
		offers := Deal(set, seed)
		for i, s := range Seats(set, []match.SeatConfig{{Team: 1, Hero: offers[3][0], Name: "W", Token: "x"}}, seed, offers) {
			if !slices.Contains(offers[i], s.Hero) {
				t.Fatalf("seed %d: seat %d plays %s, out of %v", seed, i, s.Hero, offers[i])
			}
		}
	}
}

func TestARAM(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: 1500 * time.Millisecond})
	set := l.cfg.Set
	a, b, c := connect(t, base, "aaa"+sess), connect(t, base, "bbb"+sess), connect(t, base, "ccc"+sess)
	a.ask(Request{Type: "queue", ARAM: true})
	b.ask(Request{Type: "queue", ARAM: true})
	c.ask(Request{Type: "queue"})
	c.until("the queue", func(s Status) bool { return s.State == "queue" && !s.ARAM && s.Queued == 1 })
	b.until("the queue for ARAM", func(s Status) bool { return s.State == "queue" && s.ARAM && s.Queued == 2 })
	if s := c.until("picking", picking); s.Pick.Offer != nil || slices.Contains(l.arams, s.Pick.Map) {
		t.Errorf("the usual queue leads to %+v", s.Pick)
	}
	s := a.until("picking", picking)
	b.until("picking", picking)
	people := 0
	for _, x := range s.Pick.Seats {
		if !x.Bot {
			people++
		}
	}
	mine := s.Pick.Offer
	if people != 2 || len(mine) != set.Rules.ARAMChoices || !slices.Contains(l.arams, s.Pick.Map) || !slices.Contains(mine, you(s).Hero) {
		t.Fatalf("began with %d people and %+v", people, s.Pick)
	}
	// What wasn't dealt isn't to be had.
	other := slices.IndexFunc(set.Heroes, func(h data.Hero) bool { return !slices.Contains(mine, h.ID) })
	a.ask(Request{Type: "hero", Hero: set.Heroes[other].ID})
	a.ask(Request{Type: "ready", Ready: true, Hero: set.Heroes[other].ID})
	if s = a.until("being ready", func(s Status) bool { return you(s).Ready }); !slices.Contains(mine, you(s).Hero) {
		t.Errorf("got %s, out of %v", you(s).Hero, mine)
	}
	next := mine[0]
	if next == you(s).Hero {
		next = mine[1]
	}
	a.ask(Request{Type: "hero", Hero: next})
	a.until("another of them", func(s Status) bool { return you(s).Hero == next && !you(s).Ready })
	// Whoever leaves sends the other back to the same queue.
	b.ask(Request{Type: "leave"})
	a.until("the queue again", func(s Status) bool { return s.State == "queue" && s.ARAM })
	s = a.until("picking again", picking)
	a.ask(Request{Type: "hero", Hero: s.Pick.Offer[1]})
	a.ask(Request{Type: "ready", Ready: true})
	a.until("the match", inMatch)
	if x := a.play(); x.Hero.ID != s.Pick.Offer[1] || x.Welcome.Map.ID != s.Pick.Map {
		t.Errorf("plays %s on %s", x.Hero.ID, x.Welcome.Map.ID)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, m := range l.matches {
		if m.mode == "aram" && len(m.rated) != 0 {
			t.Error("an ARAM match moves ratings")
		}
	}
}
