package lobby

import (
	"math"
	"math/bits"
	"slices"
	"time"

	"gatepath/internal/rating"
)

// The queue looks for six people of about the same rating. How far apart
// they may be grows with waiting, each player at their own pace, and two
// meet only once each is within the other's reach. Players who don't mind
// have no limit of their own, but still have to be within the others'.

// reach is how far from their own rating a player is matched just now.
func (l *Lobby) reach(p *player) float64 {
	if p.anyone {
		return math.Inf(1)
	}
	return l.cfg.Ladder.Reach(time.Since(p.since).Seconds())
}

func (l *Lobby) rating(p *player) rating.Player { return l.cfg.Book.Get(rating.Key(p.session)) }

func (l *Lobby) role(p *player) string { return l.cfg.Set.Heroes[l.cfg.Set.Hero(p.hero)].Role }

// pick chooses the players of the next match and their teams, or nobody if
// it is better to wait. Everyone is tried as the one the match is made
// around, those who have waited longest first.
func (l *Lobby) pick() (ps []*player, teams []int) {
	seats := 2 * l.cfg.Set.Rules.TeamSize
	// Look everyone up once: around looks at each pair.
	rate, reach := map[*player]float64{}, map[*player]float64{}
	for _, p := range l.queue {
		rate[p], reach[p] = l.rating(p).Rating, l.reach(p)
	}
	for _, p := range l.queue {
		waited := time.Since(p.since)
		if waited <= l.cfg.BotsAfter && len(l.queue) < seats {
			return nil, nil // and those after p have waited less
		}
		ps = l.around(p, rate, reach, true)
		if len(ps) < seats && waited > l.cfg.RolesFor {
			ps = l.around(p, rate, reach, false)
		}
		if len(ps) == seats || waited > l.cfg.BotsAfter {
			return ps, l.split(ps, rate)
		}
	}
	return nil, nil
}

// around gathers up to a match's worth of people who can all play with each
// other, starting from one and taking those closest in rating first. With
// roles, there is room for two of each role only.
func (l *Lobby) around(first *player, rate, reach map[*player]float64, roles bool) []*player {
	near := slices.Clone(l.queue)
	far := func(p *player) float64 { return math.Abs(rate[p] - rate[first]) }
	slices.SortStableFunc(near, func(a, b *player) int {
		if d := far(a) - far(b); d != 0 {
			return int(math.Copysign(1, d))
		}
		return 0
	})
	ps := []*player{first}
	taken := map[string]int{l.role(first): 1}
	for _, p := range near {
		if len(ps) == 2*l.cfg.Set.Rules.TeamSize {
			break
		}
		if p == first || roles && taken[l.role(p)] == 2 {
			continue
		}
		if slices.ContainsFunc(ps, func(q *player) bool {
			return math.Abs(rate[p]-rate[q]) > min(reach[p], reach[q])
		}) {
			continue
		}
		ps = append(ps, p)
		taken[l.role(p)]++
	}
	return ps
}

// split makes the fairest two teams of some players: as many people on
// each, then the same roles, then the same rating.
func (l *Lobby) split(ps []*player, rate map[*player]float64) []int {
	size := l.cfg.Set.Rules.TeamSize
	best, at := math.Inf(1), 0
	for mask := range 1 << len(ps) { // a bit for each: whether they are on team 1
		ones := bits.OnesCount(uint(mask))
		if ones > size || len(ps)-ones > size {
			continue
		}
		roles, sum := map[string]int{}, [2]float64{}
		for i, p := range ps {
			t := mask >> i & 1
			roles[l.role(p)] += 1 - 2*t
			sum[t] += rate[p]
		}
		cost := 1e8 * math.Abs(float64(len(ps)-2*ones))
		for _, n := range roles {
			cost += 1e5 * math.Abs(float64(n))
		}
		if ones > 0 && ones < len(ps) {
			cost += math.Abs(sum[1]/float64(ones) - sum[0]/float64(len(ps)-ones))
		}
		if cost < best {
			best, at = cost, mask
		}
	}
	teams := make([]int, len(ps))
	for i := range ps {
		teams[i] = at >> i & 1
	}
	return teams
}
