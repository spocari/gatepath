package main

import (
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"strings"

	"github.com/spocari/tracker"
)

// All songs are in one module, one after the other, so that they share their
// instruments. music.json says where each begins; from there it goes round for
// as long as it is left to.

// Channels of the music. The client fades drums, bass and tune with how much
// is going on (view/audio.go), so keep the order.
const (
	mKick = iota
	mSnare
	mHat
	mDrum // big ones, tuned
	mCrash
	mBass
	mPadA
	mPadB
	mPadC
	mArp
	mLead
	mUnder // follows the lead below it
	mEcho  // and after it
	mChannels
)

// Instruments, numbered from 1 as cells do.
const (
	iKick = iota + 1
	iSnare
	iHat
	iTimpani
	iCrash
	iBass
	iStrings
	iSpiccato // short strings
	iHarp
	iBell
	iHorn
	iFlute
	iChoir
)

// held is a note that sounds for as long as it is held: a beginning, then a
// second that goes round without a seam, since every wave in it fits a whole
// number of times. Several voices a little apart make a section of players.
func held(name string, attack float64, voices []float64, part func(n int) float64) *tracker.Sample {
	const c, begin = 262, 0.4
	r := rand.New(rand.NewPCG(7, uint64(len(name))))
	n := int((begin + 1) * rate)
	d := make([]float64, n)
	for _, v := range voices {
		for h := 1; float64(h)*(c+v) < rate*0.45; h++ {
			a := part(h)
			if a < 0.002 {
				continue
			}
			ph := r.Float64()
			// Higher ones come in later, as when breath or bow takes hold.
			in := attack * (0.5 + 0.12*float64(h))
			for i := range d {
				t := float64(i) / rate
				d[i] += a * math.Sin(2*math.Pi*(float64(h)*(c+v)*t+ph)) * min(1, t/min(in, begin))
			}
		}
	}
	s := &tracker.Sample{Name: name, Data: level(d), C5: rate * 261.626 / c, Volume: 64, GlobalVolume: 64,
		Loop: tracker.LoopForward, LoopStart: n - rate, LoopEnd: n}
	return s
}

// struck is a note that dies away by itself, the higher parts sooner.
func struck(name string, seconds, decay, more float64, parts [][2]float64) *tracker.Sample {
	const c = 261.626
	d := make([]float64, int(seconds*rate))
	for i := range d {
		t := float64(i) / rate
		for _, p := range parts {
			d[i] += p[1] * math.Sin(2*math.Pi*c*p[0]*t) * math.Exp(-t*(decay+more*p[0]))
		}
		d[i] *= min(1, t/0.002) * min(1, (seconds-t)/0.03)
	}
	return &tracker.Sample{Name: name, Data: level(d), C5: rate, Volume: 64, GlobalVolume: 64}
}

func level(d []float64) []float32 {
	most := 0.0
	for _, v := range d {
		most = max(most, math.Abs(v))
	}
	out := make([]float32, len(d))
	for i, v := range d {
		out[i] = float32(0.9 * v / most)
	}
	return out
}

func overtones(n int, f func(n float64) float64) (out [][2]float64) {
	for i := 1; i <= n; i++ {
		out = append(out, [2]float64{float64(i), f(float64(i))})
	}
	return out
}

