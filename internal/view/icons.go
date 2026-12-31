package view

import (
	_ "embed"
	"fmt"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
)

//go:embed icons.txt
var iconText string

// icons are the pictures that stand where words would. They are drawn in
// icons.txt. An ability or hero has the one named after its id.
type icons struct {
	src  map[string]*glyph
	made map[string]*ebiten.Image // by name and colour
}

type glyph struct {
	size int
	rows []string
	col  color.RGBA
}

func loadIcons() (*icons, error) {
	ic := &icons{src: map[string]*glyph{}, made: map[string]*ebiten.Image{}}
	var g *glyph
	name := ""
	for n, l := range strings.Split(iconText, "\n") {
		l = strings.TrimRight(l, "\r")
		if f := strings.Fields(l); len(f) == 3 && f[0] == "icon" {
			c, err := strconv.ParseUint(f[2], 16, 32)
			if err != nil {
				return nil, fmt.Errorf("icons.txt:%d: %w", n+1, err)
			}
			name = f[1]
			g = &glyph{col: color.RGBA{uint8(c >> 16), uint8(c >> 8), uint8(c), 255}}
			ic.src[name] = g
			continue
		}
		if g == nil || l == "" {
			g = nil
			continue
		}
		if g.size == 0 {
			g.size = len(l)
		}
		if len(l) != g.size || len(g.rows) == g.size || strings.Trim(l, ".#+-") != "" {
			return nil, fmt.Errorf("icons.txt:%d: icon %s isn't a square of . # + -", n+1, name)
		}
		g.rows = append(g.rows, l)
	}
	for n, g := range ic.src {
		if len(g.rows) != g.size || g.size == 0 {
			return nil, fmt.Errorf("icons.txt: icon %s has %d rows of %d", n, len(g.rows), g.size)
		}
	}
	return ic, nil
}

// image is an icon with a dark edge around it, in its own colour or another.
func (ic *icons) image(name string, col *color.RGBA) *ebiten.Image {
	g := ic.src[name]
	if g == nil {
		return nil
	}
	c := g.col
	if col != nil {
		c = *col
	}
	k := fmt.Sprint(name, c)
	if m := ic.made[k]; m != nil {
		return m
	}
	n := g.size + 2
	at := func(x, y int) byte {
		if x < 0 || y < 0 || x >= g.size || y >= g.size {
			return '.'
		}
		return g.rows[y][x]
	}
	pix := make([]byte, n*n*4)
	for y := range n {
		for x := range n {
			p := pix[(y*n+x)*4:]
			var q color.RGBA
			switch at(x-1, y-1) {
			case '#':
				q = color.RGBA{255, 248, 230, 255}
			case '+':
				q = c
			case '-':
				q = shade(c, 0.55)
			default:
				if at(x-2, y-1) != '.' || at(x, y-1) != '.' || at(x-1, y-2) != '.' || at(x-1, y) != '.' {
					q = color.RGBA{0, 0, 0, 170} // as WritePixels wants it, alpha worked in
				}
			}
			p[0], p[1], p[2], p[3] = q.R, q.G, q.B, q.A
		}
	}
	m := ebiten.NewImage(n, n)
	m.WritePixels(pix)
	ic.made[k] = m
	return m
}

