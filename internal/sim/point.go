package sim

import "gatepath/internal/mapfile"

// Point is a place a team takes by standing on it. What holding one is good
// for is up to the map's script.
type Point struct {
	mapfile.Point
	Pos   Vec
	Team  int     // whose it is, -1 nobody's
	By    int     // who is taking it, -1 nobody
	Share float64 // how much of the taking is done, 0 to 1
	Opens float64 // the time in the match it can be taken from
}

// Open reports whether the point can be taken now.
func (w *World) Open(p *Point) bool { return w.Time >= p.Opens }

// stepPoints counts who stands where. A team alone on a point that isn't its
// own takes it, faster with more heroes. With both there nothing moves, and
// once left a taking fades. Someone hiding doesn't count. One with a time of
// its own takes that long for however many.
func (w *World) stepPoints() {
	r := &w.Data.Rules.Points
	for i := range w.Points {
		p := &w.Points[i]
		if !w.Open(p) {
			continue
		}
		if p.Again > 0 && p.Team >= 0 { // to be had again
			w.setPoint(i, -1, 0)
		}
		var on [2]int
		var by [2]uint16
		for _, u := range w.Heroes {
			if u.Alive && !u.Hidden() && u.Pos().Dist(p.Pos) <= p.Radius {
				on[u.Team]++
				by[u.Team] = u.ID
			}
		}
		if on[0] > 0 && on[1] > 0 {
			continue
		}
		t := 0
		if on[1] > 0 {
			t = 1
		}
		if on[t] == 0 || t == p.Team || p.By == 1-t {
			if p.Share = max(0, p.Share-w.Dt/r.Fade); p.Share == 0 {
				p.By = -1
			}
			continue
		}
		p.By = t
		step := w.Dt / r.Take * (1 + r.More*float64(on[t]-1))
		if p.Take > 0 {
			step = w.Dt / p.Take
		}
		if p.Share += step; p.Share >= 1-1e-9 {
			w.setPoint(i, t, by[t])
		}
	}
}

// SetPoint gives a point to a team, or with -1 to nobody.
func (w *World) SetPoint(i, team int) {
	if i >= 0 && i < len(w.Points) && team >= -1 && team <= 1 {
		w.setPoint(i, team, 0)
	}
}

func (w *World) setPoint(i, team int, by uint16) {
	p := &w.Points[i]
	was := p.Team
	p.Team, p.By, p.Share = team, -1, 0
	if p.Again > 0 && team >= 0 {
		p.Opens = w.Time + p.Again
	} else {
		p.Opens = min(p.Opens, max(p.From, w.Time))
	}
	if was != team {
		w.emit(Event{Kind: EvPoint, Unit: by, Arg: uint8(i), Value: float64(team), Pos: p.Pos})
	}
}
