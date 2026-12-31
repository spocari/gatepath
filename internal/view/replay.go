package view

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"github.com/spocari/ui"

	"gatepath/internal/data"
	"gatepath/internal/nav"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/replay"
	"gatepath/internal/sim"
)

// Every match is recorded while it is played. A replay is the match scene
// with a film instead of a server: the camera is free, and in place of the
// controls there is a bar to stop, hurry and go elsewhere.

// taping is the recording of the match played last, or being played.
type taping struct {
	rec   *replay.Recorder
	match string // its id
	name  string // for a file
	saved bool
}

// tape has a match just joined recorded. After a lost connection the
// recording goes on.
func (a *App) tape(c *netclient.Client) {
	if a.last.rec == nil || a.last.match != a.ticket.Match {
		a.last = taping{rec: replay.NewRecorder(c.Raw()), match: a.ticket.Match,
			name: "gatepath-" + fileName(c.Welcome.Map.Name) + time.Now().Format("-2006-01-02-1504") + replay.Extension}
	}
	a.last.saved = false
	c.Record(a.last.rec)
}

// fileName makes a map's name, which may be anything, fit for a file's.
func fileName(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			return r
		case r >= 'A' && r <= 'Z':
			return r + 'a' - 'A'
		}
		return -1
	}, s)
	if s == "" {
		return "match"
	}
	return s[:min(len(s), 24)]
}

func (a *App) saveReplay() {
	if a.last.rec == nil {
		return
	}
	if err := a.dev.SaveFile(a.last.name, a.last.rec.Bytes()); err != nil {
		a.home.err, a.home.errFor = "Can't save it: "+err.Error(), 60*6
		a.snd.play("no", 0.6)
		return
	}
	a.last.saved = true
}

// watch opens a replay from a file's bytes. It may be called from any
// goroutine; Update shows it once it is read.
func (a *App) watch(b []byte, err error) {
	go func() {
		j := joined{err: err}
		if err == nil {
			var t *replay.Tape
			if t, j.err = replay.Load(b); j.err == nil {
				j.c, j.err = netclient.Watch(t)
			}
		}
		select {
		case a.films <- j:
		default: // another is on its way
		}
	}()
}

// busy says whether the lobby has something for the player that comes before
// watching replays.
func (a *App) busy() bool { return a.home.last.Pick != nil || a.ticket.Match != "" }

// screening looks after replays: files dropped on the window, those that have
// been read, and leaving one when a match is found.
func (a *App) screening() {
	if d := ebiten.DroppedFiles(); d != nil {
		go func() { a.watch(dropped(d)) }() // a browser reads it only while the game goes on
	}
	if a.match != nil && a.match.film != nil && a.busy() {
		a.match.shut()
	}
	select {
	case j := <-a.films:
		switch {
		case a.busy() || a.match != nil && a.match.film == nil:
		case j.err != nil:
			a.home.err, a.home.errFor = j.err.Error(), 60*6
			a.snd.play("no", 0.6)
		default:
			a.show(j.c)
		}
	default:
	}
}

func dropped(d fs.FS) ([]byte, error) {
	es, err := fs.ReadDir(d, ".")
	if err != nil || len(es) == 0 {
		return nil, replay.ErrNone
	}
	f, err := d.Open(es[0].Name())
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return readReplay(f)
}

// readReplay reads no more of a file than a replay can be long.
func readReplay(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, replay.MaxFile+1))
	if err == nil && len(b) > replay.MaxFile {
		return nil, replay.ErrNone
	}
	return b, err
}

// show puts a replay on the screen.
func (a *App) show(c *netclient.Client) {
	m := newMatch(a, c)
	m.film = newFilm(c)
	a.match = m
	a.home.err = ""
	a.in.cancel()
	m.update()
}

// speeds a replay can run at, in turn.
var speeds = []float64{1, 2, 4, 8, 0.5}

// film is how a replay is being watched.
type film struct {
	speed  int // in speeds
	paused bool
	part   float64  // of the next tick, that has gone by
	tied   bool     // the camera is with the player's hero
	scrub  *pointer // on the bar
	deaths []fall
	ends   float64 // the tick the match was won at, 0 if that isn't in it
	winner int
}

// fall is a hero's death, marked on the bar.
type fall struct {
	tick float64
	own  bool // of the player's team
}

func newFilm(c *netclient.Client) *film {
	f := &film{tied: true, winner: -1}
	teams := map[uint16]int{}
	for _, s := range c.Welcome.Seats {
		teams[s.Unit] = s.Team
	}
	c.Scan(func(tick uint32, e *proto.Event) {
		switch sim.EventKind(e.Kind) {
		case sim.EvDeath:
			if t, ok := teams[e.Unit]; ok && len(f.deaths) < 1000 {
				f.deaths = append(f.deaths, fall{float64(tick), t == c.Team})
			}
		case sim.EvEnd:
			f.ends, f.winner = float64(tick), int(e.Arg)
		}
	})
	return f
}

