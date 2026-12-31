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
		{"mount", sweep("hoof", "sine", 0.11, 260, 110, 22, 0.35), []int{0, 5, x, 0, 5, x, 2, 7}, 46},
		{"laugh", sweep("ha", "tri", 0.13, 560, 380, 12, 0.12), []int{4, x, 2, x, 0, x, -2, x, -3}, 44},
		{"bye", sweep("bye", "tri", 0.22, 620, 480, 8, 0.05), []int{5, x, x, 0}, 44},
		{"yawn", sweep("yawn", "tri", 0.9, 420, 170, 2.5, 0.08), []int{0}, 46},
		{"tears", sweep("sob", "tri", 0.34, 560, 400, 5, 0.05), []int{0, x, x, x, -3}, 42},
		{"dare", sweep("hey", "saw", 0.16, 190, 330, 9, 0.1), []int{0, x, x, 3}, 40},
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
	}
}
