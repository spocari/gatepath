package view

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
)

// Talents are what a hero chooses as it gains levels. The panel shows the
// player's own, a button for each level: those taken, the one to take now
// and those to come. The scoreboard shows what everyone has taken.

const talentCSS = `
#picks { position: absolute; left: 50%; translate: -50% 0px; background: #10141cee; border: 1px solid #ffd666; padding: 8px; display: flex; flex-direction: column; gap: 6px; }
.cards { display: flex; gap: 6px; }
.tab { height: 34px; background: #1a212c; border: 1px solid #39424f; }
.tab:hover { background: #2a3140; }
.tab.on { background: #33404f; border: 1px solid #f6efd9; }
.pick { background: #1a212c; border: 1px solid #46536a; height: 112px; }
.pick:hover { background: #232c3a; border: 1px solid #ffd666; }
.pick.on { background: #2a3140; border: 1px solid #ffd666; }
.pick.had { background: #1c3527; border: 1px solid #6ee290; }
.name { color: #f6efd9; pointer-events: none; }
.text { color: #b7c1cf; pointer-events: none; }
.desc { padding: 2px 4px; pointer-events: none; }
#level { position: absolute; }
.act.low { height: 26px; }
.sides { display: flex; gap: 8px; }
.rows { display: flex; flex-direction: column; gap: 3px; }
.row.tall { height: 30px; padding: 0px 4px; }
.t { width: 30px; height: 30px; text-align: center; }
.th { width: 30px; text-align: center; color: #8b95a3; }`

// talents are the player's own.
func (h *hud) talents() []data.Talent {
	return h.m.c.Set.Talents(h.m.c.Hero, h.m.c.Kit.Ult)
}

// due is which of them is waiting to be chosen, or -1. A choice just sent
// counts as made for a moment, until the server has answered.
func (h *hud) due() int {
	if len(h.m.c.Kit.Picks) == 0 || h.m.film != nil || h.m.over >= 0 || h.sent >= 0 && h.sent <= 45 {
		return -1
	}
	return len(h.m.c.Kit.Taken)
}

// openTalents opens the panel where it matters: the choice to make, else
// the next to come.
func (h *hud) openTalents() {
	h.open, h.sel = true, -1
	h.tab = min(len(h.m.c.Kit.Taken), len(h.talents())-1)
}

func (h *hud) turnTo(tab int) {
	if tab != h.tab {
		h.tab, h.sel = tab, -1
	}
}

// buildPicks fills the panel. A choice is a card: the icon of what it
// changes, with the change worked into it. Words come only for the one that
// is under the mouse, or that a finger has tapped once; a second tap takes
// it, if its level has come.
func (h *hud) buildPicks() {
	a, c := h.m.a, h.m.c
	if e := h.doc.Hover(); e != nil && !a.in.touch {
		if k := e.Closest("data-pick"); k != nil {
			h.sel = int(k.Attr("data-pick")[0] - '0')
		}
	}
	ts, due := h.talents(), h.due()
	cs := ts[h.tab].Options
	if h.sel >= len(cs) {
		h.sel = -1
	}
	k := fmt.Sprint(h.tab, h.sel, due, len(c.Kit.Taken), c.Kit.Ult, a.in.touch)
	if k == h.list {
		return
	}
	h.list = k
	e := h.doc.ByID("picks")
	e.Clear()
	const w = 3*92 + 12
	e.SetStyle("width", px(w+18))

	tabs := ui.New("div", "pair")
	for i, t := range ts {
		b := ui.New("div", "tab")
		b.SetClass("on", i == h.tab)
		b.SetStyle("width", px((w-6*(len(ts)-1))/len(ts)))
		b.Attrs = map[string]string{"data-tab": fmt.Sprint(i)}
		b.Paint = func(dst *ebiten.Image, r image.Rectangle) { h.paintTab(dst, b.Rect, i, t.Level) }
		tabs.Append(b)
	}
	e.Append(tabs)

	taken := ""
	if h.tab < len(c.Kit.Taken) {
		taken = c.Kit.Taken[h.tab]
	}
	cards := ui.New("div", "cards")
	for i := range cs {
		b := ui.New("div", "pick")
		b.SetClass("on", i == h.sel)
		b.SetClass("had", cs[i].ID == taken)
		b.SetStyle("width", px((w-6*(len(cs)-1))/len(cs)))
		b.Attrs = map[string]string{"data-pick": fmt.Sprint(i)}
		b.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			h.paintPick(dst, r, &cs[i])
			switch {
			case cs[i].ID == taken:
				a.icons.draw(dst, "check", float64(r.Min.X)+11, float64(r.Min.Y)+11, 1, look{})
			case taken != "": // passed over
				b := b.Rect.Inset(1)
				vector.FillRect(dst, float32(b.Min.X), float32(b.Min.Y), float32(b.Dx()), float32(b.Dy()), color.NRGBA{20, 25, 33, 165}, false)
			case h.tab == due && !a.in.touch:
				label(dst, fmt.Sprint(i+1), float64(r.Min.X)+8, float64(r.Min.Y)+3, 1, color.NRGBA{255, 246, 220, 200})
			}
		}
		cards.Append(b)
	}
	e.Append(cards)
	if h.sel >= 0 {
		e.Append(describe(&cs[h.sel]))
	}
	row := ui.New("div", "pair")
	if h.tab == due && h.sel >= 0 && a.in.touch {
		row.Append(a.button("cross", "later", "", "Later", (w-6)/2), a.button("check", "take", "main", "Take it", (w-6)/2))
	} else {
		row.Append(a.button("cross", "later", "", "Close", w))
	}
	e.Append(row)
}

