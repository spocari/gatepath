// Package nav holds the shape of a map: a grid of tiles with heights, who
// may step where, what can be seen from where, and path finding.
//
// The match server and the client both use it. The client predicts its own
// hero with the same Mover the server runs, so everything here must give the
// same answer on both sides.
package nav

import (
	"fmt"
	"math"
)

// Vec is a position or direction on the map, in tiles.
type Vec struct{ X, Y float64 }

func (a Vec) Add(b Vec) Vec             { return Vec{a.X + b.X, a.Y + b.Y} }
func (a Vec) Sub(b Vec) Vec             { return Vec{a.X - b.X, a.Y - b.Y} }
func (a Vec) Mul(k float64) Vec         { return Vec{a.X * k, a.Y * k} }
func (a Vec) Dot(b Vec) float64         { return a.X*b.X + a.Y*b.Y }
func (a Vec) Len() float64              { return math.Sqrt(a.X*a.X + a.Y*a.Y) }
func (a Vec) Dist(b Vec) float64        { return a.Sub(b).Len() }
func (a Vec) Angle() float64            { return math.Atan2(a.Y, a.X) }
func (a Vec) Lerp(b Vec, t float64) Vec { return Vec{a.X + (b.X-a.X)*t, a.Y + (b.Y-a.Y)*t} }

// Norm returns a at length one, or zero for a zero vector.
func (a Vec) Norm() Vec {
	l := a.Len()
	if l < 1e-9 {
		return Vec{}
	}
	return Vec{a.X / l, a.Y / l}
}

// Wall is the height of a tile nobody can enter or see past.
const Wall = 100

// StepUp is the most height a unit can walk up or down between two tiles.
// Full levels are 1 apart, so going up a level takes a ramp tile (x.5).
const StepUp = 0.5

// Grid is a map's tiles. Heights are in levels: 0, 1, 2..., ramps at .5.
type Grid struct {
	W, H   int
	Height []float64
	// Gate is, for each tile, the 1-based number of the gate standing on it,
	// or 0. Which gates are shut, and for whom, is in Gates.
	Gate  []uint8
	Gates []GateState
	// Shut keeps every gate that isn't open shut to its own team too, as
	// before a match begins.
	Shut bool
}

// GateState is one gate as path finding sees it.
type GateState struct {
	Team int  // the team that walks through it even while it is shut
	Open bool // open for everyone
}

// ParseTiles reads a map drawn as text, one string per row:
//
//	#        wall
//	0 1 2 3  floor at that level
//	a b c    ramp between 0 and 1, 1 and 2, 2 and 3
//	(space)  the same as #
func ParseTiles(rows []string) (*Grid, error) {
	if len(rows) == 0 {
		return nil, fmt.Errorf("map has no tiles")
	}
	g := &Grid{W: len(rows[0]), H: len(rows)}
	if g.W > 250 || g.H > 250 {
		return nil, fmt.Errorf("map is %dx%d tiles; the most is 250x250", g.W, g.H)
	}
	for y, r := range rows {
		if len(r) != g.W {
			return nil, fmt.Errorf("tile row %d is %d wide, not %d", y, len(r), g.W)
		}
		for x := range g.W {
			c := r[x]
			switch {
			case c == '#' || c == ' ':
				g.Height = append(g.Height, Wall)
			case c >= '0' && c <= '3':
				g.Height = append(g.Height, float64(c-'0'))
			case c >= 'a' && c <= 'c':
				g.Height = append(g.Height, float64(c-'a')+0.5)
			default:
				return nil, fmt.Errorf("tile row %d column %d: unknown tile %q", y, x, c)
			}
		}
	}
	g.Gate = make([]uint8, len(g.Height))
	return g, nil
}

// AddGate puts a shut gate of team over a rectangle of tiles and returns its
// index in Gates.
func (g *Grid) AddGate(team, x0, y0, x1, y1 int) int {
	g.Gates = append(g.Gates, GateState{Team: team})
	n := uint8(len(g.Gates))
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			if g.in(x, y) {
				g.Gate[y*g.W+x] = n
			}
		}
	}
	return int(n) - 1
}