func orchestra() (ss []*tracker.Sample, is []*tracker.Instrument) {
	add := func(s *tracker.Sample, release int, vibrato tracker.AutoVibrato) {
		s.Vibrato = vibrato
		ss = append(ss, s)
		in := &tracker.Instrument{Name: s.Name, GlobalVolume: 128, Cutoff: -1, Resonance: -1, NNA: tracker.NNAOff, Fadeout: 0.02,
			VolumeEnv: tracker.Envelope{On: true, Sustain: true, Points: []tracker.EnvPoint{{Tick: 0, Value: 64}, {Tick: release / 3, Value: 24}, {Tick: release, Value: 0}}}}
		for n := range in.Map {
			in.Map[n].Sample, in.Map[n].Note = uint8(len(ss)), uint8(n)
		}
		is = append(is, in)
	}
	still := tracker.AutoVibrato{}
	add(smp("kick", 0.4, func(t float64, _ *rand.Rand) float64 {
		return math.Sin(2*math.Pi*(46*t+2.2*(1-math.Exp(-t*26)))) * math.Exp(-t*9)
	}), 40, still)
	add(smp("snare", 0.28, func(t float64, r *rand.Rand) float64 {
		return ((r.Float64()*2-1)*0.7 + 0.35*math.Sin(2*math.Pi*185*t)) * math.Exp(-t*17)
	}), 40, still)
	was := 0.0
	add(smp("hat", 0.09, func(t float64, r *rand.Rand) float64 {
		n := r.Float64()*2 - 1
		v := (n - was) * 0.9 // only the high part of the noise
		was = n
		return v * math.Exp(-t*52)
	}), 20, still)
	// Two octaves lower than written.
	add(struck("timpani", 1.3, 2.4, 3, [][2]float64{{0.25, 1}, {0.375, 0.5}, {0.496, 0.35}, {0.61, 0.15}, {1.1, 0.12}}), 60, still)
	add(smp("crash", 1.6, func(t float64, r *rand.Rand) float64 {
		n := r.Float64()*2 - 1
		v := (n - 0.7*was) * 0.6
		was = n
		return v * math.Exp(-t*2.8)
	}), 90, still)
	add(held("bass", 0.01, []float64{0, 1}, func(n int) float64 { return math.Exp(-float64(n)/7) / math.Sqrt(float64(n)) }), 8, still)
	add(held("strings", 0.16, []float64{-2, -1, 0, 1, 2}, func(n int) float64 { return math.Exp(-float64(n)/11) / float64(n) }), 22, still)
	add(struck("spiccato", 0.45, 5, 0.9, overtones(18, func(n float64) float64 { return math.Exp(-n/9) / math.Pow(n, 0.8) })), 12, still)
	add(struck("harp", 1.2, 1.6, 1.1, overtones(9, func(n float64) float64 { return 1 / math.Pow(n, 1.7) })), 40, still)
	add(struck("bell", 1.4, 1.5, 0.8, [][2]float64{{1, 1}, {2.01, 0.45}, {3.98, 0.3}, {5.4, 0.12}}), 60, still)
	add(held("horn", 0.05, []float64{0, 1}, func(n int) float64 { return math.Exp(-float64(n)/5) / math.Pow(float64(n), 0.35) }), 14,
		tracker.AutoVibrato{Speed: 22, Depth: 4, Sweep: 4})
	add(held("flute", 0.06, []float64{0, 1}, func(n int) float64 {
		if n > 5 {
			return 0
		}
		return []float64{1, 0.42, 0.16, 0.07, 0.03}[n-1]
	}), 14, tracker.AutoVibrato{Speed: 24, Depth: 7, Sweep: 4})
	add(held("choir", 0.25, []float64{-2, 0, 1, 3}, func(n int) float64 {
		f, a := 262*float64(n), 0.0
		for _, k := range [][3]float64{{650, 160, 1}, {1080, 180, 0.6}, {2700, 300, 0.12}} { // an "ah"
			a += k[2] * math.Exp(-(f-k[0])*(f-k[0])/(2*k[1]*k[1]))
		}
		if n == 1 {
			a += 0.6
		}
		return a
	}), 30, tracker.AutoVibrato{Speed: 20, Depth: 5, Sweep: 3})
	return ss, is
}

// part is some bars of a song.
type part struct {
	chords string // one a bar
	tune   string // notes as name and octave, and how many rows each: "D4:6 r:2", with | where one likes
	by     int    // instrument of the tune
	under  int    // instrument that follows it a chord's note lower, 0 for none
	pad    int    // instrument of the chords, 0 for none
	arp    string // harp, drive, chug or bell
	bass   string // hold, pulse, gallop
	drums  string // a key of beats
	crash  bool   // on the first beat
	loud   float64
}

// song is a list of parts. After the last it goes on from part again.
type song struct {
	name  string
	bar   int // rows: 16 for four quarters, 12 for six eighths
	tempo int
	again int
	parts []part
}

