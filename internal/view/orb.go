package view

import (
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// Healing orbs: green, in a ring of the colour of the side that may take them.
// The ring closes until that changes.

func (m *matchScene) orbs() []proto.Orb {
	if l := m.c.Last(); l != nil {
		return l.Orbs
	}
	return nil
}

func (m *matchScene) drawOrbsFlat(dst *ebiten.Image) {
	const r = 0.4 // smaller than its touch reaches, so as not to be in the way
	for _, o := range m.orbs() {
		col := m.sideCol(o.Team)
		m.cam.light(dst, o.Pos, 0.9, fade(healCol, 0.5))
		m.cam.circle(dst, disc, o.Pos, r, fade(col, 0.2))
		m.cam.circle(dst, ring, o.Pos, r, fade(col, 0.45))
		m.cam.circle(dst, ring, o.Pos, r*o.Left, fade(col, 1))
	}
}

func (m *matchScene) drawOrb(dst *ebiten.Image, i int, o proto.Orb, x, y float64) {
	l := look{}
	if o.Team != proto.NoTeam && int(o.Team) != m.c.Team {
		l.faint = 0.45 // not to be had yet
	} else if o.Team == proto.NoTeam && o.Left < 0.3 && m.ticks/8%2 == 0 {
		l.faint = 0.5 // about to go
	}
	zoom := max(1, math.Round(m.cam.tile/40)) / 2 // the icon's dots are two pixels wide: halves keep them whole
	m.a.icons.draw(dst, "orb", x, y-m.cam.tile*0.25-2*math.Sin(float64(m.ticks)/9+float64(i)), zoom, l)
}

// drawTending lets a spark of green rise now and then from those a priest is
// healing.
func (m *matchScene) drawTending(p *proto.Unit) {
	if (m.ticks+int(p.ID)*7)%40 != 0 {
		return
	}
	r := m.c.Set.Units[p.Type].Range
	for i := range m.units {
		u := &m.units[i]
		if u.ID != p.ID && u.Team == p.Team && (u.Kind == uint8(sim.Creep) || u.Kind == uint8(sim.Turret)) && u.HP < u.Max && u.Pos.Dist(p.Pos) <= r+m.c.Size(u) {
			m.fx.burst(u.Pos.Add(nav.Vec{Y: 0.1}), 1, 0.3, healCol)
		}
	}
}
