package main

import (
	"math"
	"math/rand/v2"

	"github.com/spocari/tracker"
)

const rate = 22050

// tone is one of the simple waves everything is made of.
func tone(shape string, phase float64) float64 {
	phase -= math.Floor(phase)
	switch shape {
	case "saw":
		return 2*phase - 1
	case "square":
		if phase < 0.5 {
			return 0.7
		}
		return -0.7
	case "tri":
		return 1 - 4*math.Abs(phase-0.5)
	}
	return math.Sin(2 * math.Pi * phase)
}

// smp is a sample of so many seconds, f giving the wave at each time.
func smp(name string, seconds float64, f func(t float64, r *rand.Rand) float64) *tracker.Sample {
	r := rand.New(rand.NewPCG(1, uint64(len(name))))
	d := make([]float32, int(seconds*rate))
	for i := range d {
		d[i] = float32(max(-1, min(1, f(float64(i)/rate, r))))
	}
	// End in silence, so nothing clicks.
	for i := range min(200, len(d)) {
		d[len(d)-1-i] *= float32(i) / 200
	}
	return &tracker.Sample{Name: name, Data: d, C5: rate, Volume: 64, GlobalVolume: 64}
}

// voice is a note that rings out, tuned so that C-5 plays middle C.
func voice(name, shape string, seconds, attack, decay float64, detune ...float64) *tracker.Sample {
	const c = 261.626
	return smp(name, seconds, func(t float64, _ *rand.Rand) float64 {
		v := tone(shape, c*t)
		for _, d := range detune {
			v += tone(shape, c*t*d)
		}
		v /= float64(1 + len(detune))
		return v * min(1, t/attack) * math.Exp(-t*decay)
	})
}

func newSong(title string, channels, speed, tempo int, ss ...*tracker.Sample) *tracker.Song {
	s := &tracker.Song{Title: title, Format: tracker.FormatIT, Channels: channels, Samples: ss, Speed: speed, Tempo: tempo,
		GlobalVolume: 128, MixVolume: 64, Linear: true, PanSeparation: 128}
	for i := range s.ChannelPan {
		s.ChannelPan[i], s.ChannelVolume[i] = 32, 64
	}
	return s
}

// Channels of the music. The client fades drums, bass and lead with how
// much is going on (view/audio.go), so keep the order.
const (
	mKick = iota
	mSnare
	mHat
	mBass
	mPadA
	mPadB
	mPadC
	mArp
	mLead
	mChannels
)

// music is one song: a calm part that loops in the menu (orders 0 to 3) and
// the match's (from order 4 on).
func music() ([]byte, error) {
	kick := smp("kick", 0.35, func(t float64, _ *rand.Rand) float64 {
		return math.Sin(2*math.Pi*(45*t+18*(1-math.Exp(-t*28)))) * math.Exp(-t*11)
	})
	snare := smp("snare", 0.25, func(t float64, r *rand.Rand) float64 {
		return ((r.Float64()*2-1)*0.7 + 0.4*math.Sin(2*math.Pi*190*t)) * math.Exp(-t*19)
	})
	hat := smp("hat", 0.08, func(t float64, r *rand.Rand) float64 { return (r.Float64()*2 - 1) * 0.6 * math.Exp(-t*60) })
	bass := voice("bass", "tri", 0.9, 0.004, 3, 0.5)
	pad := voice("pad", "saw", 3.2, 0.35, 0.55, 1.004, 0.996)
	pluck := voice("pluck", "square", 0.5, 0.003, 9)
	lead := voice("lead", "tri", 1.3, 0.02, 2, 1.003)
	s := newSong("Gatepath", mChannels, 6, 112, kick, snare, hat, bass, pad, pluck, lead)
	s.MixVolume = 52
	for ch, p := range map[int]int{mHat: 40, mPadA: 14, mPadB: 32, mPadC: 50, mArp: 44, mLead: 26} {
		s.ChannelPan[ch] = p
	}

	const c5 = 61 // C-5, counted from 1
	// Two progressions in D minor, a chord a bar.
	type chord [3]int
	dm, bf, fj, cj, gm, am := chord{2, 5, 9}, chord{-2, 2, 5}, chord{5, 9, 12}, chord{0, 4, 7}, chord{-5, -2, 2}, chord{-3, 0, 4}
	calm, march := []chord{dm, bf, fj, cj}, []chord{dm, gm, bf, am}
	// Lead lines, a note every other row, 99 a rest.
	const x = 99
	lines := [][]int{
		{14, x, 12, 14, 17, x, 14, x, 10, x, 9, 10, 14, x, x, x, 12, x, 9, 12, 17, x, 16, x, 16, x, 12, x, 7, x, x, x},
		{21, x, 17, 14, 21, x, 19, 17, 19, x, 14, 10, 19, x, 17, x, 17, x, 14, 10, 17, x, 14, x, 16, x, 12, 9, 16, x, x, x},
	}
	pattern := func(ch []chord, drums, low, arp bool, line []int) int {
		p := tracker.Pattern{Rows: 64, Cells: make([]tracker.Cell, 64*mChannels)}
		put := func(r, c, sample, note, vol int) {
			*p.At(r, c, mChannels) = tracker.Cell{Note: uint8(note), Instrument: uint8(sample), Vol: tracker.VolSet, VolParam: uint8(vol)}
		}
		for bar, c := range ch {
			at := bar * 16
			for i, n := range c {
				put(at, mPadA+i, 5, c5+n, 22)
			}
			if low {
				for _, r := range []int{0, 3, 6, 10, 12} {
					n := c[0]
					if r == 10 {
						n = c[2] - 12
					}
					put(at+r, mBass, 4, c5-24+n, 46)
				}
			}
			if arp {
				for i := range 8 {
					n := c[i%3]
					if i >= 5 {
						n += 12
					}
					put(at+i*2, mArp, 6, c5+n, 16+i%2*5)
				}
			}
			if drums {
				for _, r := range []int{0, 7, 8} {
					put(at+r, mKick, 1, c5, 58)
				}
				put(at+4, mSnare, 2, c5, 40)
				put(at+12, mSnare, 2, c5, 44)
				for r := 0; r < 16; r += 2 {
					put(at+r, mHat, 3, c5, 14+r%4*5)
				}
				if bar == 3 {
					put(at+14, mSnare, 2, c5+3, 30)
					put(at+15, mSnare, 2, c5+5, 36)
				}
			}
		}
		for i, n := range line {
			if n != x {
				put(i*2, mLead, 7, c5+n, 30)
			}
		}
		s.Patterns = append(s.Patterns, p)
		return len(s.Patterns) - 1
	}
	quiet := pattern(calm, false, false, true, nil)
	tune := pattern(calm, false, true, true, lines[0])
	a := pattern(calm, true, true, true, nil)
	b := pattern(calm, true, true, true, lines[0])
	c := pattern(march, true, true, true, nil)
	d := pattern(march, true, true, true, lines[1])
	s.Orders = []int{quiet, tune, quiet, tune, a, b, c, d, a, b, c, d, quiet}
	// The menu goes round its own part, the match round the rest.
	jump := func(p, to int) {
		cell := s.Patterns[p].At(63, mHat, mChannels)
		cell.Effect, cell.Param = tracker.FxJump, uint8(to)
	}
	last := pattern(calm, false, false, true, nil)
	s.Orders[3] = pattern(calm, false, true, true, lines[0])
	jump(s.Orders[3], 0)
	s.Orders[12] = last
	jump(last, 4)
	return tracker.WriteIT(s)
}