// describe puts an upgrade in words.
func describe(u *data.Upgrade) *ui.Element {
	d := ui.New("div", "desc")
	n, x := ui.New("div", "name"), ui.New("div", "text")
	n.Text, x.Text = u.Name, u.Text
	d.Append(n, x)
	if u.Quest != nil {
		q := ui.New("div", "text")
		q.SetStyle("color", "#ffd666")
		q.Text = "Reward: " + u.Quest.Text
		d.Append(q)
	}
	return d
}

// paintTab draws a level's button: underlined green once chosen, gold when
// there is a choice to make, dim while it is still to come.
func (h *hud) paintTab(dst *ebiten.Image, r image.Rectangle, i, level int) {
	col, under := color.NRGBA{130, 140, 156, 255}, color.RGBA{}
	switch {
	case i < len(h.m.c.Kit.Taken):
		col, under = color.NRGBA{246, 239, 217, 255}, color.RGBA{110, 226, 144, 255}
	case i == h.due():
		col, under = color.NRGBA{255, 214, 102, 255}, goldCol
	}
	label(dst, fmt.Sprint(level), float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+5, 2, col)
	if under.A > 0 {
		vector.FillRect(dst, float32(r.Min.X+1), float32(r.Max.Y-4), float32(r.Dx()-2), 3, under, false)
	}
}

// disc draws an upgrade's icon on a disc of its ability's colour, and says
// what it changes.
func (ic *icons) disc(dst *ebiten.Image, hero *data.Hero, ult int, u *data.Upgrade, x, y, rad, zoom float64, most int) []change {
	base, slot, cs := ic.about(hero, ult, u)
	back := color.RGBA{70, 76, 90, 255} // the hero's own
	if slot >= 0 {
		back = slotCols[slot] // as on the ability's button
	}
	ic.once(dst, fmt.Sprint("disc ", hero.ID, " ", u.ID, " ", base, rad, zoom, most), int(rad)+4, x, y, func(dst *ebiten.Image, x, y float64) {
		vector.FillCircle(dst, float32(x), float32(y), float32(rad), shade(back, 0.55), true)
		vector.StrokeCircle(dst, float32(x), float32(y), float32(rad), float32(min(zoom, 2)), shade(back, 1.2), true)
		ic.changed(dst, base, cs[:min(most, len(cs))], x, y, zoom)
	})
	return cs
}

// paintPick draws a choice's card.
func (h *hud) paintPick(dst *ebiten.Image, r image.Rectangle, u *data.Upgrade) {
	ic := h.m.a.icons
	x, y := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+40
	cs := ic.disc(dst, h.m.c.Hero, h.m.c.Kit.Ult, u, x, y, 33, 2, 9)
	// How much, for the first change or two.
	var ss []sign
	for _, c := range cs {
		if c.by != "" && len(ss) < 2 {
			ss = append(ss, sign{text: c.by})
		}
	}
	at := float64(r.Min.Y) + 85
	ic.signs(dst, ss, x, at, 1, 0)
	if q := u.Quest; q != nil {
		ic.draw(dst, "quest", float64(r.Max.X)-11, float64(r.Min.Y)+11, 1, look{})
		ic.signs(dst, []sign{{icon: counts[q.Count]}, {text: fmt.Sprint(q.Goal)}}, x, at+16, 1, 0)
	}
}

// paintLevel draws the player's level, the button that opens the panel.
func (h *hud) paintLevel(dst *ebiten.Image, r image.Rectangle) {
	l := h.m.c.Last()
	if l == nil {
		return
	}
	x, y, rad := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, float64(r.Dx())/2-3
	edge := shade(goldCol, 0.75)
	if h.due() >= 0 && h.m.ticks/20%2 == 0 {
		edge = color.RGBA{255, 246, 220, 255}
	}
	vector.FillCircle(dst, float32(x), float32(y), float32(rad), color.NRGBA{16, 20, 28, 235}, true)
	vector.StrokeCircle(dst, float32(x), float32(y), float32(rad), 2, edge, true)
	arc(dst, x, y, rad-3, -math.Pi/2, -math.Pi/2+2*math.Pi*l.Self.XP, 2, goldCol)
	label(dst, fmt.Sprint(l.Self.Level), x, y-12, 2, color.NRGBA{255, 230, 160, 255})
}

