package view

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/proto"
	"gatepath/internal/transport"
)

// home is everything outside a match: name, hero, queue and rooms.
type home struct {
	a       *App
	doc     *ui.Document
	conn    transport.Conn
	dialing chan dialed
	wait    int // ticks before dialing again
	msgs    chan []byte
	ended   chan error
	last    proto.LobbyStatus
	session string
	name    string
	hero    string
	err     string
	errFor  int
	custom  bool // the custom game page is showing
	anyone  bool // meet players of any rank in the queue
	shown   string
	bots    bool
	skill   int  // of the hero's five, the one being read about; -1 for none
	howto   bool // how to host is showing
}

type dialed struct {
	c   transport.Conn
	err error
}

const homeMarkup = `
<div id="page">
	<div id="title"></div>
	<div id="who">
		<div id="name" class="line" data-act="name" data-hint="Your name"></div>
		<div id="sign" class="line" data-act="account"></div>
	</div>
	<div id="rank" data-hint="Rank"></div>
	<div id="heroes"></div>
	<div id="about"></div>
	<div id="acts"></div>
	<div id="err"></div>
	<div id="foot" data-hint="Players online"></div>
</div>
<div id="hint"></div>`

const homeCSS = `
#page { position: absolute; left: 50%; display: flex; flex-direction: column; gap: 8px; translate: -50% 0px; }
#title { height: 56px; pointer-events: none; }
.line { background: #1a212c; border: 1px solid #39424f; padding: 15px 10px; color: #dfe6ef; text-align: center; }
.line:hover { border: 1px solid #ffd666; }
#who { display: flex; gap: 6px; }
#rank { height: 24px; }
#heroes { display: flex; gap: 6px; }
.pair { display: flex; gap: 6px; }
.hero { background: #1a212c; border: 2px solid #2b3442; height: 104px; }
.hero:hover { border: 2px solid #6d7f99; }
.hero.on { border: 2px solid #ffd666; background: #2a3140; }
#about { background: #141a23; padding: 6px 8px; }
#kit { display: flex; gap: 0px; height: 46px; }
.skill { height: 46px; }
.name { color: #f6efd9; }
#acts { display: flex; flex-direction: column; gap: 6px; }
.text { color: #b7c1cf; text-align: center; padding: 6px 2px; }
.code { color: #ffd666; text-align: center; height: 34px; }
.team { background: #141a23; padding: 6px; }
.t0 { color: #8cc4ff; }
.t1 { color: #ffb27d; }
.seat { display: flex; gap: 6px; height: 20px; }
.pic { width: 20px; height: 18px; }
#err { color: #ff8f86; text-align: center; }
#foot { height: 20px; }` + actCSS

func newHome(a *App) (*home, error) {
	doc, err := ui.NewDocument(homeMarkup, homeCSS)
	if err != nil {
		return nil, err
	}
	h := &home{a: a, doc: doc, session: load("session"), name: a.opt.Name, hero: a.opt.Hero, bots: a.opt.Bots,
		anyone: load("anyone") == "1", skill: -1}
	if len(h.session) < 16 {
		h.session = proto.NewSession()
		save("session", h.session)
	}
	if h.name == "" {
		h.name = load("name")
	}
	if h.name == "" {
		h.name = "Player " + strings.ToUpper(h.session[:3])
	}
	if h.hero == "" {
		h.hero = load("hero")
	}
	if a.set.Hero(h.hero) < 0 {
		h.hero = a.set.Heroes[0].ID
	}
	doc.ByID("title").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		label(dst, "GATEPATH", float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+8, 3, color.NRGBA{255, 230, 170, 255})
	}
	for _, x := range a.set.Heroes {
		e := ui.New("div", "hero")
		e.Attrs = map[string]string{"data-hero": x.ID, "data-hint": x.Name}
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			box := e.Rect
			t := 0.6
			if h.hero == x.ID {
				t = math.Pi/2 + math.Sin(float64(a.ticks)/60)*0.9
			}
			a.icons.draw(dst, roles[x.Role], float64(box.Min.X)+14, float64(box.Min.Y)+14, 1, look{})
			a.models.show(dst, x.Model+"_us", float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y)+80, t, 2.4)
		}
		doc.ByID("heroes").Append(e)
	}
	doc.ByID("rank").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		s := &h.last
		if s.Rank == "" {
			return
		}
		ss := []sign{{icon: "rank"}, {text: fmt.Sprint(s.Rating)}}
		if c, ok := rankCols[s.Rank]; ok {
			ss[0].col = &c
		}
		if s.Change != 0 {
			c := color.RGBA{110, 226, 144, 255}
			if s.Change < 0 {
				c = color.RGBA{255, 110, 100, 255}
			}
			ss = append(ss, sign{text: fmt.Sprintf("%+d", s.Change), col: &c})
		}
		a.icons.signs(dst, ss, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
	}
	doc.ByID("foot").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		a.icons.signs(dst, []sign{{icon: "person"}, {text: fmt.Sprint(h.last.Online)}}, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0.5)
	}
	doc.ByID("sign").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		l := look{faint: 0.35}
		if h.last.Account != "" {
			l = look{col: &color.RGBA{110, 226, 144, 255}}
		}
		a.icons.draw(dst, "person", float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, l)
	}
	return h, nil
}