func (g *Grid) in(x, y int) bool { return x >= 0 && y >= 0 && x < g.W && y < g.H }

// Outside reports whether p is beyond the map's edge.
func (g *Grid) Outside(p Vec) bool {
	return p.X < 0 || p.Y < 0 || p.X >= float64(g.W) || p.Y >= float64(g.H)
}

// HeightAt is the height of the tile (x, y); outside the map is wall.
func (g *Grid) HeightAt(x, y int) float64 {
	if !g.in(x, y) {
		return Wall
	}
	return g.Height[y*g.W+x]
}

// At is the height of the ground under p.
func (g *Grid) At(p Vec) float64 {
	return g.HeightAt(int(math.Floor(p.X)), int(math.Floor(p.Y)))
}

// Smooth is the height of the ground under p with ramps sloping, for
// drawing.
func (g *Grid) Smooth(p Vec) float64 {
	x, y := int(math.Floor(p.X)), int(math.Floor(p.Y))
	h := g.HeightAt(x, y)
	if h == Wall || h == math.Floor(h) {
		return h
	}
	// A ramp tile: slope towards whichever neighbours are half a level off.
	fx, fy := p.X-float64(x), p.Y-float64(y)
	slope := func(lo, hi, f float64) (float64, bool) {
		l, r := lo-h, hi-h
		ok := func(d float64) bool { return math.Abs(d) == 0.5 }
		if ok(l) && ok(r) && l != r {
			return l + (r-l)*f, true
		}
		return 0, false
	}
	if d, ok := slope(g.HeightAt(x-1, y), g.HeightAt(x+1, y), fx); ok {
		return h + d
	}
	if d, ok := slope(g.HeightAt(x, y-1), g.HeightAt(x, y+1), fy); ok {
		return h + d
	}
	return h
}

// open reports whether a unit of team may stand on the tile at all.
func (g *Grid) open(team, x, y int) bool {
	if !g.in(x, y) || g.Height[y*g.W+x] == Wall {
		return false
	}
	if n := g.Gate[y*g.W+x]; n != 0 {
		s := g.Gates[n-1]
		return s.Open || s.Team == team && !g.Shut
	}
	return true
}

// canStep reports whether a unit of team may walk from one tile to the next.
func (g *Grid) canStep(team, x0, y0, x1, y1 int) bool {
	return g.open(team, x1, y1) && math.Abs(g.HeightAt(x1, y1)-g.HeightAt(x0, y0)) <= StepUp
}

// Radius is how wide units are to the map: how close to a wall or cliff
// they can walk. It is the same for all, so one path fits everyone.
const Radius = 0.32

// corners are those of the square a unit takes up, a hair smaller so that one
// right at a tile's edge isn't on the next tile, whichever side that is on.
var corners = [4]Vec{{-Radius + hair, -Radius + hair}, {Radius - hair, -Radius + hair}, {-Radius + hair, Radius - hair}, {Radius - hair, Radius - hair}}

const hair = 1e-6

// Fits reports whether a unit of team can stand at p: the ground under all of
// it is open and nowhere steps by more than StepUp. As a unit is wider than
// one step of its walk, that also keeps it from walking over an edge.
func (g *Grid) Fits(team int, p Vec) bool {
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, c := range corners {
		x, y := int(math.Floor(p.X+c.X)), int(math.Floor(p.Y+c.Y))
		if !g.open(team, x, y) {
			return false
		}
		h := g.HeightAt(x, y)
		lo, hi = min(lo, h), max(hi, h)
	}
	return hi-lo <= StepUp
}

// Clear reports whether nothing but the height of the ground keeps a unit of
// team from being at p: something carried through the air can pass there.
func (g *Grid) Clear(team int, p Vec) bool {
	for _, c := range corners {
		if !g.open(team, int(math.Floor(p.X+c.X)), int(math.Floor(p.Y+c.Y))) {
			return false
		}
	}
	return true
}

// Bounce is the direction something going from a by d takes on after the wall
// it ran into.
func (g *Grid) Bounce(a, d Vec) Vec {
	x := g.At(Vec{a.X + d.X, a.Y}) == Wall
	y := g.At(Vec{a.X, a.Y + d.Y}) == Wall
	if x || !y { // both ways, for a corner met head on
		d.X = -d.X
	}
	if y || !x {
		d.Y = -d.Y
	}
	return d
}

