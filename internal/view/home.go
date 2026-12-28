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
	"github.com/spocari/ui"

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
}

type dialed struct {
	c   transport.Conn
	err error
}

const homeMarkup = `
<div id="page">
	<div id="title"></div>
	<div id="who">
		<div id="name" class="line" data-act="name"></div>
		<div id="sign" class="line" data-act="account"></div>
	</div>
	<div id="rank"></div>
	<div id="heroes"></div>
	<div id="about"></div>
	<div id="acts"></div>
	<div id="err"></div>
	<div id="foot"></div>
</div>`

const homeCSS = `
#page { position: absolute; left: 50%; display: flex; flex-direction: column; gap: 8px; translate: -50% 0px; }
#title { height: 56px; pointer-events: none; }
.line { background: #1a212c; border: 1px solid #39424f; padding: 15px 10px; color: #dfe6ef; text-align: center; }
.line:hover { border: 1px solid #ffd666; }
#who { display: flex; gap: 6px; }
#rank { text-align: center; color: #ffd666; pointer-events: none; }
#heroes { display: flex; gap: 6px; }
.pair { display: flex; gap: 6px; }
.hero { background: #1a212c; border: 2px solid #2b3442; height: 118px; padding: 98px 0px 0px 0px; text-align: center; color: #b7c1cf; }
.hero:hover { border: 2px solid #6d7f99; }
.hero.on { border: 2px solid #ffd666; background: #2a3140; color: #fff6d8; }
#about { background: #141a23; padding: 8px; height: 92px; color: #b7c1cf; }
.role { color: #ffd666; }
#acts { display: flex; flex-direction: column; gap: 6px; }
.button { background: #2b4a7a; border: 1px solid #4aa3ff; padding: 16px 8px; text-align: center; color: #eaf2ff; }
.button:hover { background: #38609c; }
.quiet { background: #232c3a; border: 1px solid #46536a; }
.quiet:hover { background: #31405a; }
.text { color: #b7c1cf; text-align: center; padding: 6px 2px; }
.code { color: #ffd666; text-align: center; height: 34px; }
.team { background: #141a23; padding: 6px; }
.t0 { color: #8cc4ff; }
.t1 { color: #ffb27d; }
#err { color: #ff8f86; text-align: center; }
#foot { color: #66717f; text-align: center; }`