// taken is what a seat has chosen at each level, nil where it hasn't yet.
func (h *hud) taken(seat int) []*data.Upgrade {
	c := h.m.c
	x := c.Scores.Seats[seat]
	hero := &c.Set.Heroes[c.Welcome.Seats[seat].Hero]
	ult := -1
	for i, t := range c.Set.Talents(hero, -1) {
		if t.Level == c.Set.Rules.UltimateLevel && i < len(x.Talents) && len(t.Options) == 2 {
			ult = x.Talents[i]
		}
	}
	var out []*data.Upgrade
	for i, t := range c.Set.Talents(hero, ult) {
		var u *data.Upgrade
		if i < len(x.Talents) && x.Talents[i] >= 0 && x.Talents[i] < len(t.Options) {
			u = &t.Options[x.Talents[i]]
		}
		out = append(out, u)
	}
	return out
}

// buildTalents is the scoreboard's other side: a row for each player, a
// column for each level. The one under the mouse or last tapped is put in
// words, beside the rows where there is room and under them where not.
func (h *hud) buildTalents(e *ui.Element, wide int) {
	m, c := h.m, h.m.c
	beside := m.a.w >= 640
	name := wide - 20 - 26 - 6*30 - 8*4 - 8
	tight := name < 50 // no room for the level
	if tight {
		name += 30
	}
	cell := func(class, text string, w int) *ui.Element {
		x := ui.New("div", class)
		x.Text = text
		x.SetStyle("width", px(w))
		return x
	}
	rows := ui.New("div", "rows")
	hd := ui.New("div", "head")
	hd.Append(cell("i", "", 20), cell("n", "", name))
	if !tight {
		hd.Append(cell("i", "", 26))
	}
	for _, t := range c.Set.Talents(c.Hero, -1) {
		hd.Append(cell("th", fmt.Sprint(t.Level), 30))
	}
	rows.Append(hd)
	var about *data.Upgrade
	for _, team := range []int{c.Team, 1 - c.Team} {
		for i, s := range c.Welcome.Seats {
			if s.Team != team || i >= len(c.Scores.Seats) {
				continue
			}
			r := ui.New("div", "row")
			r.SetClass("tall", true)
			r.SetClass("me", i == c.Welcome.Seat)
			em := m.emblem(&c.Welcome.Seats[i])
			pic := cell("i", "", 20)
			pic.SetStyle("height", "30px")
			pic.Paint = m.a.painted(em.icon, 1, em.col)
			n := cell("n", cut(s.Name, name), name)
			n.SetStyle("color", teamCSS(team == c.Team))
			n.SetStyle("padding", "9px 0px")
			r.Append(pic, n)
			if !tight {
				lv := cell("th", fmt.Sprint(c.Scores.Seats[i].Level), 26)
				lv.SetStyle("padding", "9px 0px")
				r.Append(lv)
			}
			hero := &c.Set.Heroes[s.Hero]
			for j, u := range h.taken(i) {
				x := cell("t", "", 30)
				on := u != nil && h.peek == [2]int{i, j}
				if u != nil {
					x.Attrs = map[string]string{"data-talent": fmt.Sprint(i, " ", j)}
				}
				if on {
					about = u
				}
				x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
					cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
					if u == nil {
						m.a.icons.once(dst, "untaken", 7, cx, cy, func(dst *ebiten.Image, x, y float64) {
							vector.StrokeCircle(dst, float32(x), float32(y), 5, 1, color.NRGBA{90, 98, 112, 160}, true)
						})
						return
					}
					m.a.icons.disc(dst, hero, -1, u, cx, cy, 13, 1, 1)
					if on {
						vector.StrokeCircle(dst, float32(cx), float32(cy), 14, 2, color.RGBA{255, 246, 220, 255}, true)
					}
				}
				r.Append(x)
			}
			rows.Append(r)
		}
	}
	side := ui.New("div")
	if about != nil {
		side.Append(describe(about))
	}
	if beside {
		side.SetStyle("width", px(aboutWide))
		both := ui.New("div", "sides")
		both.Append(rows, side)
		e.Append(both)
		return
	}
	e.Append(rows)
	if about != nil {
		side.SetStyle("width", px(wide))
		e.Append(side)
	}
}

const aboutWide = 190 // of the words beside the rows

func teamCSS(own bool) string {
	if own {
		return "#8cc4ff"
	}
	return "#ffb27d"
}
