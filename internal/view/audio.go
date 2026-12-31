package view

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
	"github.com/spocari/tracker"

	"gatepath/assets"
)

const sampleRate = 48000

// sounds plays the music and the effects, all of them tracker modules. The
// effects are rendered once, when first needed, and played from memory.
type sounds struct {
	ctx    *audio.Context
	music  *tracker.Player
	player interface{ SetVolume(float64) }
	clips  map[string][]byte
	live   []*audio.Player
	last   map[string]time.Time
	muted  bool
	heat   float64
	songs  map[string]songAt
	song   string // the one that plays,
	next   string // and the one that should
	fade   int    // ticks into going over to it
	open   int    // ticks until the music is let back in
}

// songAt is where a song is in music.it, as cmd/mkassets says.
type songAt struct {
	From int `json:"from"`
}

// stream turns a tracker player into the bytes the audio library reads.
type stream struct {
	p   *tracker.Player
	buf []float32
}

func (s *stream) Read(b []byte) (int, error) {
	n := len(b) / 8 * 2
	if n == 0 {
		return 0, nil
	}
	if cap(s.buf) < n {
		s.buf = make([]float32, n)
	}
	f := s.buf[:n]
	clear(f) // Render adds to what is there
	s.p.Render(f)
	for i, v := range f {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(v))
	}
	return 4 * n, nil
}

// Music channels, as cmd/mkassets lays them out.
var drums, low, tune = []int{0, 1, 2, 3, 4}, []int{5}, []int{10, 11, 12}

const musicVolume = 0.45

// Ticks that one song takes to fade before the next, and that the sound card
// may still have some of it.
const fadeTicks, lagTicks = 36, 10

func loadSounds() (*sounds, error) {
	s := &sounds{ctx: audio.NewContext(sampleRate), clips: map[string][]byte{}, last: map[string]time.Time{}}
	if err := s.loadMusic(); err != nil {
		return nil, err
	}
	p, err := s.ctx.NewPlayerF32(&stream{p: s.music})
	if err != nil {
		return nil, err
	}
	s.player = p
	p.SetBufferSize(120 * time.Millisecond)
	p.SetVolume(musicVolume)
	p.Play() // a browser holds it back until the first touch or key
	return s, nil
}

// loadMusic reads the songs and has the menu's ready.
func (s *sounds) loadMusic() error {
	b, err := assets.FS.ReadFile("music.json")
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, &s.songs); err != nil {
		return fmt.Errorf("music.json: %w", err)
	}
	if b, err = assets.FS.ReadFile("music.it"); err != nil {
		return err
	}
	all, err := tracker.Load(b)
	if err != nil {
		return err
	}
	s.music = tracker.NewPlayer(all, sampleRate)
	s.song, s.next = "menu", "menu"
	s.music.Jump(s.songs[s.song].From, tracker.Now)
	return nil
}

// songOf is the song of a map: its own, or for one that has none that of
// another like it.
func (s *sounds) songOf(id string, night bool) string {
	if _, ok := s.songs[id]; ok {
		return id
	}
	if night {
		return "moonhollow"
	}
	return "twinroads"
}

// turn has the music go over to a song, unless it plays already. How a match
// ended is told at once; else the last song fades first.
func (s *sounds) turn(song string) {
	if song == s.next {
		return
	}
	s.next = song
	if song == s.song { // changed its mind on the way out
		s.fade = 0
		s.open = 1
	} else if song == "victory" || song == "defeat" {
		s.fade = fadeTicks
	}
}

// update does a tick of what is under way with the music.
func (s *sounds) update() {
	switch {
	case s.song != s.next:
		if s.fade++; s.fade <= fadeTicks {
			s.volume(1 - float64(s.fade)/fadeTicks)
			return
		}
		s.volume(0)
		s.song, s.fade, s.open = s.next, 0, lagTicks
		s.heat = 0
		s.music.Jump(s.songs[s.song].From, tracker.Now)
		s.mix(0)
	case s.open > 0:
		if s.open--; s.open == 0 {
			s.volume(1)
		}
	}
}

func (s *sounds) volume(v float64) {
	if s.muted {
		v = 0
	}
	s.player.SetVolume(v * musicVolume)
}

// intensity brings drums and lead in as a fight heats up: 0 calm, 1 full.
func (s *sounds) intensity(x float64) {
	s.heat += (x - s.heat) * 0.05
	s.mix(0.5)
}

// mix sets how loud the parts of the music are. Only maps' songs hold
// anything back.
func (s *sounds) mix(secs float64) {
	h := s.heat
	switch s.song {
	case "menu", "lobby", "victory", "defeat":
		h = 1
	}
	set := func(chs []int, v float64) {
		for _, c := range chs {
			s.music.SetChannelVolume(c, max(0, min(1, v)), secs)
		}
	}
	set(drums, 0.4+h)
	set(low, 0.7+h)
	set(tune, 0.55+h)
}

func (s *sounds) mute(on bool) {
	s.muted = on
	if s.song == s.next && s.open == 0 {
		s.volume(1)
	} else if on {
		s.volume(0)
	}
}

func render(name string) []byte {
	b, err := assets.FS.ReadFile("sfx_" + name + ".it")
	if err != nil {
		return nil
	}
	song, err := tracker.Load(b)
	if err != nil {
		return nil
	}
	p := tracker.NewPlayer(song, sampleRate)
	p.SetLoop(false)
	var out []byte
	buf := make([]float32, 4096)
	quiet := 0
	for range 80 { // some seven seconds at most
		clear(buf)
		more := p.Render(buf)
		loud := false
		for _, v := range buf {
			loud = loud || math.Abs(float64(v)) > 1e-4
			out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
		}
		if loud {
			quiet = 0
		} else {
			quiet++
		}
		if !more || quiet > 6 {
			break
		}
	}
	return out
}

// play plays an effect. Many of one kind at once would only be noise, so
// each waits a moment before it plays again.
func (s *sounds) play(name string, volume float64) {
	if s.muted || volume < 0.03 || time.Since(s.last[name]) < 60*time.Millisecond {
		return
	}
	s.last[name] = time.Now()
	b, ok := s.clips[name]
	if !ok {
		b = render(strings.ToLower(name))
		s.clips[name] = b
	}
	if len(b) == 0 {
		return
	}
	keep := s.live[:0]
	for _, p := range s.live {
		if p.IsPlaying() {
			keep = append(keep, p)
		} else {
			_ = p.Close()
		}
	}
	s.live = keep
	if len(s.live) > 20 {
		return
	}
	p := s.ctx.NewPlayerF32FromBytes(b)
	p.SetVolume(min(1, volume))
	p.Play()
	s.live = append(s.live, p)
}
