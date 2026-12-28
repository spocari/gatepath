package view

import (
	"encoding/binary"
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
	player *audio.Player
	clips  map[string][]byte
	live   []*audio.Player
	last   map[string]time.Time
	muted  bool
	heat   float64
	match  bool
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
var drums, low, tune = []int{0, 1, 2}, []int{3}, []int{8}

func loadSounds() (*sounds, error) {
	s := &sounds{ctx: audio.NewContext(sampleRate), clips: map[string][]byte{}, last: map[string]time.Time{}}
	b, err := assets.FS.ReadFile("music.it")
	if err != nil {
		return nil, err
	}
	song, err := tracker.Load(b)
	if err != nil {
		return nil, err
	}
	s.music = tracker.NewPlayer(song, sampleRate)
	if s.player, err = s.ctx.NewPlayerF32(&stream{p: s.music}); err != nil {
		return nil, err
	}
	s.player.SetBufferSize(120 * time.Millisecond)
	s.player.SetVolume(0.45)
	s.player.Play() // a browser holds it back until the first touch or key
	return s, nil
}

// scene picks the menu's music or the match's.
func (s *sounds) scene(match bool) {
	if s.match == match {
		return
	}
	s.match = match
	to := 0
	if match {
		to = 4
	}
	s.music.Jump(to, tracker.AtPattern)
	s.intensity(0)
}

// intensity brings drums and lead in as a fight heats up: 0 calm, 1 full.
func (s *sounds) intensity(x float64) {
	s.heat += (x - s.heat) * 0.05
	h := s.heat
	if !s.match {
		h = 1
	}
	set := func(chs []int, v float64) {
		for _, c := range chs {
			s.music.SetChannelVolume(c, max(0, min(1, v)), 0.5)
		}
	}
	set(drums, 0.25+h)
	set(low, 0.6+h)
	set(tune, 0.35+h)
}

func (s *sounds) mute(on bool) {
	s.muted = on
	if on {
		s.player.SetVolume(0)
	} else {
		s.player.SetVolume(0.45)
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
