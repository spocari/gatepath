package lobby

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"gatepath/internal/proto"
)

// signedIn connects somebody with an account of that name.
func signedIn(t *testing.T, base, name string) *user {
	t.Helper()
	s := name + "-" + sess
	if code, a := post(t, base, "register", proto.AccountRequest{Session: s, Name: name, Password: "correct horse"}); code != 200 {
		t.Fatalf("%s: %d %+v", name, code, a)
	}
	u := connect(t, base, s)
	u.until("being signed in", func(s Status) bool { return s.Account == name })
	return u
}

func friend(name string, ok func(Friend) bool) func(Status) bool {
	return func(s Status) bool {
		return slices.ContainsFunc(s.Friends, func(f Friend) bool { return f.Name == name && ok(f) })
	}
}

func online(f Friend) bool { return f.Online && !f.Playing }

func refused(s Status) bool { return s.Error != "" }

func partyOf(n int) func(Status) bool {
	return func(s Status) bool { return s.Party != nil && len(s.Party.Members) == n }
}

func befriended(t *testing.T, a, b *user, an, bn string) {
	t.Helper()
	a.ask(Request{Type: "friend", Name: bn})
	b.until("a request", friend(an, func(f Friend) bool { return f.Asks && !f.Online }))
	b.ask(Request{Type: "friend", Name: an})
	a.until("a friend", friend(bn, online))
	b.until("a friend", friend(an, online))
}

func join(t *testing.T, leader, u *user, ln, un string, n int) {
	t.Helper()
	leader.ask(Request{Type: "invite", Name: un})
	u.until("an invitation", func(s Status) bool { return slices.Contains(s.Invites, ln) })
	u.ask(Request{Type: "accept", Name: ln})
	u.until("the party", partyOf(n))
	leader.until("them in the party", partyOf(n))
}

func TestFriendsSeeEachOther(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	g := connect(t, base, "guest-"+sess)
	g.ask(Request{Type: "friend", Name: "Kay"})
	g.until("a refusal", refused)

	kay, kim := signedIn(t, base, "Kay"), signedIn(t, base, "Kim")
	kay.ask(Request{Type: "friend", Name: "kim"})
	// Whether they are here is not to be found out by asking.
	kay.until("the request", friend("Kim", func(f Friend) bool { return f.Asked && !f.Online }))
	kay.ask(Request{Type: "invite", Name: "Kim"})
	kay.until("a refusal: no friend yet", refused)
	kim.ask(Request{Type: "friend", Name: "Kay"})
	kay.until("a friend", friend("Kim", online))

	kim.ask(Request{Type: "bots"})
	kay.until("a friend playing", friend("Kim", func(f Friend) bool { return f.Online && f.Playing }))
	kay.ask(Request{Type: "invite", Name: "Kim"})
	kay.until("a refusal: they play", refused)
	kim.ask(Request{Type: "leave"})
	kay.until("a friend back", friend("Kim", online))
	kim.c.Close("")
	kay.until("a friend gone", friend("Kim", func(f Friend) bool { return !f.Online }))
	kay.ask(Request{Type: "unfriend", Name: "Kim"})
	kay.until("nobody", func(s Status) bool { return len(s.Friends) == 0 })
}