// beats are drums for a bar: 1 to 9 is how hard, by channel. The first are for
// 16 rows, those with a 6 for 12.
var beats = map[string]map[int]string{
	"heart": {mDrum: "7.....3........."},
	"march": {mDrum: "7.......5.......", mSnare: "..3.5.33..3.5333", mHat: "2...3...2...3..."},
	"drive": {mKick: "8.....6.8.......", mSnare: "....6.......6..2", mHat: "4.2.3.2.4.2.3.2.", mDrum: "6.........4....."},
	"war":   {mKick: "9.....7.8..5....", mSnare: "....7..2....7.33", mHat: "4.3.4.3.4.3.4.3.", mDrum: "8..5..6.8..5..67"},
	"drums": {mDrum: "9..6..6.8..6.5.6", mKick: "8.......7......."},
	"clock": {mHat: "8...5...8...5...", mSnare: "......1.......1.", mDrum: "6.......4......."},
	"creep": {mDrum: "6..4......5.....", mHat: "3..2..3.2..2..3."},

	"heart6": {mDrum: "7.....3....."},
	"march6": {mDrum: "7.....5.....", mSnare: "..2.3.4.2.33", mHat: "3.2.2.3.2.2."},
	"war6":   {mKick: "9.....7...5.", mSnare: "..2.2.7.2.33", mHat: "4.2.3.4.2.3.", mDrum: "8...5.7...56"},
	"drums6": {mDrum: "9..56.8..56.", mKick: "8.....6....."},
}

var beatBy = map[int]int{mKick: iKick, mSnare: iSnare, mHat: iHat, mDrum: iTimpani}

// Notes are numbered as in MIDI: 60 is middle C.
var names = map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}

func pitch(s string) (n int, rest string, err error) {
	if s == "" {
		return 0, "", fmt.Errorf("no note")
	}
	n, ok := names[s[0]]
	if !ok {
		return 0, "", fmt.Errorf("note %q", s)
	}
	rest = s[1:]
	if strings.HasPrefix(rest, "#") {
		return n + 1, rest[1:], nil
	}
	if strings.HasPrefix(rest, "b") {
		return n - 1, rest[1:], nil
	}
	return n, rest, nil
}

// chord is a root, 0 to 11 with C as 0, and what is above it.
type chord struct {
	root int
	add  [3]int
}

func parseChords(s string) (out []chord, err error) {
	for _, f := range strings.Fields(s) {
		n, kind, err := pitch(f)
		if err != nil {
			return nil, err
		}
		add, ok := map[string][3]int{"": {0, 4, 7}, "m": {0, 3, 7}, "sus": {0, 5, 7}}[kind]
		if !ok {
			return nil, fmt.Errorf("chord %q", f)
		}
		out = append(out, chord{(n + 12) % 12, add})
	}
	return out, nil
}

// note is one of a tune: for so many rows, 0 for a rest.
type note struct{ midi, rows int }

func parseTune(s string) (out []note, err error) {
	for _, f := range strings.Fields(strings.ReplaceAll(s, "|", " ")) {
		name, long, _ := strings.Cut(f, ":")
		rows, err := strconv.Atoi(long)
		if err != nil || rows < 1 {
			return nil, fmt.Errorf("how long is %q?", f)
		}
		if name == "r" {
			out = append(out, note{0, rows})
			continue
		}
		n, octave, err := pitch(name)
		if err != nil {
			return nil, err
		}
		o, err := strconv.Atoi(octave)
		if err != nil {
			return nil, fmt.Errorf("octave of %q", f)
		}
		out = append(out, note{n + 12*(o+1), rows})
	}
	return out, nil
}

// near puts a note of any octave into the twelve from low on.
func near(n, low int) int { return low + ((n-low)%12+12)%12 }

// below is the highest note of a chord at least a third under n.
func (c chord) below(n int) int {
	for m := n - 3; ; m-- {
		for _, a := range c.add {
			if (m-c.root-a)%12 == 0 {
				return m
			}
		}
	}
}

