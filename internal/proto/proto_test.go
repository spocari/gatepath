package proto

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"gatepath/internal/nav"
)

func snapshot(units int) *Snapshot {
	s := &Snapshot{Tick: 900, Wait: 7.25, Gates: 5, Exposed: 2,
		Self: Self{Ack: 77, Pos: nav.Vec{X: 1.25, Y: 70.5}, Speed: 3.75, Hold: -1, Alive: true, Level: 6, Held: 2, Take: 1, Mount: 1, Ready: [4]float64{0, 1.5, 12, 60}}}
	for i := range units {
		s.Units = append(s.Units, Unit{ID: uint16(i + 1), Kind: uint8(i % 5), Team: uint8(i % 2), Type: 2,
			Pos: nav.Vec{X: float64(i), Y: 3.5}, HP: 50, Max: 100})
	}
	s.Shots = []Shot{{ID: 9, Look: 2, Team: 1, Hero: 1, Pos: nav.Vec{X: 4, Y: 5}}}
	s.Fields = []Field{{ID: 10, Radius: 3, Slot: 3, Pos: nav.Vec{X: 4, Y: 5}}}
	s.Spots = []uint8{3, NoPickup}
	s.Orbs = []Orb{{Team: 1, Left: 1, Pos: nav.Vec{X: 4, Y: 5}}, {Team: NoTeam, Pos: nav.Vec{X: 6, Y: 5}}}
	return s
}

func TestSnapshotRoundTrip(t *testing.T) {
	for _, n := range []int{0, 3, 200} {
		in := snapshot(n)
		parts := EncodeSnapshot(in)
		if n == 200 && len(parts) < 2 {
			t.Fatal("a big snapshot went in one part")
		}
		rand.Shuffle(len(parts), func(a, b int) { parts[a], parts[b] = parts[b], parts[a] })
		var j Joiner
		var out *Snapshot
		for i, p := range parts {
			if len(p) > MaxPart+7 {
				t.Errorf("part of %d bytes", len(p))
			}
			s, err := j.Add(p)
			if err != nil {
				t.Fatal(err)
			}
			if (s != nil) != (i == len(parts)-1) {
				t.Fatalf("part %d of %d: snapshot %v", i, len(parts), s)
			}
			out = s
		}
		if out.Wait != in.Wait || out.Gates != in.Gates {
			t.Errorf("wait %g, gates %b", out.Wait, out.Gates)
		}
		if !reflect.DeepEqual(out.Self, in.Self) || len(out.Units) != n || !reflect.DeepEqual(out.Shots, in.Shots) || !reflect.DeepEqual(out.Fields, in.Fields) || !reflect.DeepEqual(out.Spots, in.Spots) {
			t.Errorf("%d units: got %+v", n, out)
		}
		for i, u := range out.Units {
			v := in.Units[i]
			if u.ID != v.ID || u.Pos != v.Pos || u.Kind != v.Kind || u.Team != v.Team || math.Abs(u.HP/u.Max-0.5) > 0.01 {
				t.Errorf("unit %+v came out as %+v", v, u)
			}
		}
		if s, _ := j.Add(parts[0]); s != nil {
			t.Error("an old part made a snapshot again")
		}
	}
}

func TestMessages(t *testing.T) {
	in := &Input{Orders: []SeqOrder{{1, nav.Order{Kind: nav.Dir, At: nav.Vec{X: 1}}}, {2, nav.Order{Kind: nav.Attack, Target: 40}}, {3, nav.Order{}}}}
	out := &Input{}
	if err := Decode(Encode(in), out); err != nil || !reflect.DeepEqual(in, out) {
		t.Errorf("%+v, %v", out, err)
	}
	call := &Call{Kind: 3, Pos: nav.Vec{X: 1.5, Y: 60}, On: 9}
	got := &Call{}
	if err := Decode(Encode(call), got); err != nil || *got != *call {
		t.Errorf("%+v, %v", got, err)
	}
	j, jv := &Jeer{Kind: 2}, &Jeer{}
	if err := Decode(Encode(j), jv); err != nil || *jv != *j {
		t.Errorf("%+v, %v", jv, err)
	}
	ev := &Events{Tick: 4, List: []Event{{Kind: 1, Unit: 2, Value: 3.5, Text: "hello"}}}
	ov := &Events{}
	if err := Decode(Encode(ev), ov); err != nil || !reflect.DeepEqual(ev, ov) {
		t.Errorf("%+v, %v", ov, err)
	}
}

// Anything may come off the network; it may be refused but not crash.
func FuzzDecode(f *testing.F) {
	f.Add(Encode(&Input{Orders: []SeqOrder{{Seq: 1}}}))
	f.Add(EncodeSnapshot(snapshot(3))[0])
	f.Fuzz(func(t *testing.T, b []byte) {
		_ = Decode(b, &Input{})
		_ = Decode(b, &Cast{})
		_ = Decode(b, &Call{})
		_ = Decode(b, &Jeer{})
		_ = Decode(b, &Events{})
		var j Joiner
		_, _ = j.Add(b)
		_, _ = DecodeWelcome(b)
	})
}
