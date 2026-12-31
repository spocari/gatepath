package view

import (
	"testing"

	"gatepath/internal/mapfile"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/maps"
)

type knob float64

func (k *knob) SetVolume(v float64) { *k = knob(v) }

func quiet(t *testing.T) (*sounds, *knob) {
	k := new(knob)
	s := &sounds{player: k}
	if err := s.loadMusic(); err != nil {
		t.Fatal(err)
	}
	return s, k
}

func TestSongOf(t *testing.T) {
	s, _ := quiet(t)
	for _, song := range []string{"menu", "lobby", "victory", "defeat"} {
		if _, ok := s.songs[song]; !ok {
			t.Errorf("no song for %s", song)
		}
	}
	dirs, err := maps.FS.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if d.IsDir() && s.songOf(d.Name(), false) != d.Name() {
			t.Errorf("%s has no song of its own", d.Name())
		}
	}
	for night, want := range map[bool]string{false: "twinroads", true: "moonhollow"} {
		if got := s.songOf("somebody's own", night); got != want || s.songs[got] == (songAt{}) {
			t.Errorf("another map, night %v: %s, not %s", night, got, want)
		}
	}
}

func TestSongNow(t *testing.T) {
	s, _ := quiet(t)
	a := &App{snd: s, home: &home{}}
	for state, want := range map[string]string{"": "menu", "idle": "menu", "queue": "lobby", "room": "lobby", "pick": "lobby", "match": "menu"} {
		a.home.last.State = state
		if got := a.song(); got != want {
			t.Errorf("%q: %s, not %s", state, got, want)
		}
	}
	a.home.last.State, a.ticket.Match = "match", "m"
	if got := a.song(); got != "lobby" {
		t.Errorf("on the way in: %s", got)
	}
	s.next, a.home.last = "lobby", proto.LobbyStatus{}
	if got := a.song(); got != "lobby" {
		t.Errorf("the lobby gone for a moment: %s", got)
	}
	c := &netclient.Client{Team: 1, Welcome: &proto.Welcome{Map: &mapfile.Map{ID: "highmoor"}}}
	a.match = &matchScene{a: a, c: c}
	for over, want := range map[int]string{-1: "highmoor", 1: "victory", 0: "defeat"} {
		a.match.over = over
		if got := a.song(); got != want {
			t.Errorf("over %d: %s, not %s", over, got, want)
		}
	}
}

// One song goes over to the next, and stays silent when muted.
func TestTurn(t *testing.T) {
	s, k := quiet(t)
	buf := make([]float32, 2048)
	run := func(ticks int) {
		for range ticks {
			s.update()
		}
		clear(buf)
		s.music.Render(buf)
	}
	at := func(song string, v knob) {
		t.Helper()
		if order, _ := s.music.Position(); s.song != song || order != s.songs[song].From || *k != v {
			t.Errorf("%s at order %d, volume %g; not %s at %d, %g", s.song, order, *k, song, s.songs[song].From, v)
		}
	}
	s.turn("lobby")
	run(fadeTicks / 2)
	if s.song != "menu" || *k <= 0 || *k >= musicVolume {
		t.Errorf("halfway out: %s, volume %g", s.song, *k)
	}
	s.turn("menu") // changed its mind
	run(2)
	at("menu", musicVolume)
	s.turn("lobby")
	run(fadeTicks + lagTicks + 1)
	at("lobby", musicVolume)
	s.turn("victory")
	run(1)
	at("victory", 0)
	run(lagTicks)
	at("victory", musicVolume)
	s.mute(true)
	s.turn("menu")
	run(fadeTicks + lagTicks + 1)
	at("menu", 0)
	s.mute(false)
	at("menu", musicVolume)
}
