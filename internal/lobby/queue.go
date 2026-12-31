package lobby

import (
	"math"
	"slices"
	"time"

	"gatepath/internal/rating"
)

// The queue looks for six people of about the same rating. How far apart
// they may be grows with waiting, each player at their own pace, and two
// meet only once each is within the other's reach. Players who don't mind
// have no limit of their own, but still have to be within the others'. A
// party counts as one player there, and is never parted. Those who want ARAM
// wait among the others, but only meet each other.

// reach is how far from their own rating a player is matched just now.
func (l *Lobby) reach(p *player) float64 {
	if p.anyone {
		return math.Inf(1)
	}
	return l.cfg.Ladder.Reach(time.Since(p.since).Seconds())
}

func (l *Lobby) rating(p *player) rating.Player { return l.cfg.Book.Get(p.key) }

// strongest is the rating a player is matched by. A party's is that of its
// strongest member: a friend's low rating brings nobody weaker opponents.
func (l *Lobby) strongest(key string) float64 {
	pt := l.parties[key]
	if pt == nil {
		return l.cfg.Book.Get(key).Rating
	}
	top := math.Inf(-1)
	for _, m := range pt.mates {
		top = max(top, l.cfg.Book.Get(m.key).Rating)
	}
	return top
}

// group is who can only be matched together and on one team: a party, or
// one player.
type group struct {
	ps    []*player
	rate  float64 // what it is matched by
	sum   float64 // of all their ratings
	reach float64
	since time.Time
}

// queued is how many wait for ARAM, or for the usual game.
func (l *Lobby) queued(aram bool) (n int) {
	for _, p := range l.queue {
		if p.aram == aram {
			n++
		}
	}
	return n
}

// groups sorts those in the queue for ARAM, or for the usual game, into
// their groups, in the order they came.
func (l *Lobby) groups(aram bool) []*group {
	var out []*group
	of := map[*party]*group{}
	for _, p := range l.queue {
		if p.aram != aram {
			continue
		}
		pt := l.parties[p.key]
		g := of[pt]
		if pt == nil || g == nil {
			g = &group{rate: l.strongest(p.key), reach: l.reach(p), since: p.since}
			out = append(out, g)
			if pt != nil {
				of[pt] = g
			}
		}
		g.ps = append(g.ps, p)
		g.sum += l.rating(p).Rating
	}
	return out
}

// choose finds the players of the next match and their teams, or nobody if
// it is better to wait. Everyone is tried as the one the match is made
// around, those who have waited longest first.
func (l *Lobby) choose(aram bool) (ps []*player, teams []int) {
	seats := 2 * l.cfg.Set.Rules.TeamSize
	all := l.groups(aram)
	for _, g := range all {
		waited := time.Since(g.since)
		if waited <= l.cfg.BotsAfter && l.queued(aram) < seats {
			return nil, nil // and those after g have waited less
		}
		gs := l.around(g, all)
		n := 0
		for _, x := range gs {
			n += len(x.ps)
		}
		if n < seats && waited <= l.cfg.BotsAfter {
			continue
		}
		on, _ := l.split(gs)
		for i, x := range gs {
			for _, p := range x.ps {
				ps, teams = append(ps, p), append(teams, on[i])
			}
		}
		return ps, teams
	}
	return nil, nil
}

// around gathers up to a match's worth of people who can all play with each
// other, starting from one group and taking those closest in rating first.
func (l *Lobby) around(first *group, all []*group) []*group {
	near := slices.Clone(all)
	far := func(g *group) float64 { return math.Abs(g.rate - first.rate) }
	slices.SortStableFunc(near, func(a, b *group) int {
		if d := far(a) - far(b); d != 0 {
			return int(math.Copysign(1, d))
		}
		return 0
	})
	gs, n, party := []*group{first}, len(first.ps), len(first.ps) > 1
	for _, g := range near {
		if n == 2*l.cfg.Set.Rules.TeamSize {
			break
		}
		if g == first || n+len(g.ps) > 2*l.cfg.Set.Rules.TeamSize {
			continue
		}
		if slices.ContainsFunc(gs, func(o *group) bool {
			return math.Abs(g.rate-o.rate) > min(g.reach, o.reach)
		}) {
			continue
		}
		with := append(slices.Clip(gs), g)
		if party || len(g.ps) > 1 { // three pairs are six people, but not two teams
			if _, ok := l.split(with); !ok {
				continue
			}
			party = true
		}
		gs, n = with, n+len(g.ps)
	}
	return gs
}

// split makes the fairest two teams of some groups: as many people on each,
// then the same rating. It gives each group's team, and whether they fit
// into two teams at all.
func (l *Lobby) split(gs []*group) ([]int, bool) {
	size := l.cfg.Set.Rules.TeamSize
	best, at := math.Inf(1), 0
	for mask := range 1 << len(gs) { // a bit for each: whether it is on team 1
		n, sum := [2]int{}, [2]float64{}
		for i, g := range gs {
			t := mask >> i & 1
			n[t] += len(g.ps)
			sum[t] += g.sum
		}
		if n[0] > size || n[1] > size {
			continue
		}
		cost := 1e8 * math.Abs(float64(n[0]-n[1]))
		if n[0] > 0 && n[1] > 0 {
			cost += math.Abs(sum[1]/float64(n[1]) - sum[0]/float64(n[0]))
		}
		if cost < best {
			best, at = cost, mask
		}
	}
	teams := make([]int, len(gs))
	for i := range gs {
		teams[i] = at >> i & 1
	}
	return teams, !math.IsInf(best, 1)
}