// sheetOf writes a part out as rows of cells.
func sheetOf(p part, bar int) ([]tracker.Cell, error) {
	cs, err := parseChords(p.chords)
	if err != nil {
		return nil, err
	}
	tune, err := parseTune(p.tune)
	if err != nil {
		return nil, err
	}
	rows := len(cs) * bar
	cells := make([]tracker.Cell, rows*mChannels)
	loud := p.loud
	if loud == 0 {
		loud = 1
	}
	put := func(r, ch, by, midi int, vol float64) {
		if r < rows {
			cells[r*mChannels+ch] = tracker.Cell{Note: uint8(midi + 1), Instrument: uint8(by), Vol: tracker.VolSet,
				VolParam: uint8(max(1, min(64, math.Round(vol*loud))))}
		}
	}
	off := func(r, ch int) {
		if r < rows && cells[r*mChannels+ch].Note == 0 {
			cells[r*mChannels+ch].Note = tracker.NoteOff
		}
	}

	at := 0
	for _, n := range tune {
		if n.midi > 0 && at < rows {
			c := cs[at/bar]
			hard := 44.0
			if at%bar == 0 {
				hard = 48
			}
			put(at, mLead, p.by, n.midi, hard)
			off2 := min(at+n.rows, rows)
			put(at+3, mEcho, p.by, n.midi, hard*0.28)
			if p.under > 0 {
				put(at, mUnder, p.under, c.below(n.midi), hard*0.62)
			}
			defer func() {
				off(off2, mLead)
				off(off2, mUnder)
				off(off2+3, mEcho)
			}()
		}
		at += n.rows
	}
	if at != 0 && at != rows {
		return nil, fmt.Errorf("the tune has %d rows, its chords %d", at, rows)
	}

	for i, c := range cs {
		at := i * bar
		if p.pad > 0 && (i == 0 || cs[i-1] != c || i%2 == 0) {
			for k, a := range c.add {
				put(at, mPadA+k, p.pad, near(c.root+a, 55), 21)
			}
		}
		// Rows of an even beat: every second one of a quarter, or of an eighth.
		switch p.arp {
		case "harp":
			up := []int{0, 1, 2, 3, 4, 5, 4, 2}
			for r := 0; r < bar; r += 2 {
				k := up[r/2]
				put(at+r, mArp, iHarp, near(c.root, 48)+c.add[k%3]+12*(k/3), 26+4*float64(btoi(r%(bar/2) == 0)))
			}
		case "drive": // short strings that never stop, leaning on 3 and 3 and 2
			steps := []int{0, 0, 2, 0, 0, 3, 0, 2, 0, 0, 2, 0, 3, 2, 1, 2}
			for r := range bar {
				k, v := steps[r], 17.0
				if hard := r % 8; bar == 16 && (hard == 0 || hard == 3 || hard == 6) || bar == 12 && r%3 == 0 {
					v = 30
				}
				put(at+r, mArp, iSpiccato, near(c.root, 50)+c.add[k%3]+12*(k/3), v)
			}
		case "chug":
			for r := 0; r < bar; r += 2 {
				put(at+r, mArp, iSpiccato, near(c.root, 43), 20+12*float64(btoi(r%(bar/2) == 0)))
			}
		case "bell":
			for j, r := range []int{0, 3, 6, 10} {
				put(at+r, mArp, iBell, near(c.root, 67)+c.add[[]int{0, 2, 1, 2}[j]], 22-3*float64(j%2))
			}
		}
		low := near(c.root, 33)
		switch p.bass {
		case "hold":
			put(at, mBass, iBass, low, 36)
		case "pulse":
			for r := 0; r < bar; r += 2 {
				put(at+r, mBass, iBass, low, 31+9*float64(btoi(r%(bar/2) == 0)))
				off(at+r+1, mBass)
			}
		case "gallop":
			for r := 0; r < bar; r++ {
				if bar == 16 && r%4 != 1 || bar == 12 && r%3 != 1 {
					n := low
					if r == bar-2 {
						n = near(c.root+c.add[2], 33)
					}
					put(at+r, mBass, iBass, n, 30+10*float64(btoi(r%4 == 0 && bar == 16 || r%6 == 0 && bar == 12)))
				}
			}
		}
		if p.drums == "" {
			continue
		}
		b := beats[p.drums]
		for ch, by := range beatBy {
			hits := b[ch]
			if hits != "" && len(hits) != bar {
				return nil, fmt.Errorf("drums %q are for bars of %d", p.drums, len(hits))
			}
			for r, x := range hits {
				if x == '.' {
					continue
				}
				n := 60
				if ch == mDrum {
					n = near(c.root, 55)
				}
				put(at+r, ch, by, n, float64(x-'0')*6)
			}
		}
		if i == len(cs)-1 && p.drums != "heart" && p.drums != "heart6" { // into the next part
			for k := range 4 {
				put(at+bar-4+k, mSnare, iSnare, 60+k, 20+8*float64(k))
				put(at+bar-4+k, mDrum, iTimpani, near(c.root, 55), 26+7*float64(k))
			}
		}
	}
	if b := beats[p.drums]; p.drums != "" && b == nil {
		return nil, fmt.Errorf("no drums %q", p.drums)
	}
	for ch := mBass; ch < mChannels; ch++ { // what the part before held ends here
		off(0, ch)
	}
	if p.crash {
		put(0, mCrash, iCrash, 60, 52)
	}
	return cells, nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// place is where a song is in the module, in orders.
type place struct {
	From  int `json:"from"`
	Again int `json:"again"`
	To    int `json:"to"` // the last
}

func compose() (*tracker.Song, map[string]place, error) {
	ss, is := orchestra()
	s := newSong("Gatepath", mChannels, 6, 120, ss...)
	s.Instruments = is
	s.MixVolume = 42
	for ch, p := range map[int]int{mSnare: 36, mHat: 42, mDrum: 26, mCrash: 22, mPadA: 12, mPadB: 34, mPadC: 52, mArp: 44, mLead: 28, mUnder: 20, mEcho: 54} {
		s.ChannelPan[ch] = p
	}
	at := map[string]place{}
	for _, x := range songs() {
		l := place{From: len(s.Orders)}
		const bars = 4 // to a pattern
		for i, p := range x.parts {
			if i == x.again {
				l.Again = len(s.Orders)
			}
			cells, err := sheetOf(p, x.bar)
			if err != nil {
				return nil, nil, fmt.Errorf("%s, part %d: %w", x.name, i, err)
			}
			if step := bars * x.bar * mChannels; len(cells)%step != 0 {
				return nil, nil, fmt.Errorf("%s, part %d: not a multiple of %d bars", x.name, i, bars)
			}
			for from := 0; from < len(cells); from += bars * x.bar * mChannels {
				q := tracker.Pattern{Rows: bars * x.bar, Cells: cells[from : from+bars*x.bar*mChannels]}
				if len(s.Orders) == l.From {
					c := q.At(0, mCrash, mChannels)
					c.Effect, c.Param = tracker.FxTempo, uint8(x.tempo)
				}
				if i == len(x.parts)-1 && from+len(q.Cells) == len(cells) {
					c := q.At(q.Rows-1, mCrash, mChannels)
					c.Effect, c.Param = tracker.FxJump, uint8(l.Again)
				}
				k := 0
				for k < len(s.Patterns) && !reflect.DeepEqual(s.Patterns[k], q) {
					k++
				}
				if k == len(s.Patterns) {
					s.Patterns = append(s.Patterns, q)
				}
				s.Orders = append(s.Orders, k)
			}
		}
		l.To = len(s.Orders) - 1
		at[x.name] = l
	}
	if len(s.Orders) > 250 {
		return nil, nil, fmt.Errorf("%d orders are too many for a module", len(s.Orders))
	}
	return s, at, nil
}

// music makes the module, and says where in it the songs are.
func music() (it, index []byte, err error) {
	s, at, err := compose()
	if err != nil {
		return nil, nil, err
	}
	if it, err = tracker.WriteIT(s); err != nil {
		return nil, nil, err
	}
	index, err = json.MarshalIndent(at, "", "\t")
	return it, append(index, '\n'), err
}