// A party of two and a third person: the two are never against each other.
func TestPartyQueues(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{BotsAfter: 1500 * time.Millisecond})
	kay, kim, foe := signedIn(t, base, "Kay"), signedIn(t, base, "Kim"), connect(t, base, "foe"+sess)
	befriended(t, kay, kim, "Kay", "Kim")
	join(t, kay, kim, "Kay", "Kim", 2)

	kim.ask(Request{Type: "queue"})
	kim.until("a refusal: Kay leads", refused)
	queued := func(s Status) bool { return s.State == "queue" }
	idle := func(s Status) bool { return s.State == "idle" }
	kay.ask(Request{Type: "queue"})
	kay.until("the queue", queued)
	kim.until("the queue", queued)
	l.mu.Lock()
	if len(l.queue) != 2 {
		t.Errorf("%d in the queue", len(l.queue))
	}
	l.mu.Unlock()
	kim.ask(Request{Type: "leave"}) // one goes, all go
	kay.until("being out", func(s Status) bool { return idle(s) && refused(s) })

	foe.ask(Request{Type: "queue"})
	kay.ask(Request{Type: "queue"})
	for _, u := range []*user{kay, kim, foe} {
		u.until("picking", picking)
	}
	if kay.last.Pick.Team != kim.last.Pick.Team || kay.last.Pick.Team == foe.last.Pick.Team {
		t.Errorf("teams %d, %d and %d", kay.last.Pick.Team, kim.last.Pick.Team, foe.last.Pick.Team)
	}
	foe.ask(Request{Type: "leave"})
	kay.until("the queue again", queued)
	kim.until("the queue again", queued)
	kay.until("picking", picking)
	kim.until("picking", picking)
	kim.ask(Request{Type: "leave"}) // but not without one of the party
	kay.until("not looking", idle)

	kay.ask(Request{Type: "bots"})
	kay.ready("wick")
	kim.ready("basalt")
	kay.until("a match", inMatch)
	kim.until("a match", inMatch)
	if a, b := kay.play(), kim.play(); a.Team != b.Team {
		t.Error("against each other in practice")
	}
	kim.ask(Request{Type: "leave"})
	kim.until("the party after the match", func(s Status) bool { return idle(s) && s.Party != nil })
	kim.ask(Request{Type: "quit"})
	kay.until("the party's end", func(s Status) bool { return s.Party == nil })
}

func TestPartyInRooms(t *testing.T) {
	t.Parallel()
	_, base := serve(t, Config{})
	kay, kim, other := signedIn(t, base, "Kay"), signedIn(t, base, "Kim"), connect(t, base, "oth"+sess)
	befriended(t, kay, kim, "Kay", "Kim")
	join(t, kay, kim, "Kay", "Kim", 2)
	other.ask(Request{Type: "create"})
	code := other.until("a room", func(s Status) bool { return s.Room != nil }).Room.Code
	kay.ask(Request{Type: "join", Code: code})
	r := kim.until("the room", func(s Status) bool { return s.Room != nil && len(s.Room.Members) == 3 }).Room
	if r.Members[1].Team != 1 || r.Members[2].Team != 1 {
		t.Errorf("not on one team: %+v", r.Members)
	}
	kay.ask(Request{Type: "leave"})
	kim.until("leaving along", func(s Status) bool { return s.Room == nil && s.State == "idle" })
	kay.ask(Request{Type: "create"})
	r = kim.until("the party's room", func(s Status) bool { return s.Room != nil && len(s.Room.Members) == 2 }).Room
	if r.Members[0].Team != r.Members[1].Team || !r.Members[0].Leader || r.Members[0].Name != "Kay" {
		t.Errorf("%+v", r.Members)
	}
}

func TestPartyComesAndGoes(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	kay, kim, ann := signedIn(t, base, "Kay"), signedIn(t, base, "Kim"), signedIn(t, base, "Ann")
	befriended(t, kay, kim, "Kay", "Kim")
	befriended(t, kim, ann, "Kim", "Ann")
	kay.ask(Request{Type: "invite", Name: "Kim"})
	kim.until("an invitation", func(s Status) bool { return len(s.Invites) == 1 })
	kim.ask(Request{Type: "decline", Name: "Kay"})
	kay.until("a no", func(s Status) bool { return refused(s) && s.Party == nil })
	join(t, kay, kim, "Kay", "Kim", 2)
	join(t, kim, ann, "Kim", "Ann", 3) // a friend's friend

	// A reload keeps the place.
	ann.c.Close("")
	kay.until("Ann away", func(s Status) bool { return partyOf(3)(s) && s.Party.Members[2].Away })
	kay.ask(Request{Type: "queue"})
	kay.until("a refusal: Ann isn't here", refused)
	ann = connect(t, base, "Ann-"+sess)
	ann.until("the party", partyOf(3))
	kay.until("Ann back", func(s Status) bool { return partyOf(3)(s) && !s.Party.Members[2].Away })
	kay.ask(Request{Type: "queue"})
	ann.until("the queue", func(s Status) bool { return s.State == "queue" })
	ann.ask(Request{Type: "remove", Name: "Kay"}) // isn't theirs to say
	kay.ask(Request{Type: "remove", Name: "ann"})
	ann.until("being out", func(s Status) bool { return s.Party == nil && s.State == "idle" })
	kay.until("two", partyOf(2))

	// Signing out leaves it at once, a broken connection after a while.
	post(t, base, "logout", proto.AccountRequest{Session: "Kay-" + sess})
	kim.until("being alone", func(s Status) bool { return s.Party == nil })
	join(t, kim, ann, "Kim", "Ann", 2)
	ann.c.Close("")
	kim.until("Ann away", func(s Status) bool { return partyOf(2)(s) && s.Party.Members[1].Away })
	l.mu.Lock()
	for _, pt := range l.parties {
		pt.mates[1].gone = time.Now().Add(-absence - time.Second)
	}
	l.mu.Unlock()
	kim.until("Ann's place given up", func(s Status) bool { return s.Party == nil })
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.parties)+len(l.invited) != 0 {
		t.Errorf("%d in parties, %d invited", len(l.parties), len(l.invited))
	}
}

