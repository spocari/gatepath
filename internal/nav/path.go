package nav

import (
	"container/heap"
	"math"
)

type node struct {
	i   int32
	f   float32
	tie int32 // settles ties the same way everywhere
}

type queue []node

func (q queue) Len() int { return len(q) }
func (q queue) Less(a, b int) bool {
	if q[a].f != q[b].f {
		return q[a].f < q[b].f
	}
	return q[a].tie < q[b].tie
}
func (q queue) Swap(a, b int) { q[a], q[b] = q[b], q[a] }
func (q *queue) Push(x any)   { *q = append(*q, x.(node)) }
func (q *queue) Pop() any {
	o := *q
	n := o[len(o)-1]
	*q = o[:len(o)-1]
	return n
}

// Path finds a way for a unit of team from a to b, as the corners to walk
// through, ending at b or at the closest place to b it can reach.
//
// Of ways equally long, team 1 takes the one that is team 0's turned half
// around, as the map is. Were both to lean the same way, one team would keep
// to the better side of it: bots at the bottom used to win 58% of matches.
func (g *Grid) Path(team int, a, b Vec) []Vec {
	b = g.Nearest(team, b)
	if g.Walkable(team, a, b) {
		return []Vec{b}
	}
	start := int32(int(math.Floor(a.Y))*g.W + int(math.Floor(a.X)))
	goal := int32(int(math.Floor(b.Y))*g.W + int(math.Floor(b.X)))
	gx, gy := int(goal)%g.W, int(goal)/g.W
	est := func(i int32) float32 {
		dx, dy := math.Abs(float64(int(i)%g.W-gx)), math.Abs(float64(int(i)/g.W-gy))
		return float32(max(dx, dy) + 0.4142*min(dx, dy))
	}
	cost := make([]float32, len(g.Height))
	from := make([]int32, len(g.Height))
	for i := range cost {
		cost[i] = math.MaxFloat32
		from[i] = -1
	}
	cost[start] = 0
	turn := 1 - 2*team // 1 or -1
	q := queue{{start, est(start), start}}
	best, bestEst := start, est(start)
	done := make([]bool, len(g.Height))
	for len(q) > 0 {
		n := heap.Pop(&q).(node)
		if done[n.i] {
			continue
		}
		done[n.i] = true
		if e := est(n.i); e < bestEst {
			best, bestEst = n.i, e
		}
		if n.i == goal {
			best = goal
			break
		}
		x, y := int(n.i)%g.W, int(n.i)/g.W
		for y1 := -1; y1 <= 1; y1++ {
			for x1 := -1; x1 <= 1; x1++ {
				dx, dy := x1*turn, y1*turn
				if dx == 0 && dy == 0 || !g.in(x+dx, y+dy) {
					continue
				}
				j := int32((y+dy)*g.W + x + dx)
				if done[j] || !g.canStep(team, x, y, x+dx, y+dy) {
					continue
				}
				step := float32(1)
				if dx != 0 && dy != 0 {
					// No cutting corners.
					if !g.canStep(team, x, y, x+dx, y) || !g.canStep(team, x, y, x, y+dy) ||
						!g.canStep(team, x+dx, y, x+dx, y+dy) || !g.canStep(team, x, y+dy, x+dx, y+dy) {
						continue
					}
					step = 1.4142
				}
				if c := cost[n.i] + step; c < cost[j] {
					cost[j], from[j] = c, n.i
					heap.Push(&q, node{j, c + est(j), j * int32(turn)})
				}
			}
		}
	}
	centre := func(i int32) Vec { return Vec{float64(int(i)%g.W) + 0.5, float64(int(i)/g.W) + 0.5} }
	var tiles []Vec
	for i := best; i != start && i >= 0; i = from[i] {
		tiles = append(tiles, centre(i))
	}
	for i, j := 0, len(tiles)-1; i < j; i, j = i+1, j-1 {
		tiles[i], tiles[j] = tiles[j], tiles[i]
	}
	if best == goal {
		if len(tiles) > 0 {
			tiles[len(tiles)-1] = b
		} else {
			tiles = []Vec{b}
		}
	}
	// Pull the string tight: skip every corner that can be walked past.
	var out []Vec
	at := a
	for i := 0; i < len(tiles); {
		j := i
		for k := min(len(tiles)-1, i+24); k > i; k-- {
			if g.Walkable(team, at, tiles[k]) {
				j = k
				break
			}
		}
		at = tiles[j]
		out = append(out, at)
		i = j + 1
	}
	return out
}

// Mover walks one unit about. Its fields are the whole of a hero's movement
// that the client predicts.
type Mover struct {
	Pos  Vec
	Goal Vec   // where path leads
	path []Vec // corners left to walk
	has  bool
	gate uint64
}

// gateBits changes when any gate opens or shuts, which makes paths stale.
func (g *Grid) gateBits() uint64 {
	var b uint64
	if g.Shut {
		b = 1 << 32
	}
	for i, s := range g.Gates {
		if s.Open {
			b |= 1 << (i % 32)
		}
	}
	return b
}

// To walks towards goal by dist, finding a new path when the goal has moved
// more than slack, and reports whether it has arrived.
func (m *Mover) To(g *Grid, team int, goal Vec, dist, slack float64) bool {
	bits := g.gateBits()
	if !m.has || m.gate != bits || m.Goal.Dist(goal) > slack {
		m.path = g.Path(team, m.Pos, goal)
		m.Goal, m.has, m.gate = goal, true, bits
	}
	for dist > 1e-9 && len(m.path) > 0 {
		d := m.path[0].Sub(m.Pos)
		l := d.Len()
		if l <= dist {
			m.Pos = m.path[0]
			m.path = m.path[1:]
			dist -= l
			continue
		}
		next := g.Slide(team, m.Pos, d.Mul(dist/l))
		if next.Dist(m.Pos) < dist*0.1 { // pushed off the path: look again next time
			m.has = false
		}
		m.Pos = next
		break
	}
	return m.has && len(m.path) == 0
}

// Dir walks in a direction by dist, sliding along walls.
func (m *Mover) Dir(g *Grid, team int, d Vec, dist float64) {
	m.Clear()
	m.Pos = g.Slide(team, m.Pos, d.Norm().Mul(dist))
}

// Clear forgets the path, for a unit that stopped or was moved.
func (m *Mover) Clear() { m.path, m.has = nil, false }

// Place puts the unit at p.
func (m *Mover) Place(p Vec) { m.Clear(); m.Pos = p }

// Heading is where the unit is walking to next, for facing.
func (m *Mover) Heading() (Vec, bool) {
	if len(m.path) == 0 {
		return Vec{}, false
	}
	return m.path[0].Sub(m.Pos), true
}