// sound is one effect, a song of a single short pattern.
type sound struct {
	name  string
	sm    *tracker.Sample
	notes []int // semitones from C-5, one a row of 1/25 s
	vol   int
}

func (s sound) module() ([]byte, error) {
	g := newSong(s.name, 2, 2, 125, s.sm)
	g.MixVolume = 96
	rows := max(32, len(s.notes))
	p := tracker.Pattern{Rows: rows, Cells: make([]tracker.Cell, rows*2)}
	ch := 0
	for i, n := range s.notes {
		if n == 99 {
			continue
		}
		*p.At(i, ch, 2) = tracker.Cell{Note: uint8(61 + n), Instrument: 1, Vol: tracker.VolSet, VolParam: uint8(s.vol)}
		ch ^= 1
	}
	g.Patterns, g.Orders = []tracker.Pattern{p}, []int{0}
	return tracker.WriteIT(g)
}

func sounds() []sound {
	const x = 99
	// sweep goes from one pitch to another.
	sweep := func(name, shape string, secs, from, to, decay, noise float64) *tracker.Sample {
		ph := 0.0
		return smp(name, secs, func(t float64, r *rand.Rand) float64 {
			ph += (from + (to-from)*t/secs) / rate
			return (tone(shape, ph)*(1-noise) + (r.Float64()*2-1)*noise) * math.Exp(-t*decay)
		})
	}
	bell := voice("bell", "sine", 0.9, 0.002, 5, 2.01, 3.98)
	return []sound{
		{"swing", sweep("swing", "sine", 0.14, 900, 300, 16, 0.8), []int{0}, 28},
		{"shot", sweep("shot", "tri", 0.16, 1100, 420, 18, 0.25), []int{0}, 34},
		{"tower", sweep("tower", "square", 0.3, 520, 160, 10, 0.2), []int{0}, 40},
		{"hit", sweep("hit", "square", 0.12, 240, 90, 26, 0.45), []int{0}, 40},
		{"cast", sweep("cast", "tri", 0.3, 320, 900, 8, 0.15), []int{0}, 40},
		{"dash", sweep("dash", "sine", 0.32, 300, 1200, 8, 0.7), []int{0}, 40},
		{"blast", sweep("blast", "saw", 0.5, 170, 40, 7, 0.55), []int{0}, 50},
		{"heal", bell, []int{0, x, 4, x, 7, x, 12}, 30},
		{"ult", bell, []int{-12, x, -5, x, 0, x, 7, x, 12, x, 19}, 46},
		{"level", bell, []int{0, x, 5, x, 9, x, 12, x, 17}, 40},
		{"quest", bell, []int{7, x, 7, x, 14, x, x, 19}, 40},
		{"kill", bell, []int{-5, x, 0, x, 3, x, x, 7}, 50},
		{"death", sweep("fall", "tri", 0.9, 420, 90, 3, 0.1), []int{0}, 52},
		{"fall", sweep("crash", "saw", 1.2, 110, 30, 3, 0.7), []int{0, x, x, -5}, 60},
		{"gate", sweep("chain", "square", 0.7, 90, 150, 3, 0.5), []int{0, x, 1, x, 0, x, 1, x, 0}, 44},
		{"click", sweep("click", "sine", 0.05, 900, 700, 40, 0.1), []int{0}, 34},
		{"no", sweep("no", "square", 0.12, 170, 150, 14, 0), []int{0, x, x, -2}, 26},
		{"ping", bell, []int{12, x, 19}, 44},
		{"alarm", bell, []int{12, x, 9, x, 12, x, 9}, 44},
		{"win", bell, []int{0, x, x, 4, x, x, 7, x, x, 12, x, x, 16, x, x, 19, x, x, 24}, 54},
		{"lose", bell, []int{0, x, x, x, -2, x, x, x, -4, x, x, x, -5, x, x, x, -12}, 54},
	}
}