// wsBase is the ws:// address of a lobby at an http:// one. In a browser
// there is none: paths go to the page's own host.
func wsBase(addr string) string {
	addr = strings.TrimSuffix(addr, "/")
	if strings.HasPrefix(addr, "http") {
		return "ws" + strings.TrimPrefix(addr, "http")
	}
	return addr
}

// net keeps the connection to the lobby up, also during a match.
func (h *home) net() {
	if h.wait > 0 {
		h.wait--
	}
	switch {
	case h.conn == nil && h.dialing == nil && h.wait == 0:
		h.dialing = make(chan dialed, 1)
		ch, addr := h.dialing, wsBase(h.a.opt.Lobby)+"/lobby"
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			c, err := transport.DialWS(ctx, addr)
			ch <- dialed{c, err}
		}()
	case h.dialing != nil:
		select {
		case d := <-h.dialing:
			h.dialing = nil
			if d.err != nil {
				h.wait = 120
				if h.a.match == nil {
					h.err = "Can't reach the server. Trying again..."
				}
				return
			}
			h.err = ""
			h.conn = d.c
			h.msgs, h.ended = make(chan []byte, 64), make(chan error, 1)
			go func(c transport.Conn, msgs chan []byte, ended chan error) {
				for {
					b, err := c.Recv(context.Background())
					if err != nil {
						ended <- err
						return
					}
					msgs <- b
				}
			}(h.conn, h.msgs, h.ended)
			h.hello()
			if h.bots {
				h.bots = false
				h.ask(proto.LobbyRequest{Type: "bots", Hero: h.hero})
			}
		default:
		}
	}
	for h.conn != nil {
		select {
		case b := <-h.msgs:
			var s proto.LobbyStatus
			if json.Unmarshal(b, &s) == nil {
				h.status(s)
			}
		case <-h.ended:
			h.conn = nil
			h.wait = 60
			h.last.State = ""
		default:
			return
		}
	}
}

func (h *home) status(s proto.LobbyStatus) {
	if s.Error != "" {
		h.err, h.errFor = s.Error, 60*6
	}
	if s.State == "queue" && h.last.State != "queue" || s.State == "match" && h.last.State != "match" {
		h.err = ""
	}
	h.last = s
	h.a.found(s.Ticket)
}

func (h *home) hello() {
	h.ask(proto.LobbyRequest{Type: "hello", Session: h.session, Name: h.name, Hero: h.hero, Version: proto.Version})
}

func (h *home) ask(q proto.LobbyRequest) {
	if h.conn == nil {
		return
	}
	b, _ := json.Marshal(q)
	_ = h.conn.Send(b)
}

// leftMatch is called when the player leaves a match or it is over.
func (h *home) leftMatch() {
	h.a.ticket = proto.LobbyTicket{}
	if h.last.State == "match" {
		h.ask(proto.LobbyRequest{Type: "leave"})
		h.last.State, h.last.Ticket = "idle", nil
	}
}

