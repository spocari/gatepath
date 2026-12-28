package nav

import "testing"

func grid(t *testing.T, rows ...string) *Grid {
	t.Helper()
	g, err := ParseTiles(rows)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

var ridge = []string{
	"############",
	"#0000000000#",
	"#0001111000#",
	"#000111a000#",
	"#0001111000#",
	"#0000000000#",
	"############",
}

func walk(g *Grid, m *Mover, team int, goal Vec) int {
	for i := range 1000 {
		if m.To(g, team, goal, 0.15, 0.1) {
			return i
		}
	}
	return -1
}

func TestCliffNeedsRamp(t *testing.T) {
	g := grid(t, ridge...)
	low, high := Vec{2.5, 3.5}, Vec{5.5, 3.5}
	if g.Walkable(0, low, high) {
		t.Fatal("walked straight up a cliff")
	}
	m := Mover{Pos: low}
	if walk(g, &m, 0, high) < 0 {
		t.Fatalf("no way up: stuck at %v", m.Pos)
	}
	if m.Pos.Dist(high) > 0.01 {
		t.Fatalf("ended at %v", m.Pos)
	}
}

func TestSightGoesDownNotUp(t *testing.T) {
	g := grid(t, ridge...)
	low, high := Vec{2.5, 3.5}, Vec{4.5, 3.5}
	if g.Sees(low, high) {
		t.Error("low ground sees high ground")
	}
	if !g.Sees(high, low) {
		t.Error("high ground does not see low ground")
	}
	if g.Sees(low, Vec{9.5, 3.5}) {
		t.Error("sees through the ridge")
	}
}

func TestGateStopsOnlyEnemies(t *testing.T) {
	g := grid(t,
		"#######",
		"#00000#",
		"#00000#",
		"###0###",
		"#00000#",
		"#######")
	i := g.AddGate(0, 3, 3, 3, 3)
	a, b := Vec{3.5, 1.5}, Vec{3.5, 4.5}
	own := Mover{Pos: a}
	if walk(g, &own, 0, b) < 0 || own.Pos != b {
		t.Errorf("own team stopped at %v", own.Pos)
	}
	foe := Mover{Pos: a}
	walk(g, &foe, 1, b)
	if foe.Pos.Y > 3 {
		t.Errorf("enemy passed the shut gate: %v", foe.Pos)
	}
	g.Gates[i].Open = true
	if walk(g, &foe, 1, b) < 0 || foe.Pos != b {
		t.Errorf("enemy stopped at the open gate: %v", foe.Pos)
	}
}

func TestSlideStaysOut(t *testing.T) {
	g := grid(t, ridge...)
	p := Vec{2.5, 3.5}
	for range 200 {
		p = g.Slide(0, p, Vec{0.5, 0.1})
		if !g.Fits(0, p) {
			t.Fatalf("slid into something at %v", p)
		}
	}
}