// Slide moves a unit of team from p by d, sliding along what is in the way,
// and returns where it ends up.
func (g *Grid) Slide(team int, p, d Vec) Vec {
	const max = 0.2 // so a fast unit can't jump a corner
	n := int(math.Ceil(d.Len() / max))
	if n == 0 {
		return p
	}
	d = d.Mul(1 / float64(n))
	for range n {
		switch q := p.Add(d); {
		case g.Fits(team, q):
			p = q
		case g.Fits(team, Vec{q.X, p.Y}):
			p.X = q.X
		case g.Fits(team, Vec{p.X, q.Y}):
			p.Y = q.Y
		default:
			return p
		}
	}
	return p
}

// Walkable reports whether a unit of team can walk the straight line a to b.
func (g *Grid) Walkable(team int, a, b Vec) bool {
	n := int(math.Ceil(b.Sub(a).Len() / 0.2))
	for i := 1; i <= n; i++ {
		if !g.Fits(team, a.Lerp(b, float64(i)/float64(n))) {
			return false
		}
	}
	return true
}

// Nearest returns the closest place to p where a unit of team can stand, by
// looking outwards in rings. Of places equally near, team 0 gets the lowest on
// the map and team 1 the highest: that is each its own side of a gate's tower,
// and the same turned half around.
func (g *Grid) Nearest(team int, p Vec) Vec {
	p.X = min(max(p.X, Radius), float64(g.W)-Radius)
	p.Y = min(max(p.Y, Radius), float64(g.H)-Radius)
	if g.Fits(team, p) {
		return p
	}
	cx, cy := int(math.Floor(p.X)), int(math.Floor(p.Y))
	side := 2*team - 1
	if side < 0 { // a place on a line between tiles belongs to the one this side of it
		cx, cy = int(math.Ceil(p.X))-1, int(math.Ceil(p.Y))-1
	}
	for r := 0; r < max(g.W, g.H); r++ {
		best, bd := Vec{}, math.Inf(1)
		for dy := -r; dy <= r; dy++ {
			for dx := -r; dx <= r; dx++ {
				if max(abs(dx), abs(dy)) != r {
					continue
				}
				x, y := cx+dx*side, cy+dy*side
				q := Vec{float64(x) + 0.5, float64(y) + 0.5}
				if d := q.Dist(p); d < bd && g.Fits(team, q) {
					best, bd = q, d
				}
			}
		}
		if bd < math.Inf(1) {
			return best
		}
	}
	return p
}

func abs(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// SeeUp is how far above its own ground a unit sees: less than a level, so
// what stands on high ground is hidden from below, and high ground looks
// down on everything.
const SeeUp = 0.6

// Sees reports whether an eye at a sees the ground at b. Walls and ground
// higher than the eye are in the way. Distance is the caller's business.
//
// What goes right along the edge between tiles sees if one of them lets it.
// Were the edge to belong to one side, a team would see more than the other:
// towers and the corners of paths are in the middle of tiles, so edges are met
// often.
func (g *Grid) Sees(a, b Vec) bool {
	eye := g.low(a) + SeeUp
	n := int(math.Ceil(b.Sub(a).Len() / 0.45))
	for i := 1; i <= n; i++ {
		if g.low(a.Lerp(b, float64(i)/float64(n))) > eye {
			return false
		}
	}
	return true
}

// low is the height of the lowest tile that p is on or at the edge of.
func (g *Grid) low(p Vec) float64 {
	x0, x1 := int(math.Floor(p.X-hair)), int(math.Floor(p.X+hair))
	y0, y1 := int(math.Floor(p.Y-hair)), int(math.Floor(p.Y+hair))
	h := g.HeightAt(x0, y0)
	if x1 != x0 {
		h = min(h, g.HeightAt(x1, y0))
	}
	if y1 != y0 {
		h = min(h, g.HeightAt(x0, y1))
		if x1 != x0 {
			h = min(h, g.HeightAt(x1, y1))
		}
	}
	return h
}