type button struct{ icon, act, class, hint string }

func (h *home) update() {
	a := h.a
	if h.errFor > 0 {
		if h.errFor--; h.errFor == 0 {
			h.err = ""
		}
	}
	h.build()
	w := min(a.w-20, 360)
	page := h.doc.ByID("page")
	page.SetStyle("width", px(w))
	h.doc.ByID("name").SetStyle("width", px(w-6-52))
	h.doc.ByID("sign").SetStyle("width", px(52))
	page.SetStyle("top", px(a.top+max(4, (a.h-a.top-a.bottom-470)/3)))
	// A low window, or a phone on its side: what can be done without goes.
	low := a.h-a.top-a.bottom < 400
	lowest := !h.pairs(a)
	show(h.doc.ByID("title"), !lowest)
	show(h.doc.ByID("about"), !low)
	show(h.doc.ByID("foot"), !lowest)
	for _, e := range h.doc.ByID("heroes").Children {
		e.SetStyle("width", px((w-12)/3))
		e.SetClass("on", e.Attr("data-hero") == h.hero)
	}
	a.hint(h.doc)
	h.doc.Update(a.w, a.h, a.in.mx, a.in.my)
	for _, p := range a.in.pointers {
		if p.down {
			p.use = h.doc.At(p.x, p.y)
		}
		e, ok := p.use.(*ui.Element)
		if !ok || e == nil || !p.up || h.doc.At(p.x, p.y) != e {
			continue
		}
		if held(p) && e.Closest("data-hint") != nil {
			continue // that was to read what it is
		}
		if x := e.Closest("data-skill"); x != nil {
			if i := int(x.Attr("data-skill")[0] - '0'); i != h.skill {
				h.skill = i
			} else {
				h.skill = -1
			}
			a.snd.play("click", 0.5)
		} else if x := e.Closest("data-hero"); x != nil {
			h.hero = x.Attr("data-hero")
			h.skill = -1
			save("hero", h.hero)
			a.snd.play("click", 0.7)
			h.ask(proto.LobbyRequest{Type: "hero", Hero: h.hero})
		} else if x := e.Closest("data-act"); x != nil {
			a.snd.play("click", 0.7)
			h.act(x.Attr("data-act"))
			return
		}
	}
}

func (h *home) act(what string) {
	switch what {
	case "account":
		h.a.in.cancel()
		if !account(h.session, h.last.Account) {
			h.err, h.errFor = "Accounts work in the browser only", 60*6
		}
	case "name":
		if h.last.Account != "" { // that's their name, then
			h.act("account")
			return
		}
		if n, ok := prompt("Your name", h.name); ok && strings.TrimSpace(n) != "" {
			h.name = strings.TrimSpace(n)
			save("name", h.name)
			h.hello()
		}
		h.a.in.cancel()
	case "anyone":
		h.anyone = !h.anyone
		save("anyone", map[bool]string{true: "1", false: "0"}[h.anyone])
		if h.last.State == "queue" {
			h.ask(proto.LobbyRequest{Type: "queue", Hero: h.hero, Anyone: h.anyone})
		}
	case "queue":
		h.ask(proto.LobbyRequest{Type: "queue", Hero: h.hero, Anyone: h.anyone})
	case "bots", "create":
		h.ask(proto.LobbyRequest{Type: what, Hero: h.hero})
	case "leave", "start":
		h.ask(proto.LobbyRequest{Type: what})
	case "howto":
		h.howto = !h.howto
	case "here":
		h.a.here()
	case "custom":
		h.custom = !h.custom
	case "join":
		if c, ok := prompt("Room code", ""); ok && strings.TrimSpace(c) != "" {
			h.ask(proto.LobbyRequest{Type: "join", Code: c, Hero: h.hero})
		}
		h.a.in.cancel()
	case "team":
		for _, m := range h.last.Room.Members {
			if m.You {
				h.ask(proto.LobbyRequest{Type: "team", Team: 1 - m.Team})
			}
		}
	case "sound":
		h.a.setMuted(!h.a.snd.muted)
	}
}

