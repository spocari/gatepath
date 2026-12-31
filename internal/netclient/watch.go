package netclient

import (
	"context"
	"math"
	"sort"

	"gatepath/internal/nav"
	"gatepath/internal/proto"
	"gatepath/internal/replay"
	"gatepath/internal/transport"
)

// Record has what the server says from now on taken down. A client that
// joined again can go on with the recorder of the one before.
func (c *Client) Record(r *replay.Recorder) { c.rec = r }

// Raw is the welcome as it came, which a recording begins with.
func (c *Client) Raw() []byte { return c.raw }

// film is a replay being watched. Its places are ticks of the match.
type film struct {
	tape     *replay.Tape
	next     int // the frame to take in next
	at       float64
	from, to float64
}

// deaf is the connection of a replay: there is nobody at the other end.
type deaf struct{}

func (deaf) Send([]byte) error         { return nil }
func (deaf) SendDatagram([]byte) error { return nil }
func (deaf) Close(string)              {}
func (deaf) Kind() string              { return "replay" }
func (deaf) Recv(ctx context.Context) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

var _ transport.Conn = deaf{}

// Watch makes a client that gets its match from a replay instead of a
// server. Nothing is predicted, and orders go nowhere.
func Watch(t *replay.Tape) (*Client, error) {
	c := &Client{conn: deaf{}, film: &film{tape: t}}
	if err := c.welcome(t.Welcome); err != nil {
		return nil, replay.ErrBroken
	}
	f := c.film
	for i, x := range t.Frames {
		if x.Msg[0] != proto.MsgSnapshot {
			continue
		}
		if f.to == 0 {
			f.from = float64(t.Frames[i].Tick)
		}
		f.to = float64(x.Tick)
	}
	// Until even what is drawn late has been drawn.
	f.to += math.Ceil(c.Late()) + 2
	c.Seek(f.from)
	if len(c.snaps) == 0 {
		// The first snapshot had lost a part. Any that is whole will do.
		for c.Seek(f.from); len(c.snaps) == 0 && f.at < f.to; {
			c.play()
		}
		if len(c.snaps) == 0 {
			return nil, replay.ErrBroken
		}
		f.from = f.at
	}
	return c, nil
}

// Late is how many ticks behind its place a replay is drawn, as a match is.
func (c *Client) Late() float64 { return Delay * float64(c.Set.Rules.TickRate) }

// Place is the tick a replay is at, and those it goes from and to.
func (c *Client) Place() (at, from, to float64) { return c.film.at, c.film.from, c.film.to }

// Scan goes through all events of a replay.
func (c *Client) Scan(f func(tick uint32, e *proto.Event)) {
	for _, x := range c.film.tape.Frames {
		var es proto.Events
		if x.Msg[0] != proto.MsgEvents || proto.Decode(x.Msg, &es) != nil {
			continue
		}
		for i := range es.List {
			f(es.Tick, &es.List[i])
		}
	}
}

// play goes one tick on in a replay.
func (c *Client) play() {
	f := c.film
	c.alpha, c.was = 0, c.Me()
	if f.at >= f.to {
		c.walking = false
		return
	}
	f.at++
	for fs := f.tape.Frames; f.next < len(fs) && float64(fs[f.next].Tick) <= f.at; f.next++ {
		c.take(fs[f.next].Msg)
	}
	c.settle()
	if c.was.Dist(c.Me()) > 2 {
		c.was = c.Me()
	}
}

// settle puts the clock and the player's hero where the replay is.
func (c *Client) settle() {
	if len(c.snaps) == 0 {
		return
	}
	c.clock = c.film.at - c.Late()
	c.forget()
	c.alpha = 1
	a, b, t := c.around()
	c.alpha = 0
	c.off = nav.Vec{}
	c.mover.Pos = b.Self.Pos
	if a.Self.Pos.Dist(b.Self.Pos) < 3 {
		c.mover.Pos = a.Self.Pos.Lerp(b.Self.Pos, t)
	}
}

// Seek goes to a tick of a replay. What happened on the way isn't told of.
func (c *Client) Seek(to float64) {
	f := c.film
	fs := f.tape.Frames
	f.at = math.Round(max(f.from, min(f.to, to)))
	first := func(tick float64) int {
		return sort.Search(len(fs), func(i int) bool { return float64(fs[i].Tick) >= tick })
	}
	f.next = first(f.at + 1)

	// Of what holds until something new is said, the last there was.
	c.Kit, c.Scores, c.Recap = proto.Kit{Ult: -1}, proto.Scores{}, nil
	c.rebuild()
	found := map[byte]bool{}
	for i := f.next - 1; i >= 0 && len(found) < 3; i-- {
		switch k := fs[i].Msg[0]; k {
		case proto.MsgKit, proto.MsgScores, proto.MsgRecap:
			if !found[k] {
				found[k] = true
				c.take(fs[i].Msg)
			}
		}
	}
	// Snapshots stand for themselves, so a few are enough: more only where
	// some got lost.
	c.snaps = nil
	for back := 15.0; len(c.snaps) == 0; back *= 4 {
		c.join = proto.Joiner{}
		i := first(f.at - back)
		for _, x := range fs[i:f.next] {
			if x.Msg[0] == proto.MsgSnapshot {
				c.take(x.Msg)
			}
		}
		if i == 0 {
			break
		}
	}
	c.events = nil
	for _, x := range fs[first(f.at-c.Late()):f.next] {
		if x.Msg[0] == proto.MsgEvents {
			c.take(x.Msg)
		}
	}
	c.settle()
	c.was = c.Me()
}
