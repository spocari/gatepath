package view

import (
	"math"
	"testing"

	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
)

func TestFlight(t *testing.T) {
	s := mapfile.Spring{At: mapfile.XY{13, 86}, To: mapfile.XY{20, 48}}
	a, b := s.At.Vec(), s.To.Vec()
	face := b.Sub(a).Angle()
	last := 0.0
	for i := range 11 {
		h, _, ok := flight(s, a.Lerp(b, float64(i)/10), face)
		if !ok || i > 0 && i <= 5 && h <= last || i > 5 && h >= last {
			t.Errorf("%d tenths of the way it is %g high after %g", i, h, last)
		}
		last = h
	}
	if last > 1e-9 {
		t.Errorf("it lands %g over the ground", last)
	}
	if h, _, _ := flight(s, a.Lerp(b, 0.5), face); h > flightTop+1e-9 {
		t.Errorf("%g high", h)
	}
	edge := a.Add(nav.Vec{X: 1})
	if _, _, ok := flight(s, edge.Lerp(b, 0.5), b.Sub(edge).Angle()); !ok {
		t.Error("not from the spring's edge")
	}
	if _, _, ok := flight(s, a.Lerp(b, 0.5), face+math.Pi/2); ok {
		t.Error("a dash across it is no flight")
	}
	if _, _, ok := flight(s, a.Lerp(b, 0.5).Add(nav.Vec{X: 3}), face); ok {
		t.Error("nor one beside it")
	}
}