// pace is how fast time goes, 1 in a match.
func (m *matchScene) pace() float64 {
	switch {
	case m.film == nil:
		return 1
	case m.film.paused:
		return 0
	}
	return speeds[m.film.speed]
}

// roll does the ticks of a replay that are due.
func (m *matchScene) roll() {
	f := m.film
	for f.part += m.pace() / 2; f.part >= 1; f.part-- { // 60 updates to 30 ticks
		m.tick()
	}
	m.c.Between(f.part)
}

// jump goes to a tick of the replay.
func (m *matchScene) jump(to float64) {
	m.c.Seek(to)
	m.fx, m.said, m.feed, m.marks, m.nods = effects{}, nil, nil, nil, nil
	m.hauls, m.jeers = map[uint16]haul{}, map[uint16]jeer{}
	m.shake, m.film.part = 0, 0
	m.over, m.overFor, m.gunAt = -1, 0, nav.Vec{}
	if at, _, _ := m.c.Place(); m.film.ends > 0 && at-m.c.Late() >= m.film.ends {
		m.over = m.film.winner
	}
	m.units = m.c.Units()
	m.lightUp()
}

// skip goes some seconds on or back.
func (m *matchScene) skip(seconds float64) {
	at, _, _ := m.c.Place()
	m.jump(at + seconds*float64(m.c.Set.Rules.TickRate))
}

// direct is control for a replay.
func (m *matchScene) direct() {
	f, in := m.film, &m.a.in
	for _, p := range in.pointers {
		if p.down && p.use == nil && !m.hud.press(p) {
			p.use = m
		}
	}
	m.hud.held()
	if m.over >= 0 && f.paused {
		m.overFor++ // the scores come up all the same
	}
	m.order, m.aim, m.stick, m.attack = nav.Order{}, nil, nil, nil
	at, from, to := m.c.Place()
	if s := f.scrub; s != nil {
		r := m.hud.trackLine()
		if x := from + (to-from)*max(0, min(1, float64(s.x-r.Min.X)/float64(max(1, r.Dx())))); int(x) != int(at) && (s.down || s.x != s.x0) {
			m.jump(x)
			s.x0 = s.x // where it was seen last
		}
		if s.up {
			f.scrub = nil
		}
	}
	switch {
	case key(ebiten.KeySpace):
		m.pause()
	case key(ebiten.KeyArrowLeft):
		m.skip(-10)
	case key(ebiten.KeyArrowRight):
		m.skip(10)
	case key(ebiten.KeyArrowUp):
		m.faster()
	}
	// The camera goes with the hero until somebody moves it.
	r := &m.roam
	r.on = true
	if f.tied {
		me := m.c.MeDrawn()
		r.to = &me
	}
	m.lookAbout()
	if r.to == nil || m.peek != nil {
		f.tied = false
	}
}

func (m *matchScene) pause() {
	f := m.film
	if at, from, to := m.c.Place(); at >= to { // at the end: once more
		m.jump(from)
		f.paused = false
		return
	}
	f.paused = !f.paused
}

func (m *matchScene) faster() { m.film.speed = (m.film.speed + 1) % len(speeds) }

const filmCSS = `
#film { position: absolute; left: 50%; translate: -50% 0px; display: flex; gap: 4px; }
#film .act { width: 40px; height: 40px; }
#ftrack { height: 40px; background: #10141ce6; border: 1px solid #46536a; }`

const filmMarkup = `
<div id="film">
	<div id="fplay" class="act main" data-act="fplay" data-hint="Stop and go on (space)"></div>
	<div id="fspeed" class="act" data-act="fspeed" data-hint="Speed"></div>
	<div id="ftrack" data-act="ftrack"></div>
	<div id="ftie" class="act" data-act="ftie" data-hint="Go with the hero"></div>
	<div id="fleave" class="act" data-act="leave" data-hint="Leave the replay"></div>
</div>`

const filmHigh = 46 // of the screen that the bar takes