func TestInvitationsRunOut(t *testing.T) {
	t.Parallel()
	l, base := serve(t, Config{})
	kay, kim := signedIn(t, base, "Kay"), signedIn(t, base, "Kim")
	befriended(t, kay, kim, "Kay", "Kim")
	kay.ask(Request{Type: "invite", Name: "Kim"})
	kim.until("an invitation", func(s Status) bool { return len(s.Invites) == 1 })
	l.mu.Lock()
	for _, vs := range l.invited {
		vs[0].ends = time.Now().Add(-time.Second)
	}
	l.mu.Unlock()
	kim.until("its end", func(s Status) bool { return len(s.Invites) == 0 })
	kay.until("the party's end", func(s Status) bool { return s.Party == nil })
	kim.ask(Request{Type: "accept", Name: "Kay"})
	kim.until("a refusal", refused)
}

// parties makes parties of the queue's first players, of these sizes.
func parties(l *Lobby, sizes ...int) {
	i := 0
	for _, n := range sizes {
		pt := &party{}
		for range n {
			pt.mates = append(pt.mates, &mate{key: l.queue[i].key})
			l.parties[l.queue[i].key] = pt
			i++
		}
	}
}

func TestPartiesFitIntoTeams(t *testing.T) {
	for _, c := range []struct {
		people int
		sizes  []int
		waited float64
		want   int
	}{
		{6, []int{3, 3}, 5, 6},
		{6, []int{3, 2}, 5, 6},
		{6, []int{2, 2}, 5, 6},
		{6, []int{2, 2, 2}, 5, 0}, // no two teams of three in that
		{6, []int{2, 2, 2}, 181, 4},
		{7, []int{2, 2, 2}, 5, 0},
		{8, []int{2, 2, 2}, 5, 6},
		{3, []int{3}, 181, 3},
	} {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			l := queueOf(t, slices.Repeat([]waiting{{rating: 1000, waited: c.waited}}, c.people)...)
			parties(l, c.sizes...)
			ps, teams := l.choose(false)
			if len(ps) != c.want {
				t.Fatalf("picked %d", len(ps))
			}
			on, n := map[*party]int{}, [2]int{}
			for i, p := range ps {
				n[teams[i]]++
				if pt := l.parties[p.key]; pt != nil {
					if was, ok := on[pt]; ok && was != teams[i] {
						t.Error("a party on both teams")
					}
					on[pt] = teams[i]
				}
			}
			if max(n[0], n[1]) > 3 {
				t.Errorf("teams of %v", n)
			}
			for pt := range on {
				for _, m := range pt.mates {
					if !slices.ContainsFunc(ps, func(p *player) bool { return p.key == m.key }) {
						t.Error("a party torn apart")
					}
				}
			}
		})
	}
}

// Bringing a beginner along doesn't bring beginners as opponents.
func TestPartyMeetsItsStrongest(t *testing.T) {
	ws := []waiting{{1500, 5, false}, {1000, 5, false}}
	for range 4 {
		ws = append(ws, waiting{1000, 5, false})
	}
	l := queueOf(t, ws...)
	parties(l, 2)
	if ps, _ := l.choose(false); len(ps) != 0 {
		t.Errorf("picked %d", len(ps))
	}
}