// build fills the page in for where the player stands.
func (h *home) build() {
	a, s := h.a, &h.last
	name, hint := h.name, "Sign in"
	if s.Account != "" {
		name, hint = s.Account, "Your account"
	}
	h.doc.ByID("name").Text = name
	h.doc.ByID("sign").Attrs["data-hint"] = hint
	h.doc.ByID("err").Text = h.err
	h.buildAbout()

	key, _ := json.Marshal([]any{s.State, s.Queued, s.Waited, s.Room, s.Reach, h.custom, h.anyone, h.conn != nil, a.snd.muted, h.pairs(a), a.away, h.howto, a.w})
	if string(key) == h.shown {
		return
	}
	h.shown = string(key)
	e := h.doc.ByID("acts")
	e.Clear()
	text := func(class, t string) {
		x := ui.New("div", class)
		x.Text = t
		e.Append(x)
	}
	// row puts buttons side by side.
	wide := min(a.w-20, 360)
	row := func(bs ...button) {
		r := ui.New("div", "pair")
		for _, b := range bs {
			r.Append(a.button(b.icon, b.act, b.class, b.hint, (wide-6*(len(bs)-1))/len(bs)))
		}
		e.Append(r)
	}
	// line is a line of icons and numbers.
	line := func(high int, hint string, ss ...sign) {
		x := ui.New("div")
		x.Attrs = map[string]string{"data-hint": hint}
		x.SetStyle("height", px(high))
		x.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			a.icons.signs(dst, ss, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
		}
		e.Append(x)
	}
	sound := button{"sound", "sound", "", "Sound is on"}
	if a.snd.muted {
		sound.icon, sound.hint = "mute", "Sound is off"
	}
	whom := button{"alike", "anyone", "", "Players of about your rank"}
	if h.anyone {
		whom.icon, whom.hint = "anyone", "Players of any rank"
	}
	play := button{"play", "queue", "main", "Play 3v3"}
	switch {
	case h.conn == nil:
		line(40, "Connecting", sign{icon: "plug"}, sign{text: "..."})
	case s.State == "match" && a.away != "":
		line(34, "Your match goes on on another device", sign{icon: "phone"}, sign{icon: "play"})
		row(button{"swap", "here", "main", "Play it here"})
	case s.State == "match":
		line(40, "Joining the match", sign{icon: "play"}, sign{text: "..."})
	case s.State == "queue":
		var ss []sign
		full := 2 * a.set.Rules.TeamSize
		for i := range full {
			p := sign{icon: "person", col: &color.RGBA{58, 66, 80, 255}}
			if i < s.Queued {
				p.col = &color.RGBA{140, 196, 255, 255}
			}
			ss = append(ss, p)
		}
		line(26, "Players looking", ss...)
		reach := []sign{{icon: "anyone"}}
		if s.Reach > 0 {
			reach = []sign{{icon: "alike"}, {text: fmt.Sprintf("%d - %d", max(0, s.Rating-s.Reach), s.Rating+s.Reach)}}
		}
		line(24, "Ratings looked for", reach...)
		line(24, "Bots join after", sign{icon: "robot"}, sign{text: fmt.Sprintf("%d:%02d", s.BotsIn/60, s.BotsIn%60)})
		row(whom, button{"cross", "leave", "", "Stop looking"})
	case s.Room != nil:
		h.buildRoom(e, line, row)
	case h.custom:
		row(button{"plus", "create", "main", "Create a room"}, button{"key", "join", "main", "Join with a code"})
		row(button{"back", "custom", "", "Back"}, button{"computer", "howto", "", "Host on your own computer"})
		if h.howto {
			text("text", "Start the match program there with -host, and join with the code it shows.")
		}
	default:
		row(play)
		row(button{"robot", "bots", "", "Practice with bots"}, button{"people", "custom", "", "Custom game"}, whom, sound)
	}
}