func (h *hud) newFilmBar() {
	a := h.m.a
	h.doc.ByID("fplay").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		name := "pause"
		if at, _, to := h.m.c.Place(); h.m.film.paused || at >= to {
			name = "go"
		}
		a.painted(name, 1, nil)(dst, r)
	}
	h.doc.ByID("fspeed").Paint = func(dst *ebiten.Image, r image.Rectangle) {
		a.icons.signs(dst, []sign{{text: fmt.Sprintf("%gx", speeds[h.m.film.speed])}}, float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2, 1, 0)
	}
	h.doc.ByID("ftrack").Paint = h.paintTrack
	h.doc.ByID("ftie").Paint = a.painted("person", 1, nil)
	h.doc.ByID("fleave").Paint = a.painted("door", 1, nil)
}

// layFilmBar puts the bar at the bottom of a replay and takes away what is
// for playing.
func (h *hud) layFilmBar() {
	a, on := h.m.a, h.m.film != nil
	e := h.doc.ByID("film")
	showFlex(e, on)
	for _, id := range []string{"ping", "recall", "mount", "taunt", "net"} {
		show(h.doc.ByID(id), !on)
	}
	if !on {
		return
	}
	w := min(a.w-12, 700)
	e.SetStyle("width", px(w))
	e.SetStyle("top", px(a.h-a.bottom-filmHigh+2))
	h.doc.ByID("ftrack").SetStyle("width", px(w-4*44))
	h.doc.ByID("ftie").SetClass("main", h.m.film.tied)
}

// trackLine is where on the screen the line is that stands for the match.
func (h *hud) trackLine() image.Rectangle {
	r := h.doc.ByID("ftrack").Rect
	return image.Rect(r.Min.X+10, r.Max.Y-14, r.Max.X-10, r.Max.Y-8)
}

func (h *hud) paintTrack(dst *ebiten.Image, r image.Rectangle) {
	c, f := h.m.c, h.m.film
	at, from, to := c.Place()
	l := h.trackLine()
	x := func(t float64) float32 {
		return float32(l.Min.X) + float32(l.Dx())*float32(max(0, min(1, (t-from)/max(1, to-from))))
	}
	top, high := float32(l.Min.Y), float32(l.Dy())
	vector.FillRect(dst, float32(l.Min.X), top, float32(l.Dx()), high, color.RGBA{57, 66, 79, 255}, false)
	vector.FillRect(dst, float32(l.Min.X), top, x(at)-float32(l.Min.X), high, usCol, false)
	for _, d := range f.deaths {
		col := themCol
		if d.own {
			col = usCol
		}
		vector.FillRect(dst, x(d.tick)-1, top-4, 2, 4, col, false)
	}
	vector.FillRect(dst, x(at)-2, top-3, 4, high+6, color.RGBA{255, 246, 220, 255}, false)
	label(dst, clockAt(&c.Set.Rules, at)+" / "+clockAt(&c.Set.Rules, to), float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y)+4, 1, color.NRGBA{255, 246, 220, 255})
}

// clockAt is the match's clock at a tick, which stands still in the warm-up.
func clockAt(r *data.Rules, tick float64) string {
	s := int(max(0, tick/float64(max(1, r.TickRate))-r.WarmUp))
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// buildFilms is the page of replays.
func (h *home) buildFilms(row func(...button)) {
	row(button{"open", "open", "main", "Open a replay"})
	if a := h.a; a.last.rec != nil {
		save := button{"save", "save", "", "Save your last match"}
		if a.last.saved {
			save.icon, save.class, save.hint = "check", "done", "Saved"
		}
		row(button{"go", "watch", "", "Watch your last match"}, save)
	}
	row(button{"back", "films", "", "Back"})
}

// filmsOpen says whether that page is showing: it needs no lobby, but gives way
// to anything the lobby has going on.
func (h *home) filmsOpen() bool {
	s := &h.last
	return h.films && s.Pick == nil && s.Room == nil && (s.State == "" || s.State == "idle")
}

func (h *home) filmed(what string) bool {
	a := h.a
	switch what {
	case "films":
		h.films = !h.films
	case "open":
		a.in.cancel()
		a.dev.OpenFile(a.watch)
	case "watch":
		if a.last.rec != nil {
			a.watch(a.last.rec.Bytes(), nil)
		}
	case "save":
		a.saveReplay()
	default:
		return false
	}
	return true
}

// endButtons are under the scores once a match is over.
func (h *hud) endButtons(e *ui.Element, w int) {
	a := h.m.a
	if h.m.film != nil {
		return // the bar has the door
	}
	if a.last.rec == nil {
		e.Append(a.button("check", "leave", "main", "Continue", w))
		return
	}
	save := a.button("save", "save", "", "Save a replay", (w-6)/2)
	if a.last.saved {
		save = a.button("check", "save", "done", "Saved", (w-6)/2)
	}
	row := ui.New("div", "pair")
	row.Append(save, a.button("check", "leave", "main", "Continue", (w-6)/2))
	e.Append(row)
}
