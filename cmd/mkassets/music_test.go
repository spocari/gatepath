package main

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/spocari/tracker"

	"gatepath/internal/mapfile"
	"gatepath/maps"
)

const testRate = 22050

func module(t *testing.T) (*tracker.Song, map[string]place) {
	t.Helper()
	_, at, err := compose()
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := music()
	if err != nil {
		t.Fatal(err)
	}
	s, err := tracker.Load(b) // as the game does
	if err != nil {
		t.Fatal(err)
	}
	return s, at
}

// Each song goes round within itself, about as loud as the others, and never
// so loud that it breaks up.
func TestSongs(t *testing.T) {
	s, at := module(t)
	want := []string{"menu", "lobby", "victory", "defeat"}
	want = append(want, mapfile.List(maps.FS)...)
	if len(at) != len(want) {
		t.Errorf("%d songs for %d uses", len(at), len(want))
	}
	for _, name := range want {
		l, ok := at[name]
		if !ok {
			t.Errorf("no song %q", name)
			continue
		}
		p := tracker.NewPlayer(s, testRate)
		p.Jump(l.From, tracker.Now)
		buf := make([]float32, testRate/5)
		var all []float32
		sum, peak, once, last := 0.0, 0.0, 0.0, l.From
		for sec := 0.0; sec < 330 && once == 0; sec += 0.1 {
			clear(buf)
			p.Render(buf)
			o, _ := p.Position()
			if o < l.From || o > l.To {
				t.Fatalf("%s runs on to order %d, out of %d to %d", name, o, l.From, l.To)
			}
			if o < last {
				once = sec
				if o != l.Again {
					t.Errorf("%s starts over at %d, not %d", name, o, l.Again)
				}
			}
			last = o
			for _, v := range buf {
				sum += float64(v) * float64(v)
				peak = max(peak, math.Abs(float64(v)))
			}
			all = append(all, buf...)
		}
		rms := 20 * math.Log10(math.Sqrt(sum/float64(len(all))))
		t.Logf("%-10s %5.0f s  %5.1f dB  peak %.2f", name, once, rms, peak)
		if once == 0 {
			t.Errorf("%s never comes round", name)
		}
		if peak > 1 || rms < -23 || rms > -14 {
			t.Errorf("%s: %.1f dB, peak %.2f", name, rms, peak)
		}
		if name != "victory" && name != "defeat" && once < 60 {
			t.Errorf("%s comes round after %.0f s", name, once)
		}
		if d := os.Getenv("WAV"); d != "" {
			wav(t, filepath.Join(d, name+".wav"), all)
		}
	}
}

// Long notes of a tune don't rub against their chord by a semitone.
func TestTunes(t *testing.T) {
	for _, x := range songs() {
		for i, p := range x.parts {
			cs, err := parseChords(p.chords)
			if err != nil {
				t.Fatal(err)
			}
			tune, err := parseTune(p.tune)
			if err != nil {
				t.Fatal(err)
			}
			at := 0
			for _, n := range tune {
				if n.midi > 0 {
					c := cs[at/x.bar]
					in, rub := false, false
					for _, a := range c.add {
						d := ((n.midi-c.root-a)%12 + 12) % 12
						in, rub = in || d == 0, rub || d == 1 || d == 11
					}
					if !in && (rub && n.rows >= 4 || n.rows >= 8) {
						t.Errorf("%s, part %d, bar %d: %d for %d rows over %v", x.name, i, at/x.bar+1, n.midi, n.rows, c)
					}
					if n.midi < 58 || n.midi > 83 {
						t.Errorf("%s, part %d: %d is out of reach", x.name, i, n.midi)
					}
				}
				at += n.rows
			}
		}
	}
}

func wav(t *testing.T, path string, f []float32) {
	le := binary.LittleEndian
	b := append([]byte("RIFF"), le.AppendUint32(nil, uint32(36+2*len(f)))...)
	b = append(b, "WAVEfmt "...)
	b = le.AppendUint32(b, 16)
	b = le.AppendUint16(b, 1)
	b = le.AppendUint16(b, 2)
	b = le.AppendUint32(b, testRate)
	b = le.AppendUint32(b, testRate*4)
	b = le.AppendUint16(b, 4)
	b = le.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = le.AppendUint32(b, uint32(2*len(f)))
	for _, v := range f {
		b = le.AppendUint16(b, uint16(int16(max(-1, min(1, v))*32767)))
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}
}
