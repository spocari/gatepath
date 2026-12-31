package view

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// Springs throw heroes of their team over the map.

// drawSpringsFlat draws where to stand.
func (m *matchScene) drawSpringsFlat(dst *ebiten.Image) {
	r := m.c.Set.Rules.Springs.Radius
	for _, s := range m.c.Welcome.Map.Springs {
		col := m.sideCol(uint8(s.Team))
		m.cam.circle(dst, disc, s.At.Vec(), r, fade(col, 0.14))
		m.cam.circle(dst, ring, s.At.Vec(), r, fade(col, 0.8))
	}
}

// drawSpring draws one, with where it leads over the player's own.
func (m *matchScene) drawSpring(dst *ebiten.Image, s mapfile.Spring, x, y float64) {
	name := "spring_them"
	if s.Team == m.c.Team {
		name = "spring_us"
	}
	to := s.To.Vec().Sub(s.At.Vec())
	m.a.models.work(dst, name, x, y, m.cam.angle(to.Angle()), 0.9, m.cam.tile)
	if s.Team != m.c.Team || m.c.MeDrawn().Dist(s.At.Vec()) < m.c.Set.Rules.Springs.Radius {
		return
	}
	ss := []sign{{icon: "spring"}}
	for i, p := range m.c.Welcome.Map.Points {
		if p.At.Vec().Dist(s.To.Vec()) <= p.Radius {
			ss = append(ss, sign{icon: m.pointLook(i)})
		}
	}
	m.a.icons.signs(dst, ss, x, y-m.cam.tile*1.5-3*math.Sin(float64(m.ticks)/11), 1, 0)
}

// flightTop is how high somebody thrown gets at most, in tiles, so as to stay
// on the screen; plateUp is how high the plate of a spring is.
const flightTop, plateUp = 4.5, 0.55

// flight is how high over the ground a spring has thrown somebody at p who
// faces a way, in tiles, and how much of the flight is done. It goes by the
// place alone, so that it is right wherever a replay is taken up.
func flight(s mapfile.Spring, p nav.Vec, face float64) (up, done float64, ok bool) {
	a, b := s.At.Vec(), s.To.Vec()
	d := b.Sub(a)
	t := p.Sub(a).Dot(d) / d.Dot(d)
	// Whoever stood at the spring's edge starts from there.
	if t < 0 || t > 1 || a.Lerp(b, t).Dist(p) > 1.2*(1-t)+0.2 || math.Cos(face-d.Angle()) < 0.98 {
		return 0, 0, false
	}
	return min(flightTop, d.Len()*0.18) * 4 * t * (1 - t), t, true
}

// aloft is how high a unit is drawn over the ground under it, for having been
// thrown by a spring or standing on one.
func (m *matchScene) aloft(u *proto.Unit) float64 {
	for _, s := range m.c.Welcome.Map.Springs {
		if u.Bits&proto.BitDash == 0 {
			if !sim.Kind(u.Kind).Structure() && u.Pos.Dist(s.At.Vec()) < 0.6 {
				return plateUp
			}
			continue
		}
		if s.Team != int(u.Team) {
			continue
		}
		if h, t, ok := flight(s, u.Pos, u.Face); ok {
			// Not up and down with every wall it goes over.
			from, to := up(m.level(s.At.Vec())), up(m.level(s.To.Vec()))
			return max(0, h+from+(to-from)*t-up(m.level(u.Pos)))
		}
	}
	return 0
}

// sprung tells of somebody thrown, or come down again.
func (m *matchScene) sprung(e *proto.Event) {
	m.fx.ring(e.Pos, 1.6, goldCol, 0.4, true)
	m.fx.burst(e.Pos, 18, 4, goldCol)
	if e.Arg == 1 {
		m.a.snd.play("blast", 0.5*m.loud(e.Pos))
		return
	}
	if e.Unit == m.me() {
		m.order = nav.Order{} // not back to the spring
	}
	m.a.snd.play("dash", m.loud(e.Pos))
}
