package view

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/spocari/ui"

	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/maps"
)

// The maps there are, small pictures of them, and the points on them.

func loadMaps() (out []*mapfile.Map, err error) {
	for _, id := range mapfile.List(maps.FS) {
		m, _, err := mapfile.Load(maps.FS, id)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// mapOf finds a map by id, or nil: it may be one the server has and the
// client doesn't know.
func (a *App) mapOf(id string) *mapfile.Map {
	if i := slices.IndexFunc(a.maps, func(m *mapfile.Map) bool { return m.ID == id }); i >= 0 {
		return a.maps[i]
	}
	return nil
}

// mapName is a map's name, or that any will do.
func (a *App) mapName(id string) string {
	if m := a.mapOf(id); m != nil {
		return m.Name
	}
	if id != "" {
		return id
	}
	return "Any map"
}

// nextMap goes round the maps, and any of them.
func (a *App) nextMap(id string) string {
	i := slices.IndexFunc(a.maps, func(m *mapfile.Map) bool { return m.ID == id }) + 1
	if i == len(a.maps) {
		return ""
	}
	return a.maps[i].ID
}

// chartCol is what a tile looks like on a small map.
func chartCol(h float64, road bool) color.RGBA {
	switch {
	case h == nav.Wall:
		return color.RGBA{26, 28, 34, 255}
	case road:
		return shade(color.RGBA{110, 98, 76, 255}, 1+0.15*h)
	case h != math.Floor(h): // a ramp
		return shade(color.RGBA{92, 88, 66, 255}, 1+0.2*h)
	}
	return shade(color.RGBA{58, 76, 52, 255}, 1+0.34*h)
}

// drawMap draws a small picture of a map with its middle at x, y, or a die
// for any.
func (a *App) drawMap(dst *ebiten.Image, id string, x, y float64, high int) {
	m := a.mapOf(id)
	if m == nil {
		zoom := 1.0
		if high > 34 {
			zoom = 2
		}
		name := "dice"
		if id != "" {
			name = "map"
		}
		a.icons.draw(dst, name, x, y, zoom, look{})
		return
	}
	img := a.icons.made["map "+id]
	if img == nil {
		g, err := m.Grid()
		if err != nil {
			return
		}
		t := terrain{g: g}
		t.roads(laneVecs(m))
		img = ebiten.NewImage(g.W, g.H)
		pix := make([]byte, 0, g.W*g.H*4)
		for i, h := range g.Height {
			c := chartCol(h, t.path[i])
			if m.Night {
				c = dark(c)
			}
			c = shade(c, 1.9)
			pix = append(pix, c.R, c.G, c.B, 255)
		}
		img.WritePixels(pix)
		a.icons.made["map "+id] = img
	}
	b := img.Bounds()
	k := float64(high) / float64(max(b.Dy(), b.Dx()))
	op := ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	op.GeoM.Scale(k, k)
	op.GeoM.Translate(math.Round(x-float64(b.Dx())*k/2), math.Round(y-float64(b.Dy())*k/2))
	dst.DrawImage(img, &op)
}

func laneVecs(m *mapfile.Map) (lanes [][]nav.Vec) {
	for _, l := range m.Lanes {
		var ps []nav.Vec
		for _, p := range l.Path {
			ps = append(ps, p.Vec())
		}
		lanes = append(lanes, ps)
	}
	return lanes
}

// Points: a stone in a ring in the colours of whoever holds it, and a row of
// them under the clock.

func (m *matchScene) sideCol(team uint8) color.RGBA {
	switch {
	case team == proto.NoTeam:
		return color.RGBA{214, 208, 190, 255}
	case int(team) == m.c.Team:
		return usCol
	}
	return themCol
}

// point is how a point stands now.
func (m *matchScene) point(i int) proto.Point {
	if l := m.c.Last(); l != nil && i < len(l.Points) {
		return l.Points[i]
	}
	return proto.Point{Team: proto.NoTeam, By: proto.NoTeam, Opens: uint16(m.c.Welcome.Map.Points[i].From)}
}

func (m *matchScene) drawPointsFlat(dst *ebiten.Image) {
	for i, p := range m.c.Welcome.Map.Points {
		s := m.point(i)
		at, col := p.At.Vec(), m.sideCol(s.Team)
		if !m.opened(i) { // nothing to be had there now
			m.cam.circle(dst, ring, at, p.Radius, fade(col, 0.3))
			continue
		}
		m.cam.circle(dst, disc, at, p.Radius, fade(col, 0.14))
		m.cam.circle(dst, ring, at, p.Radius, fade(col, 0.85))
		if s.By != proto.NoTeam && s.Share > 0 { // filling up
			by := m.sideCol(s.By)
			m.cam.circle(dst, disc, at, p.Radius*s.Share, fade(by, 0.4))
			m.cam.circle(dst, ring, at, p.Radius*s.Share, fade(by, 0.9))
		}
	}
}

// opened reports whether a point can be taken now.
func (m *matchScene) opened(i int) bool { return m.c.Scores.Time >= float64(m.point(i).Opens) }

// countdown is what a point has people wait for, if it has a time of its
// own: its opening, or the end of the taking. No signs for nothing.
func (m *matchScene) countdown(i int) []sign {
	p, s := &m.c.Welcome.Map.Points[i], m.point(i)
	switch left := float64(s.Opens) - m.c.Scores.Time; {
	case left > 0:
		n := int(math.Ceil(left))
		return []sign{{icon: "clock"}, {text: fmt.Sprintf("%d:%02d", n/60, n%60)}}
	case p.Take > 0 && s.By != proto.NoTeam && s.Share > 0:
		col := m.sideCol(s.By)
		return []sign{{icon: "hourglass"}, {text: fmt.Sprint(int(math.Ceil(p.Take * (1 - s.Share)))), col: &col}}
	}
	return nil
}

// drawCountdowns puts them over the stones.
func (m *matchScene) drawCountdowns(dst *ebiten.Image) {
	for i := range m.c.Welcome.Map.Points {
		at := m.c.Welcome.Map.Points[i].At.Vec()
		if ss := m.countdown(i); ss != nil && at.Dist(m.c.MeDrawn()) < 14 {
			x, y := m.cam.screen(at, 2.3)
			m.a.icons.signs(dst, ss, x, y, 1, 0)
		}
	}
}

func (m *matchScene) stoneModel(i int) string {
	switch s := m.point(i); {
	case s.Team == proto.NoTeam:
		return "stone"
	case int(s.Team) == m.c.Team:
		return "stone_us"
	}
	return "stone_them"
}

// pointOrder lists the points as the player sees the map, from the top down.
func (m *matchScene) pointOrder() []int {
	ps := m.c.Welcome.Map.Points
	out := make([]int, len(ps))
	for i := range out {
		out[i] = i
	}
	slices.SortStableFunc(out, func(a, b int) int {
		p, q := m.cam.turn(ps[a].At.Vec()), m.cam.turn(ps[b].At.Vec())
		return int(math.Round(p.Y-q.Y)*100 + math.Round(p.X-q.X))
	})
	return out
}

// newPoints puts the row under the clock.
func (h *hud) newPoints() {
	e := h.doc.ByID("points")
	ps := h.m.c.Welcome.Map.Points
	show(e, false)
	if len(ps) == 0 {
		return
	}
	showFlex(e, true)
	wide := 0
	for _, i := range h.m.pointOrder() {
		x := ui.New("div", "point")
		x.Attrs = map[string]string{"data-hint": ps[i].Name + ": " + ps[i].Text}
		each := 26
		if max(ps[i].From, ps[i].Take, ps[i].Again) > 0 { // room for its countdown
			each = 84
		}
		x.SetStyle("width", px(each))
		wide += each
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			s := h.m.point(i)
			col := h.m.sideCol(s.Team)
			if s.By != proto.NoTeam && h.m.ticks/8%2 == 0 { // somebody is at it
				col = h.m.sideCol(s.By)
			}
			ss := append([]sign{{icon: "stone", col: &col}}, h.m.countdown(i)...)
			h.m.a.icons.signs(dst, ss, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
		}
		e.Append(x)
	}
	e.SetStyle("width", px(wide))
}

// tookPoint tells of a point that changed hands.
func (m *matchScene) tookPoint(e *proto.Event) {
	team := uint8(proto.NoTeam)
	if e.Value >= 0 {
		team = uint8(e.Value)
	}
	col := m.sideCol(team)
	m.fx.ring(e.Pos, 3, col, 0.9, true)
	m.fx.burst(e.Pos, 20, 3, col)
	if e.Value < 0 {
		return
	}
	m.news(sign{icon: "stone", col: &col}, sign{text: fmt.Sprint(m.held(team)), col: &col})
	switch {
	case int(team) == m.c.Team:
		m.a.snd.play("quest", 0.7)
	default:
		m.a.snd.play("gate", 0.7)
	}
}

// held is how many points a team has.
func (m *matchScene) held(team uint8) (n int) {
	if l := m.c.Last(); l != nil {
		for _, p := range l.Points {
			if p.Team == team {
				n++
			}
		}
	}
	return n
}