// once draws a picture made of many shapes, putting it together only the
// first time: smooth circles and lines are dear to draw, and the talents of
// six players are hundreds of them. key names the picture, which reaches no
// further than half from its middle, x, y.
func (ic *icons) once(dst *ebiten.Image, key string, half int, x, y float64, paint func(dst *ebiten.Image, x, y float64)) {
	m := ic.made[key]
	if m == nil {
		m = ebiten.NewImage(2*half, 2*half)
		paint(m, float64(half), float64(half))
		ic.made[key] = m
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(math.Round(x)-float64(half), math.Round(y)-float64(half))
	dst.DrawImage(m, &op)
}

// look is how to draw an icon: in which colour, if not its own, and how
// solid.
type look struct {
	col   *color.RGBA
	faint float32 // 0 is solid, 1 invisible
}

// draw puts an icon's middle at a point, zoom screen pixels to each of its.
func (ic *icons) draw(dst *ebiten.Image, name string, x, y, zoom float64, l look) {
	m := ic.image(name, l.col)
	if m == nil {
		return
	}
	half := float64(m.Bounds().Dx()) * zoom / 2
	var op ebiten.DrawImageOptions
	op.GeoM.Scale(zoom, zoom)
	op.GeoM.Translate(math.Round(x-half), math.Round(y-half))
	op.ColorScale.ScaleAlpha(1 - l.faint)
	dst.DrawImage(m, &op)
}

// ofAbility is an ability's icon: its own, or for one that has none the
// icon of something that works like it.
func (ic *icons) ofAbility(a *data.Ability) string {
	if ic.src[a.ID] != nil {
		return a.ID
	}
	return map[string]string{"bolt": "flare", "dash": "draft", "area": "cinderfall", "around": "stoneskin", "unit": "kindred", "trap": "snare"}[a.Shape]
}

// ofHero is a hero's emblem, or for one that has none that of its role.
func (ic *icons) ofHero(h *data.Hero) string {
	if ic.src[h.ID] != nil {
		return h.ID
	}
	return roles[h.Role]
}

var roles = map[string]string{"tank": "shield", "support": "cure", "damage": "sword"}

// change is one thing an upgrade does to an ability or to the hero: a kind,
// which has a badge, and by how much.
type change struct{ kind, by string }

// percents are the fields that are shares.
var percents = map[string]bool{"slow": true, "haste": true, "mitigate": true, "vulnerable": true, "healCut": true,
	"vamp": true, "spellVamp": true, "missing": true, "thorns": true, "rebirth": true, "attackSpeed": true, "power": true, "spellPower": true, "share": true, "far": true, "splash": true, "wind": true, "store": true}

// badges are the badges of fields that aren't called what their badge is.
var badges = map[string]string{"dur": "duration", "haste": "speed", "healCut": "healcut", "spellVamp": "vamp", "spellPower": "spellpower",
	"attackSpeed": "attackspeed", "every": "attackspeed", "onHit": "damage", "hop": "range", "back": "pulses", "join": "leap", "armor": "mitigate", "ward": "mitigate",
	"interval": "pulses", "delay": "cooldown", "windup": "cooldown", "land": "radius", "push": "range", "life": "duration", "shot": "speed",
	"reel": "leap", "slam": "stun", "hurry": "cooldown", "reach": "range", "splash": "radius", "through": "pierce", "far": "power",
	"leave": "radius", "catch": "shield",
	"wind": "attackspeed", "store": "steam", "cap": "steam", "blast": "radius", "recoil": "leap", "tow": "carry", "count": "gear"}

func badge(field string) string {
	if b := badges[field]; b != "" {
		return b
	}
	return field
}

func amount(field string, v float64) string {
	switch {
	case percents[field]:
		return fmt.Sprintf("%+.0f%%", v*100)
	case field == "cooldown" || field == "dur" || field == "delay" || field == "windup" || field == "interval" || field == "life" || field == "slam":
		return fmt.Sprintf("%+gs", round1(v))
	case field == "hurry":
		return fmt.Sprintf("%+gs", -round1(v))
	case field == "burn" || field == "regen":
		return fmt.Sprintf("%+g/s", round1(v))
	}
	return fmt.Sprintf("%+g", round1(v))
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// changes lists what some mods do, most telling first, each badge once.
func changes(mods []data.Mod) []change {
	var out, late []change
	add := func(field, by string) {
		c := change{badge(field), by}
		for _, l := range [][]change{out, late} {
			for _, x := range l {
				if x.kind == c.kind {
					return
				}
			}
		}
		if c.kind == "duration" { // says little beside anything else
			late = append(late, c)
			return
		}
		out = append(out, c)
	}
	for _, m := range mods {
		if e := m.Effect; e != nil {
			for _, f := range effectFields(e) {
				add(f.name, amount(f.name, f.v))
			}
			for _, f := range []struct {
				on   bool
				name string
			}{{e.Stun, "stun"}, {e.Root, "root"}, {e.Taunt, "taunt"}, {e.Silence, "silence"}, {e.Hide, "hide"}, {e.Undying, "undying"}, {e.Sleep, "sleep"}, {e.Cleanse, "cleanse"}, {e.Reel, "reel"}} {
				if f.on {
					add(f.name, "")
				}
			}
			if len(out) == 0 && e.Dur != 0 {
				add("dur", amount("dur", e.Dur))
			}
			continue
		}
		field := m.Path[strings.LastIndex(m.Path, ".")+1:]
		switch {
		case m.Set != nil:
			add(field, "")
		case m.Mul != 0 && field == "every":
			add(field, fmt.Sprintf("%+.0f%%", (1/m.Mul-1)*100))
		case m.Mul != 0:
			add(field, fmt.Sprintf("%+.0f%%", (m.Mul-1)*100))
		default:
			add(field, amount(field, m.Add))
		}
	}
	return append(out, late...)
}

type field struct {
	name string
	v    float64
}

func effectFields(e *data.Effect) (out []field) {
	for _, f := range []field{{"damage", e.Damage}, {"heal", e.Heal}, {"shield", e.Shield}, {"burn", e.Burn}, {"slow", e.Slow},
		{"haste", e.Haste}, {"mitigate", e.Mitigate}, {"vulnerable", e.Vulnerable}, {"healCut", e.HealCut}, {"vamp", e.Vamp},
		{"spellVamp", e.SpellVamp}, {"attackSpeed", e.AttackSpeed}, {"power", e.Power}, {"spellPower", e.SpellPower}, {"onHit", e.OnHit}, {"regen", e.Regen},
		{"share", e.Share}, {"push", e.Push}, {"missing", e.Missing}, {"thorns", e.Thorns}, {"rebirth", e.Rebirth},
		{"slam", e.Slam}, {"hurry", e.Hurry}, {"reach", e.Reach}, {"splash", e.Splash},
		{"wind", e.Wind}, {"fuse", e.Fuse}, {"store", e.Store}, {"blast", e.Blast}} {
		if f.v != 0 {
			out = append(out, f)
		}
	}
	return out
}

// ofStat is the icon of what a hero-wide upgrade changes.
func ofStat(field string) string {
	switch field {
	case "health", "regen":
		return "heart"
	case "armor", "ward":
		return "armor"
	case "sight":
		return "eye"
	case "speed":
		return "draft"
	case "spellVamp":
		return "burst"
	}
	return "sword"
}

// about says which icon an upgrade starts from, which slot it belongs to
// (-1 the hero) and what it changes. A quest is shown by its reward. ult is
// the ultimate the hero has picked, or -1.
func (ic *icons) about(h *data.Hero, ult int, u *data.Upgrade) (base string, slot int, cs []change) {
	mods := u.Mods
	if u.Quest != nil {
		mods = u.Quest.Mods
	}
	if len(mods) == 0 { // an ultimate to pick
		return u.ID, 3, nil
	}
	slot = mods[0].Slot
	cs = changes(mods)
	if slot < 0 {
		return ofStat(mods[0].Path), slot, cs
	}
	if slot < len(h.Abilities) {
		return ic.ofAbility(&h.Abilities[slot]), slot, cs
	}
	for i := range h.Ultimates {
		if h.Ultimates[i].Final.ID == u.ID { // that one's, whichever is picked
			ult = i
		}
	}
	return ic.ofAbility(&h.Ultimates[max(ult, 0)].Ability), slot, cs
}

// tints are the colours an ability's icon takes on with an effect it didn't
// have.
var tints = map[string]color.RGBA{"burn": {255, 96, 40, 255}, "slow": {120, 200, 255, 255}, "stun": {255, 224, 110, 255},
	"vamp": {232, 70, 80, 255}, "shield": {130, 190, 255, 255}, "vulnerable": {255, 100, 140, 255},
	"regen": {110, 226, 144, 255}, "mitigate": {168, 184, 210, 255}, "healcut": {200, 70, 70, 255}, "sleep": {168, 160, 255, 255}}

// changed draws an icon with what an upgrade does to it: the change is
// played out on the picture itself, and badges in its corners name it.
func (ic *icons) changed(dst *ebiten.Image, base string, cs []change, x, y, zoom float64) {
	r := 8 * zoom
	var l look
	for _, c := range cs {
		if t, ok := tints[c.kind]; ok && l.col == nil {
			l.col = &t
		}
	}
	gold := color.NRGBA{255, 214, 102, 230}
	line := func(x0, y0, x1, y1 float64) {
		vector.StrokeLine(dst, float32(x+x0*r), float32(y+y0*r), float32(x+x1*r), float32(y+y1*r), float32(zoom), gold, false)
	}
	for _, c := range cs {
		switch c.kind {
		case "radius": // it spreads
			vector.StrokeCircle(dst, float32(x), float32(y), float32(r*1.2), float32(zoom), gold, true)
			vector.StrokeCircle(dst, float32(x), float32(y), float32(r*1.45), float32(zoom*0.6), color.NRGBA{255, 214, 102, 120}, true)
		case "range": // it goes further
			line(-1.5, 1.2, 1.5, 1.2)
			line(1.5, 1.2, 1.2, 0.95)
			line(1.5, 1.2, 1.2, 1.45)
			line(-1.5, 0.95, -1.5, 1.45)
		case "pulses": // it comes again
			ic.draw(dst, base, x-r*0.6, y-r*0.35, zoom, look{l.col, 0.75})
			ic.draw(dst, base, x-r*0.3, y-r*0.18, zoom, look{l.col, 0.5})
		case "speed": // it leaves lines behind
			for _, k := range []float64{-0.5, 0, 0.5} {
				line(-1.55, k, -1.1, k)
			}
		case "pierce": // it goes through
			line(-1.5, 1.5, 1.5, -1.5)
			line(1.5, -1.5, 1.05, -1.5)
			line(1.5, -1.5, 1.5, -1.05)
		case "damage", "heal", "power", "health": // there is more of it
			vector.FillCircle(dst, float32(x), float32(y), float32(r*1.1), color.NRGBA{255, 236, 170, 46}, true)
			vector.FillCircle(dst, float32(x), float32(y), float32(r*0.8), color.NRGBA{255, 236, 170, 46}, true)
		}
	}
	ic.draw(dst, base, x, y, zoom, l)
	for _, c := range cs {
		if c.kind == "cooldown" { // the clock runs faster
			clockArc(dst, x, y, r*1.35, -math.Pi*0.35, math.Pi*1.25, zoom, color.NRGBA{140, 200, 255, 230})
		}
	}
	for i, c := range cs[:min(len(cs), 2)] {
		at := x + r
		if i == 0 && len(cs) > 1 { // in the order of the numbers under them
			at = x - r
		}
		ic.badge(dst, c.kind, at, y+r*0.85, max(1, math.Round(zoom*0.6)))
	}
}

// badge draws a badge on a dark plate.
func (ic *icons) badge(dst *ebiten.Image, kind string, x, y, zoom float64) {
	h := 6.5 * zoom * 1.12
	ic.once(dst, fmt.Sprint("badge ", kind, zoom), int(h)+2, x, y, func(dst *ebiten.Image, x, y float64) {
		vector.FillCircle(dst, float32(x), float32(y), float32(h), color.NRGBA{16, 20, 28, 240}, true)
		ic.draw(dst, "b-"+kind, x, y, zoom, look{})
	})
}

// clockArc is a part of a circle with an arrowhead where it ends.
func clockArc(dst *ebiten.Image, x, y, r, from, to, w float64, col color.Color) {
	arc(dst, x, y, r, from, to, w, col)
	px, py := x+r*math.Cos(to), y+r*math.Sin(to)
	for _, d := range []float64{-0.5, 0.5} {
		a := to - 0.32
		k := r * (1 + d*0.6)
		vector.StrokeLine(dst, float32(px), float32(py), float32(x+k*math.Cos(a)), float32(y+k*math.Sin(a)), float32(w), col, true)
	}
}

func arc(dst *ebiten.Image, x, y, r, from, to, w float64, col color.Color) {
	const n = 24
	px, py := x+r*math.Cos(from), y+r*math.Sin(from)
	for i := 1; i <= n; i++ {
		a := from + (to-from)*float64(i)/n
		qx, qy := x+r*math.Cos(a), y+r*math.Sin(a)
		vector.StrokeLine(dst, float32(px), float32(py), float32(qx), float32(qy), float32(w), col, true)
		px, py = qx, qy
	}
}

// counts are the icons of what quests count.
var counts = map[string]string{"damage": "burst", "spellDamage": "burst", "healing": "cure", "blocked": "shield",
	"kills": "skull", "takedowns": "skull", "creeps": "helmet", "basics": "sword", "casts": "overheat"}

// rankCols are the colours of the ranks in ladder.json.
var rankCols = map[string]color.RGBA{"Clay": {164, 108, 78, 255}, "Copper": {214, 130, 80, 255}, "Iron": {150, 160, 176, 255},
	"Silver": {214, 224, 236, 255}, "Gold": {255, 210, 90, 255}, "Diamond": {130, 224, 255, 255}}

// sign is a step of a line made of icons and, where it can't be helped,
// words or numbers.
type sign struct {
	icon string
	col  *color.RGBA
	text string
}

// signs draws a line of them around a point.
func (ic *icons) signs(dst *ebiten.Image, ss []sign, x, y, zoom float64, faint float32) {
	wide := func(s sign) float64 {
		if s.icon != "" {
			return 18 * zoom
		}
		return float64(ui.TextWidth(s.text)) * zoom
	}
	const gap = 3
	w := -gap * zoom
	for _, s := range ss {
		w += wide(s) + gap*zoom
	}
	x -= w / 2
	for _, s := range ss {
		if s.icon != "" {
			ic.draw(dst, s.icon, x+9*zoom, y, zoom, look{s.col, faint})
		} else {
			c := color.RGBA{255, 246, 220, 255}
			if s.col != nil {
				c = *s.col
			}
			n := color.NRGBA{c.R, c.G, c.B, uint8(255 * (1 - faint))}
			label(dst, s.text, x+wide(s)/2, y-6*zoom, zoom, n)
		}
		x += wide(s) + gap*zoom
	}
}
