package replay

import (
	"bytes"
	"errors"
	"testing"

	"gatepath/internal/proto"
)

func record(n int) *Recorder {
	r := NewRecorder([]byte{proto.MsgWelcome, 1, 2, 3})
	r.Add(proto.EncodeJSON(proto.MsgKit, proto.Kit{Ult: 1}))
	for i := range n {
		for _, p := range proto.EncodeSnapshot(&proto.Snapshot{Tick: uint32(100 + 2*i), Units: make([]proto.Unit, 60)}) {
			r.Add(p)
		}
	}
	return r
}

func TestRoundTrip(t *testing.T) {
	r := record(500)
	if r.packed.Len() == 0 {
		t.Fatal("too short to try packing in parts")
	}
	n := 0
	for _, more := range []bool{false, true} { // saving doesn't end the recording
		if more {
			r.Add([]byte{proto.MsgPong, 1, 2})  // of no use to a replay
			r.Add([]byte{proto.MsgRefuse, 'x'}) // nor that
			r.Add(proto.Encode(&proto.Events{Tick: 2000}))
			r.Add(proto.Encode(&proto.Events{Tick: 1500})) // late
		}
		tape, err := Load(r.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(tape.Welcome, []byte{proto.MsgWelcome, 1, 2, 3}) {
			t.Errorf("welcome %v", tape.Welcome)
		}
		f := tape.Frames
		if !more {
			n = len(f)
			if f[0].Tick != 0 || f[0].Msg[0] != proto.MsgKit || f[1].Tick != 100 || f[n-1].Tick != 1098 {
				t.Errorf("from %d, %d to %d", f[0].Tick, f[1].Tick, f[n-1].Tick)
			}
		} else if len(f) != n+2 || f[n].Tick != 2000 || f[n+1].Tick != 2000 {
			t.Errorf("%d messages after %d, the last at %d", len(f), n, f[len(f)-1].Tick)
		}
	}
}

func TestBadFiles(t *testing.T) {
	good := record(200).Bytes()
	old := bytes.Clone(good)
	old[len(magic)+1]++
	hurt := bytes.Clone(good)
	hurt[len(hurt)/2] ^= 0xff
	for _, c := range []struct {
		name string
		b    []byte
		want error
	}{{"empty", nil, ErrNone}, {"text", []byte("something else entirely"), ErrNone}, {"another version", old, ErrVersion},
		{"cut short", good[:len(good)-20], ErrBroken}, {"only a start", good[:header], ErrBroken}, {"changed", hurt, ErrBroken},
		{"nothing to see", NewRecorder([]byte{proto.MsgWelcome}).Bytes(), ErrBroken}} {
		if _, err := Load(c.b); !errors.Is(err, c.want) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

func FuzzLoad(f *testing.F) {
	f.Add(record(3).Bytes())
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = Load(b) })
}