func newHome(a *App) (*home, error) {
	doc, err := ui.NewDocument(homeMarkup, homeCSS)
	if err != nil {
		return nil, err
	}
	h := &home{a: a, doc: doc, session: load("session"), name: a.opt.Name, hero: a.opt.Hero, bots: a.opt.Bots,
		anyone: load("anyone") == "1"}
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
	for i, x := range a.set.Heroes {
		e := ui.New("div", "hero")
		e.Attrs = map[string]string{"data-hero": x.ID}
		e.Text = x.Name
		e.Paint = func(dst *ebiten.Image, r image.Rectangle) {
			box := e.Rect
			t := 0.6
			if h.hero == x.ID {
				t = math.Pi/2 + math.Sin(float64(a.ticks)/60)*0.9
			}
			a.models.show(dst, x.Model+"_us", float64(box.Min.X+box.Max.X)/2, float64(box.Min.Y)+72, t, 2.4)
			_ = i
		}
		doc.ByID("heroes").Append(e)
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

type button struct{ text, act, class string }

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
	h.doc.ByID("name").SetStyle("width", px(w-6-96))
	h.doc.ByID("sign").SetStyle("width", px(96))
	page.SetStyle("top", px(a.top+max(4, (a.h-a.top-a.bottom-540)/3)))
	// A low window, or a phone on its side: what can be done without goes.
	low := a.h-a.top-a.bottom < 670
	lowest := !h.pairs(a)
	show(h.doc.ByID("title"), !lowest)
	show(h.doc.ByID("about"), !low)
	show(h.doc.ByID("foot"), !lowest)
	acts := h.doc.ByID("acts")
	if lowest && h.last.Room == nil {
		acts.SetStyle("display", "grid")
		acts.SetStyle("grid-columns", "2")
	} else {
		acts.SetStyle("display", "flex")
	}
	for _, e := range h.doc.ByID("heroes").Children {
		e.SetStyle("width", px((w-12)/3))
		e.SetClass("on", e.Attr("data-hero") == h.hero)
	}
	h.doc.Update(a.w, a.h, a.in.mx, a.in.my)
	for _, p := range a.in.pointers {
		if p.down {
			p.use = h.doc.At(p.x, p.y)
		}
		e, ok := p.use.(*ui.Element)
		if !ok || e == nil || !p.up || h.doc.At(p.x, p.y) != e {
			continue
		}
		if x := e.Closest("data-hero"); x != nil {
			h.hero = x.Attr("data-hero")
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
	name, sign := h.name, "Sign in"
	if s.Account != "" {
		name, sign = s.Account, "Account"
	}
	h.doc.ByID("name").Text = name
	h.doc.ByID("sign").Text = sign
	h.doc.ByID("err").Text = h.err
	rank := ""
	if s.Rank != "" {
		rank = fmt.Sprintf("%s %d", s.Rank, s.Rating)
		if s.Change != 0 {
			rank += fmt.Sprintf(" (%+d)", s.Change)
		}
	}
	h.doc.ByID("rank").Text = rank
	h.doc.ByID("foot").Text = fmt.Sprintf("%d online", s.Online)

	about := h.doc.ByID("about")
	if about.Attr("data-for") != h.hero {
		about.Clear()
		about.Attrs = map[string]string{"data-for": h.hero}
		x := a.set.Heroes[a.set.Hero(h.hero)]
		r, t, b := ui.New("div", "role"), ui.New("div"), ui.New("div")
		r.Text = strings.ToUpper(x.Role[:1]) + x.Role[1:]
		t.Text = x.Text
		var names []string
		for _, y := range x.Abilities {
			names = append(names, y.Name)
		}
		b.Text = strings.Join(names, ", ")
		b.SetStyle("color", "#8b95a3")
		b.SetStyle("margin", "6px 0px 0px 0px")
		about.Append(r, t, b)
	}

	key, _ := json.Marshal([]any{s.State, s.Queued, s.Waited, s.Room, s.Reach, h.custom, h.anyone, h.conn != nil, a.snd.muted, h.pairs(a), a.away})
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
	buttons := func(bs ...button) {
		for _, b := range bs {
			x := ui.New("div", "button")
			x.SetClass(b.class, b.class != "")
			x.Attrs = map[string]string{"data-act": b.act}
			x.Text = b.text
			e.Append(x)
		}
	}
	// Two small ones side by side, where the page isn't in columns already.
	pair := func(l, r button) {
		if !h.pairs(a) {
			buttons(l, r)
			return
		}
		was := e
		e = ui.New("div", "pair")
		buttons(l, r)
		for _, x := range e.Children {
			x.SetStyle("width", px((min(a.w-20, 360)-6)/2))
		}
		was.Append(e)
		e = was
	}
	sound := button{"Sound: on", "sound", "quiet"}
	if a.snd.muted {
		sound.text = "Sound: off"
	}
	whom := button{"Any rank: off", "anyone", "quiet"}
	if h.anyone {
		whom.text = "Any rank: on"
	}
	switch {
	case h.conn == nil:
		text("text", "Connecting...")
	case s.State == "match" && a.away != "":
		text("text", "Your match goes on on another device.")
		buttons(button{"Play it here", "here", ""})
	case s.State == "match":
		text("text", "Joining the match...")
	case s.State == "queue":
		who := "Looking for players of any rank"
		if s.Reach > 0 {
			who = fmt.Sprintf("Looking for players rated %d to %d", max(0, s.Rating-s.Reach), s.Rating+s.Reach)
		}
		text("text", who)
		wait := fmt.Sprintf("%d in the queue. ", s.Queued)
		if s.BotsIn > 0 {
			wait += fmt.Sprintf("Bots fill in after %d:%02d", s.BotsIn/60, s.BotsIn%60)
		} else {
			wait += "Starting with bots"
		}
		text("text", wait)
		buttons(whom, button{"Stop looking", "leave", "quiet"})
	case s.Room != nil:
		h.buildRoom(e, text, buttons)
	case h.custom:
		buttons(button{"Create a room", "create", ""}, button{"Join with a code", "join", ""}, button{"Back", "custom", "quiet"})
		text("text", "To run games on your own computer, start the match program there with -host and join with the code it shows.")
	default:
		buttons(button{"Play 3v3", "queue", ""}, button{"Practice with bots", "bots", "quiet"}, button{"Custom game", "custom", "quiet"})
		pair(whom, sound)
	}
}

// pairs reports whether the page is high enough to have one column.
func (h *home) pairs(a *App) bool { return a.h-a.top-a.bottom >= 480 }

func (h *home) buildRoom(e *ui.Element, text func(class, t string), buttons func(...button)) {
	r := h.last.Room
	c := ui.New("div", "code")
	c.Paint = func(dst *ebiten.Image, b image.Rectangle) {
		label(dst, r.Code, float64(b.Min.X+b.Max.X)/2, float64(b.Min.Y)+4, 2, color.NRGBA{255, 214, 102, 255})
	}
	e.Append(c)
	if r.Host != "" {
		text("text", "Runs on "+r.Host+"'s computer")
	}
	leader := false
	for team := range 2 {
		box := ui.New("div", "team")
		n := 0
		for _, m := range r.Members {
			if m.Team != team {
				continue
			}
			n++
			x := ui.New("div", fmt.Sprintf("t%d", team))
			x.Text = m.Name
			if i := h.a.set.Hero(m.Hero); i >= 0 {
				x.Text += ", " + h.a.set.Heroes[i].Name
			}
			if m.Leader {
				x.Text += " (leader)"
			}
			leader = leader || m.Leader && m.You
			box.Append(x)
		}
		if n < h.a.set.Rules.TeamSize {
			x := ui.New("div")
			x.SetStyle("color", "#66717f")
			x.Text = fmt.Sprintf("+ %d bots", h.a.set.Rules.TeamSize-n)
			box.Append(x)
		}
		e.Append(box)
	}
	if leader {
		buttons(button{"Start", "start", ""})
	} else {
		text("text", "The leader starts the match.")
	}
	buttons(button{"Change team", "team", "quiet"}, button{"Leave the room", "leave", "quiet"})
}

func (h *home) draw(dst *ebiten.Image) {
	dst.Fill(color.RGBA{20, 25, 33, 255})
	h.doc.Draw(dst)
	h.doc.DrawTop(dst)
}
