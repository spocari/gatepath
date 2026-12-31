// Package replay keeps a match in a file. What it keeps is what the server
// told one player, message for message, so that a replay shows what that
// player's team saw and needs neither a server nor today's rules: those of the
// match are in its Welcome.
//
// A file is the letters GPREPLAY, a byte for this layout, proto.Version in two
// bytes and then, gzipped, the Welcome and the messages after it. Before each
// stands its length, and before that, but for the Welcome, how many ticks it
// came after the last.
package replay

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"io"

	"gatepath/internal/proto"
)

const (
	magic  = "GPREPLAY"
	layout = 1
	header = len(magic) + 3

	pack = 64 << 10 // bytes to compress at a time: little enough not to be felt
	most = 128 << 20
)

// Extension is what the names of replays end in.
const Extension = ".gpreplay"

// MaxFile is the biggest file worth reading.
const MaxFile = 64 << 20

// Why a file can't be watched, worded for the player.
var (
	ErrNone    = errors.New("That is no replay")
	ErrVersion = errors.New("That replay is from another version of the game")
	ErrBroken  = errors.New("That replay is damaged")
)

// Recorder takes a match down as it goes on.
type Recorder struct {
	packed bytes.Buffer // whole gzip members, which can stand one after another
	raw    []byte       // what is still to be packed
	size   int          // of it all unpacked
	tick   uint32
}

// NewRecorder begins with the message the match began with.
func NewRecorder(welcome []byte) *Recorder {
	r := &Recorder{}
	r.put(binary.AppendUvarint(nil, uint64(len(welcome))), welcome)
	return r
}

// Add takes down a message, if it is one that a replay needs. One that comes
// late counts as of the newest tick heard of.
func (r *Recorder) Add(b []byte) {
	if len(b) == 0 || len(b) > proto.MaxMessage || r.size+len(b) > most-16 {
		return
	}
	was := r.tick
	switch b[0] {
	case proto.MsgSnapshot, proto.MsgEvents:
		if len(b) < 5 {
			return
		}
		r.tick = max(r.tick, binary.LittleEndian.Uint32(b[1:]))
	case proto.MsgKit, proto.MsgScores, proto.MsgRecap:
	default:
		return
	}
	h := binary.AppendUvarint(nil, uint64(r.tick-was))
	r.put(binary.AppendUvarint(h, uint64(len(b))), b)
}

func (r *Recorder) put(h, b []byte) {
	r.raw = append(append(r.raw, h...), b...)
	r.size += len(h) + len(b)
	if len(r.raw) >= pack {
		squeeze(&r.packed, r.raw)
		r.raw = r.raw[:0]
	}
}

func squeeze(to *bytes.Buffer, b []byte) {
	z, _ := gzip.NewWriterLevel(to, gzip.BestSpeed)
	_, _ = z.Write(b) // into memory: it can't fail
	_ = z.Close()
}

// Bytes is the file so far. Recording can go on after it.
func (r *Recorder) Bytes() []byte {
	var out bytes.Buffer
	out.WriteString(magic)
	out.WriteByte(layout)
	out.Write(binary.LittleEndian.AppendUint16(nil, proto.Version))
	out.Write(r.packed.Bytes())
	if len(r.raw) > 0 {
		squeeze(&out, r.raw)
	}
	return out.Bytes()
}

// Frame is a message and the tick it came at.
type Frame struct {
	Tick uint32
	Msg  []byte
}

// Tape is a replay to be watched.
type Tape struct {
	Welcome []byte
	Frames  []Frame // in order
}

// Load reads a file. It may be anybody's: whatever it holds has still to be
// checked as a server's messages are.
func Load(b []byte) (*Tape, error) {
	if len(b) < header || string(b[:len(magic)]) != magic {
		return nil, ErrNone
	}
	if b[len(magic)] != layout || binary.LittleEndian.Uint16(b[len(magic)+1:]) != proto.Version {
		return nil, ErrVersion
	}
	z, err := gzip.NewReader(bytes.NewReader(b[header:]))
	if err != nil {
		return nil, ErrBroken
	}
	all, err := io.ReadAll(io.LimitReader(z, most+1))
	if err != nil || len(all) > most {
		return nil, ErrBroken
	}
	bad := false
	number := func() uint64 {
		x, n := binary.Uvarint(all)
		if n <= 0 {
			bad = true
			return 0
		}
		all = all[n:]
		return x
	}
	message := func() []byte {
		n := number()
		if bad || n == 0 || n > proto.MaxMessage || n > uint64(len(all)) {
			bad = true
			return nil
		}
		m := all[:n:n]
		all = all[n:]
		return m
	}
	t := &Tape{Welcome: message()}
	tick := uint64(0)
	seen := false
	for !bad && len(all) > 0 {
		d := number()
		if tick += d; d > 1<<32-1 || tick > 1<<32-1 {
			bad = true
			break
		}
		m := message()
		if bad {
			break
		}
		seen = seen || m[0] == proto.MsgSnapshot
		t.Frames = append(t.Frames, Frame{uint32(tick), m})
	}
	if bad || !seen {
		return nil, ErrBroken
	}
	return t, nil
}