// buildAbout shows what the chosen hero can do: three abilities, then the
// two ultimates to pick from. A tap on one tells more.
func (h *home) buildAbout() {
	a := h.a
	about := h.doc.ByID("about")
	k := fmt.Sprint(h.hero, h.skill, a.w)
	if about.Attr("data-for") == k {
		return
	}
	about.Clear()
	about.Attrs = map[string]string{"data-for": k}
	x := &a.set.Heroes[a.set.Hero(h.hero)]
	five := []*data.Ability{&x.Abilities[0], &x.Abilities[1], &x.Abilities[2], &x.Ultimates[0].Ability, &x.Ultimates[1].Ability}
	kit := ui.New("div", "kit")
	kit.ID = "kit"
	for i, y := range five {
		e := ui.New("div", "skill")
		e.Attrs = map[string]string{"data-skill": fmt.Sprint(i), "data-hint": y.Name}
		e.SetStyle("width", px((min(a.w-20, 360)-16)/5))
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
			back := slotCols[min(i, 3)]
			vector.FillCircle(dst, float32(cx), float32(cy), 21, shade(back, 0.6), true)
			edge := shade(back, 1.1)
			if i == h.skill {
				edge = goldCol
			}
			vector.StrokeCircle(dst, float32(cx), float32(cy), 21, 2, edge, true)
			a.icons.draw(dst, a.icons.ofAbility(y), cx, cy, 2, look{})
		}
		kit.Append(e)
	}
	about.Append(kit)
	if h.skill >= 0 {
		n, t := ui.New("div", "name"), ui.New("div", "text")
		n.Text, t.Text = five[h.skill].Name, five[h.skill].Text
		n.SetStyle("text-align", "center")
		about.Append(n, t)
	}
}

// pairs reports whether the page is high enough to have one column.
func (h *home) pairs(a *App) bool { return a.h-a.top-a.bottom >= 480 }

func (h *home) buildRoom(e *ui.Element, line func(int, string, ...sign), row func(...button)) {
	a, r := h.a, h.last.Room
	c := ui.New("div", "code")
	c.Attrs = map[string]string{"data-hint": "Others join with this code"}
	c.Paint = func(dst *ebiten.Image, b image.Rectangle) {
		a.icons.signs(dst, []sign{{icon: "key"}, {text: r.Code, col: &goldCol}}, float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y+b.Max.Y)/2, 2, 0)
	}
	e.Append(c)
	if r.Host != "" {
		line(22, "Runs on this player's computer", sign{icon: "computer"}, sign{text: r.Host})
	}
	pic := func(name string, col *color.RGBA) *ui.Element {
		x := ui.New("div", "pic")
		x.Paint = a.painted(name, 1, col)
		return x
	}
	leader := false
	for team := range 2 {
		box := ui.New("div", "team")
		col := usCol
		if team == 1 {
			col = themCol
		}
		n := 0
		for _, m := range r.Members {
			if m.Team != team {
				continue
			}
			n++
			x := ui.New("div", "seat")
			if i := a.set.Hero(m.Hero); i >= 0 {
				x.Append(pic(a.icons.ofHero(&a.set.Heroes[i]), &col))
			}
			t := ui.New("div", fmt.Sprintf("t%d", team))
			t.Text = m.Name
			x.Append(t)
			if m.Leader {
				x.Append(pic("crown", nil))
			}
			leader = leader || m.Leader && m.You
			box.Append(x)
		}
		bots := ui.New("div", "seat")
		for ; n < a.set.Rules.TeamSize; n++ {
			bots.Append(pic("robot", nil))
		}
		if len(bots.Children) > 0 {
			box.Append(bots)
		}
		e.Append(box)
	}
	if leader {
		row(button{"play", "start", "main", "Start"})
	} else {
		line(24, "The leader starts the match", sign{icon: "crown"}, sign{icon: "hourglass"})
	}
	row(button{"swap", "team", "", "Change team"}, button{"door", "leave", "", "Leave the room"})
}

func (h *home) draw(dst *ebiten.Image) {
	dst.Fill(color.RGBA{20, 25, 33, 255})
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
}
