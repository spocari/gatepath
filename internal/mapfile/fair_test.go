package mapfile_test

import (
	"math/rand/v2"
	"testing"

	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/maps"
)

// Team 1 finds the way team 0 would, turned half around: neither side of
// the map walks better than the other.
func TestBothTeamsWalkAlike(t *testing.T) {
	for _, id := range mapfile.List(maps.FS) {
		t.Run(id, func(t *testing.T) { walkAlike(t, id) })
	}
}

func walkAlike(t *testing.T, id string) {
	m, _, err := mapfile.Load(maps.FS, id)
	if err != nil {
		t.Fatal(err)
	}
	g, err := m.Grid()
	if err != nil {
		t.Fatal(err)
	}
	turn := func(v nav.Vec) nav.Vec { return nav.Vec{X: float64(g.W) - v.X, Y: float64(g.H) - v.Y} }
	r := rand.New(rand.NewPCG(1, 2))
	spot := func() nav.Vec {
		return g.Nearest(0, nav.Vec{X: r.Float64() * float64(g.W), Y: r.Float64() * float64(g.H)})
	}
	// Whatever they go for, they come to it from the same side.
	goals := []nav.Vec{m.Core.Vec(), m.Core1.Vec()}
	for _, gp := range m.Gatepaths {
		for _, x := range gp.Towers {
			goals = append(goals, x.Vec())
		}
	}
	for _, x := range goals {
		if p, q := g.Nearest(0, x), g.Nearest(1, turn(x)); turn(q).Dist(p) > 1e-6 {
			t.Errorf("nearest to %v: %v and %v", x, p, turn(q))
		}
	}
	for range 1500 {
		a, b := spot(), spot()
		if a.X == float64(int(a.X))+0.5 || b.X == float64(int(b.X))+0.5 {
			continue // moved to a tile's middle, where the nearest isn't settled
		}
		p, q := g.Path(0, a, b), g.Path(1, turn(a), turn(b))
		if len(p) != len(q) {
			t.Fatalf("%v to %v: %d corners and %d", a, b, len(p), len(q))
		}
		for i := range p {
			if turn(q[i]).Dist(p[i]) > 1e-6 {
				t.Fatalf("%v to %v: corner %d at %v and %v", a, b, i, p[i], turn(q[i]))
			}
		}
	}
}

// Both teams see and move alike, also from the middle of tiles and along
// their edges, where a rounding that leans one way would tell.
func TestBothTeamsSeeAlike(t *testing.T) {
	for _, id := range mapfile.List(maps.FS) {
		m, _, err := mapfile.Load(maps.FS, id)
		if err != nil {
			t.Fatal(err)
		}
		g, err := m.Grid()
		if err != nil {
			t.Fatal(err)
		}
		turn := func(v nav.Vec) nav.Vec { return nav.Vec{X: float64(g.W) - v.X, Y: float64(g.H) - v.Y} }
		r := rand.New(rand.NewPCG(1, 2))
		for _, part := range []float64{1, 2, 10, 1000} {
			spot := func(n int) float64 { return float64(r.IntN(n*int(part))) / part }
			for range 60000 {
				a, b := nav.Vec{X: spot(g.W), Y: spot(g.H)}, nav.Vec{X: spot(g.W), Y: spot(g.H)}
				if a.Dist(b) > 10 {
					continue
				}
				if x, y := g.Sees(a, b), g.Sees(turn(a), turn(b)); x != y {
					t.Fatalf("%s: from %v to %v team 0 sees %v, turned around %v", id, a, b, x, y)
				}
				if x, y := g.Fits(0, a), g.Fits(1, turn(a)); x != y {
					t.Fatalf("%s: at %v team 0 fits %v, turned around %v", id, a, x, y)
				}
				if !g.Fits(0, a) {
					continue
				}
				d := b.Sub(a).Norm().Mul(0.3)
				if p, q := g.Slide(0, a, d), turn(g.Slide(1, turn(a), d.Mul(-1))); p.Dist(q) > 1e-3 {
					t.Fatalf("%s: from %v by %v to %v, turned around to %v", id, a, d, p, q)
				}
			}
		}
	}
}
