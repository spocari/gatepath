// Package proto is what the match server and its clients say to each other.
// docs/PROTOCOL.md describes it in words.
//
// Every message starts with a byte saying which it is. Those marked
// datagram below go over an unreliable channel where the transport has one;
// the rest are reliable and in order.
package proto

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/nav"
)

// Version changes whenever an older client would misread a newer server.
const Version = 18

// Message types.
const (
	// From the client.
	MsgHello byte = 1 // Hello, JSON
	MsgInput byte = 2 // Input, datagram
	MsgCast  byte = 3 // Cast
	MsgPick  byte = 4 // Pick
	MsgPing  byte = 5 // Ping, datagram
	MsgCall  byte = 6 // Call: what players know as a ping
	MsgJeer  byte = 7 // Jeer: what players know as a taunt

	// From the server.
	MsgWelcome  byte = 65 // Welcome, gzipped JSON
	MsgSnapshot byte = 66 // Snapshot, datagram, in parts if it is long
	MsgEvents   byte = 67 // Events
	MsgKit      byte = 68 // Kit, JSON
	MsgScores   byte = 69 // Scores, JSON
	MsgPong     byte = 70 // Ping sent back, datagram
	MsgRefuse   byte = 71 // text: why the server will not have the client
	MsgNo       byte = 72 // text: why a cast was refused
	MsgRecap    byte = 73 // Recap, JSON
)

// MaxMessage is the longest message either side accepts.
const MaxMessage = 1 << 20

// MaxPart is the most bytes of snapshot in one datagram: small enough for a
// QUIC datagram on any path.
const MaxPart = 1100

// Hello is the first thing a client says.
type Hello struct {
	Version int    `json:"version"`
	Token   string `json:"token"` // from the lobby; says which seat
	Name    string `json:"name,omitempty"`
}

// Seat is one player as everyone sees them.
type Seat struct {
	Team int    `json:"team"`
	Hero int    `json:"hero"`
	Name string `json:"name"`
	Bot  bool   `json:"bot,omitempty"`
	Unit uint16 `json:"unit"`
}

// Welcome gives a client all it needs to play, so that a server can change
// numbers and maps without a new client.
type Welcome struct {
	Version int          `json:"version"`
	Seat    int          `json:"seat"`
	Tick    int          `json:"tick"`
	Seats   []Seat       `json:"seats"`
	Map     *mapfile.Map `json:"map"`
	Set     *data.Set    `json:"set"`
}

// Pick is a choice the player has to make, or a quest's state, in Kit.
type Pick struct {
	Kind int `json:"kind"`
	Tier int `json:"tier"`
}

// Quest is how far a quest is.
type Quest struct {
	ID   string  `json:"id"`
	Have float64 `json:"have"`
	Goal float64 `json:"goal"`
	Done bool    `json:"done,omitempty"`
}

// Kit is what the player's own hero has learned, sent when it changes.
type Kit struct {
	Picks  []Pick   `json:"picks,omitempty"`
	Ult    int      `json:"ult"`
	Taken  []string `json:"taken,omitempty"`
	Quests []Quest  `json:"quests,omitempty"`
}

// Score is one line of the scoreboard.
type Score struct {
	Level   int  `json:"l"`
	Kills   int  `json:"k"`
	Deaths  int  `json:"d"`
	Assists int  `json:"a"`
	Creeps  int  `json:"c"`
	Damage  int  `json:"dmg"`
	Healing int  `json:"heal"`
	Respawn int  `json:"r,omitempty"`    // seconds, while dead
	Gone    bool `json:"gone,omitempty"` // a bot plays for them
	// Talents are the options taken so far, in the order of data.Set.Talents.
	Talents []int `json:"t,omitempty"`
}

// Scores is the whole scoreboard, by seat.
type Scores struct {
	Time   float64 `json:"time"`
	Seats  []Score `json:"seats"`
	Fallen [2]int  `json:"fallen"`
}

// MaxBlows is the most blows in a Recap.
const MaxBlows = 8

// Blow is damage the player's hero took: one hit, or a burn from its start.
type Blow struct {
	Seat   int `json:"s"` // whose it was, -1 for no player's
	Unit   int `json:"u"` // else the kind of unit, an index in Set.Units, or -1 if that isn't known
	How    int `json:"h"` // sim.BlowBasic and so on, or an ability's slot
	Damage int `json:"d"`
}

// Recap is what the player's own hero last died of, sent when it does.
type Recap struct {
	Span  float64 `json:"span"`  // seconds from the start of the first blow to the death
	Blows []Blow  `json:"blows"` // the killing one last
}

// Fits reports whether a recap makes sense in a match of so many seats and
// kinds of unit.
func (r *Recap) Fits(seats, units int) bool {
	if len(r.Blows) > MaxBlows || !(r.Span >= 0) {
		return false
	}
	for _, b := range r.Blows {
		if b.Seat < -1 || b.Seat >= seats || b.Unit < -1 || b.Unit >= units || b.Damage < 0 || b.Damage > 1e9 {
			return false
		}
	}
	return true
}

// Input is the orders of the last few client ticks, newest last. Sending
// some again each time covers for lost datagrams.
type Input struct {
	Orders []SeqOrder
}

// SeqOrder is the order in force during one client tick.
type SeqOrder struct {
	Seq uint32
	nav.Order
}

// MaxOrders is the most orders in one Input.
const MaxOrders = 6

// Cast asks for an ability.
type Cast struct {
	Slot   uint8 // 0 to 3, or sim.HeldSlot
	Aim    nav.Vec
	Target uint16
}

// PickMsg makes a choice. Have is how many the client had made, so that a
// double tap doesn't take the next one too.
type PickMsg struct {
	Option uint8
	Have   uint8
}

// Ping carries the client's clock there and back.
type Ping struct {
	Sent uint32 // client milliseconds
	Tick uint32 // server tick, filled in on the way back
}

// Jeer is a taunt for everybody to see.
type Jeer struct {
	Kind uint8 // sim.JeerKind
}

// Call marks a place on the map for the player's team.
type Call struct {
	Kind uint8 // sim.CallKind
	Pos  nav.Vec
	On   uint16 // a unit, or 0
}

// Unit is a unit in a snapshot.
type Unit struct {
	ID    uint16
	Kind  uint8 // sim.Kind
	Type  uint8
	Team  uint8
	Pos   nav.Vec
	Face  float64
	HP    float64
	Max   float64
	Bits  uint8  // BitWalk...
	Flags uint16 // sim.Flag...
	// Heroes only.
	Shield float64
	Level  uint8
}

// Bits of Unit.
const (
	BitWalk uint8 = 1 << iota
	BitSwing
	BitCast
	BitDash
	BitMounting // about to be mounted
	BitMounted
)

// Shot is a projectile in a snapshot.
type Shot struct {
	ID   uint16
	Look uint8
	Team uint8
	Hero uint8 // whose bolt, for its colour; 255 for none
	Pos  nav.Vec
	Dir  float64
}

// Field is an area ability in a snapshot.
type Field struct {
	ID     uint16
	Team   uint8
	Hero   uint8
	Slot   uint8
	Pos    nav.Vec
	Radius float64
}

// Point is how a place to take stands.
type Point struct {
	Team  uint8 // whose it is, NoTeam for nobody's
	By    uint8 // who is taking it, NoTeam for nobody
	Share float64
	Opens uint16 // the second of the match it can be taken from
}

// NoPickup is none of them.
const NoPickup = 255

// NoTeam is neither team.
const NoTeam = 255

// Self is what only the player's own client needs, much of it to predict
// its hero.
type Self struct {
	Ack     uint32  // last order carried out
	Pos     nav.Vec // exact, unlike Unit.Pos
	Speed   float64
	Hold    float64 // seconds it can't walk; negative while dashing
	Alive   bool
	Respawn float64
	Level   uint8
	XP      float64 // 0..1 of the way to the next level
	Home    float64 // 0..1 of a return to spawn, 0 without one
	Take    float64 // 0..1 of taking a pickup, the same
	Mount   float64 // 0..1 of mounting up, 0 when not at it, 1 once mounted
	Fray    float64 // 0..1 of the time to go until it counts as out of combat and can mount
	Held    uint8   // the pickup it can cast, an index in Set.Pickups, or NoPickup
	Ready   [4]float64
}

// Snapshot is what one player's team sees at a tick.
type Snapshot struct {
	Tick    uint32
	Self    Self
	Wait    float64 // seconds until the match begins and gates let their own team through, 0 once it has
	Gates   uint32  // open gatepaths, a bit each
	Exposed uint8   // cores that can be hurt, a bit for each team
	Units   []Unit
	Shots   []Shot
	Fields  []Field
	Points  []Point // in the map's order
	Spots   []uint8 // which pickup the team takes to lie at each, in the map's order, or NoPickup
	Orbs    []Orb
}

// Orb is a healing orb in a snapshot.
type Orb struct {
	Team uint8   // who may take it, NoTeam for either
	Left float64 // how much of its time as that is left, 0 to 1
	Pos  nav.Vec
}

// Event is a sim.Event on its way to a client.
type Event struct {
	Kind  uint8
	Unit  uint16
	Src   uint16
	Arg   uint8
	Value float64
	Pos   nav.Vec
	Text  string
}

// Events are the events of one tick.
type Events struct {
	Tick uint32
	List []Event
}

// ErrShort is returned for a message that ends too early.
var ErrShort = errors.New("message cut short")

// coder reads or writes fields in turn, so that each message's layout is
// written down once.
type coder struct {
	b     []byte
	write bool
	bad   bool
}

func (c *coder) take(n int) []byte {
	if len(c.b) < n {
		c.bad = true
		c.b = nil
		return make([]byte, n)
	}
	p := c.b[:n]
	c.b = c.b[n:]
	return p
}

func (c *coder) u8(x *uint8) {
	if c.write {
		c.b = append(c.b, *x)
	} else {
		*x = c.take(1)[0]
	}
}

func (c *coder) u16(x *uint16) {
	if c.write {
		c.b = binary.LittleEndian.AppendUint16(c.b, *x)
	} else {
		*x = binary.LittleEndian.Uint16(c.take(2))
	}
}

func (c *coder) u32(x *uint32) {
	if c.write {
		c.b = binary.LittleEndian.AppendUint32(c.b, *x)
	} else {
		*x = binary.LittleEndian.Uint32(c.take(4))
	}
}

func (c *coder) f32(x *float64) {
	u := math.Float32bits(float32(*x))
	c.u32(&u)
	*x = float64(math.Float32frombits(u))
}

func (c *coder) flag(x *bool) {
	u := uint8(0)
	if *x {
		u = 1
	}
	c.u8(&u)
	*x = u != 0
}

// fix16 is a number from 0 up in 16 bits, in steps of 1/scale.
func (c *coder) fix16(x *float64, scale float64) {
	u := uint16(max(0, min(65535, math.Round(*x*scale))))
	c.u16(&u)
	*x = float64(u) / scale
}

func (c *coder) fix8(x *float64, scale float64) {
	u := uint8(max(0, min(255, math.Round(*x*scale))))
	c.u8(&u)
	*x = float64(u) / scale
}

// place is a position on the map to 1/256 of a tile.
func (c *coder) place(p *nav.Vec) {
	c.fix16(&p.X, 256)
	c.fix16(&p.Y, 256)
}

func (c *coder) exact(p *nav.Vec) {
	c.f32(&p.X)
	c.f32(&p.Y)
}

func (c *coder) angle(a *float64) {
	const k = 256 / (2 * math.Pi)
	u := uint8(int(math.Round(*a*k)) & 255)
	c.u8(&u)
	*a = float64(u) / k
}

func (c *coder) text(s *string) {
	n := uint8(min(len(*s), 255))
	c.u8(&n)
	if c.write {
		c.b = append(c.b, (*s)[:n]...)
	} else {
		*s = string(c.take(int(n)))
	}
}

// list codes a slice's length and then each of its items.
func list[T any](c *coder, l *[]T, limit int, f func(*T)) {
	n := uint16(min(len(*l), limit))
	c.u16(&n)
	if !c.write {
		if int(n) > limit || int(n) > len(c.b) { // each item is at least a byte
			c.bad = true
			return
		}
		*l = make([]T, n)
	}
	for i := range int(n) {
		f(&(*l)[i])
	}
}

func (o *SeqOrder) code(c *coder) {
	c.u32(&o.Seq)
	c.u8((*uint8)(&o.Kind))
	switch o.Kind {
	case nav.Dir, nav.Point, nav.AttackMove:
		c.exact(&o.At)
	case nav.Attack, nav.Home, nav.Mount:
		c.u16(&o.Target)
	}
}

func (m *Input) code(c *coder) {
	list(c, &m.Orders, MaxOrders, func(o *SeqOrder) { o.code(c) })
}

func (m *Cast) code(c *coder) { c.u8(&m.Slot); c.exact(&m.Aim); c.u16(&m.Target) }

func (m *PickMsg) code(c *coder) { c.u8(&m.Option); c.u8(&m.Have) }

func (m *Ping) code(c *coder) { c.u32(&m.Sent); c.u32(&m.Tick) }

func (m *Jeer) code(c *coder) { c.u8(&m.Kind) }

func (m *Call) code(c *coder) { c.u8(&m.Kind); c.exact(&m.Pos); c.u16(&m.On) }

const kindCreep = 1 // sim.Creep; sim isn't imported here

func (u *Unit) code(c *coder) {
	c.u16(&u.ID)
	kt := u.Kind&7 | u.Team<<3
	c.u8(&kt)
	u.Kind, u.Team = kt&7, kt>>3&1
	c.u8(&u.Type)
	c.place(&u.Pos)
	c.angle(&u.Face)
	c.u8(&u.Bits)
	c.u16(&u.Flags)
	if u.Kind == kindCreep {
		share := 0.0
		if u.Max > 0 {
			share = max(u.HP/u.Max, 1.0/255) // never shown empty while alive
		}
		c.fix8(&share, 255)
		if !c.write {
			u.HP, u.Max = share, 1
		}
		return
	}
	hp := math.Ceil(u.HP)
	c.fix16(&hp, 1)
	c.fix16(&u.Max, 1)
	if !c.write {
		u.HP = hp
	}
	if u.Kind == 0 {
		c.fix16(&u.Shield, 1)
		c.u8(&u.Level)
	}
}

func (s *Shot) code(c *coder) {
	c.u16(&s.ID)
	c.u8(&s.Look)
	c.u8(&s.Team)
	c.u8(&s.Hero)
	c.place(&s.Pos)
	c.angle(&s.Dir)
}

func (f *Field) code(c *coder) {
	c.u16(&f.ID)
	c.u8(&f.Team)
	c.u8(&f.Hero)
	c.u8(&f.Slot)
	c.place(&f.Pos)
	c.fix8(&f.Radius, 20)
}

func (s *Snapshot) code(c *coder) {
	c.u32(&s.Self.Ack)
	c.exact(&s.Self.Pos)
	c.f32(&s.Self.Speed)
	c.f32(&s.Self.Hold)
	c.flag(&s.Self.Alive)
	c.fix16(&s.Self.Respawn, 100)
	c.u8(&s.Self.Level)
	c.fix16(&s.Self.XP, 60000)
	c.fix8(&s.Self.Home, 255)
	c.fix8(&s.Self.Take, 255)
	c.fix8(&s.Self.Mount, 255)
	c.fix8(&s.Self.Fray, 255)
	c.u8(&s.Self.Held)
	for i := range s.Self.Ready {
		c.fix16(&s.Self.Ready[i], 100)
	}
	c.fix16(&s.Wait, 100)
	c.u32(&s.Gates)
	c.u8(&s.Exposed)
	list(c, &s.Units, 512, func(u *Unit) { u.code(c) })
	list(c, &s.Shots, 512, func(x *Shot) { x.code(c) })
	list(c, &s.Fields, 256, func(f *Field) { f.code(c) })
	list(c, &s.Points, 16, func(p *Point) { c.u8(&p.Team); c.u8(&p.By); c.fix8(&p.Share, 255); c.u16(&p.Opens) })
	list(c, &s.Spots, 16, func(p *uint8) { c.u8(p) })
	list(c, &s.Orbs, 256, func(o *Orb) { c.u8(&o.Team); c.fix8(&o.Left, 255); c.place(&o.Pos) })
}

func (m *Events) code(c *coder) {
	c.u32(&m.Tick)
	list(c, &m.List, 1024, func(e *Event) {
		c.u8(&e.Kind)
		c.u16(&e.Unit)
		c.u16(&e.Src)
		c.u8(&e.Arg)
		c.f32(&e.Value)
		c.place(&e.Pos)
		c.text(&e.Text)
	})
}

type message interface{ code(*coder) }

func typeOf(m message) byte {
	switch m.(type) {
	case *Input:
		return MsgInput
	case *Cast:
		return MsgCast
	case *PickMsg:
		return MsgPick
	case *Ping:
		return MsgPing
	case *Call:
		return MsgCall
	case *Jeer:
		return MsgJeer
	case *Events:
		return MsgEvents
	}
	panic(fmt.Sprintf("proto: no type for %T", m))
}

// Encode writes a binary message. A Ping going back has its first byte
// changed to MsgPong by the server.
func Encode(m message) []byte {
	c := &coder{write: true, b: []byte{typeOf(m)}}
	m.code(c)
	return c.b
}

// Decode reads a binary message, its type byte still in front.
func Decode(b []byte, m message) error {
	if len(b) == 0 {
		return ErrShort
	}
	c := &coder{b: b[1:]}
	m.code(c)
	if c.bad {
		return ErrShort
	}
	return nil
}

// EncodeSnapshot writes a snapshot as one or more datagrams.
func EncodeSnapshot(s *Snapshot) [][]byte {
	c := &coder{write: true}
	s.code(c)
	n := max(1, (len(c.b)+MaxPart-1)/MaxPart)
	var out [][]byte
	for i := range n {
		p := []byte{MsgSnapshot}
		p = binary.LittleEndian.AppendUint32(p, s.Tick)
		p = append(p, byte(i), byte(n))
		out = append(out, append(p, c.b[i*MaxPart:min(len(c.b), (i+1)*MaxPart)]...))
	}
	return out
}

// Joiner puts the parts of snapshots back together. Parts of an older
// snapshot than the one under way are dropped.
type Joiner struct {
	tick  uint32
	parts [][]byte
	have  int
	done  uint32
}

// Add takes a datagram and returns a snapshot once it is whole.
func (j *Joiner) Add(b []byte) (*Snapshot, error) {
	if len(b) < 7 {
		return nil, ErrShort
	}
	tick, i, n := binary.LittleEndian.Uint32(b[1:]), int(b[5]), int(b[6])
	if n == 0 || i >= n {
		return nil, ErrShort
	}
	if tick <= j.done && j.done != 0 || tick < j.tick {
		return nil, nil
	}
	if tick != j.tick || len(j.parts) != n {
		j.tick, j.parts, j.have = tick, make([][]byte, n), 0
	}
	if j.parts[i] == nil {
		j.parts[i] = b[7:]
		j.have++
	}
	if j.have < n {
		return nil, nil
	}
	j.done = tick
	s := &Snapshot{Tick: tick}
	c := &coder{b: bytes.Join(j.parts, nil)}
	j.parts = nil
	s.code(c)
	if c.bad {
		return nil, ErrShort
	}
	return s, nil
}

// EncodeJSON writes a JSON message.
func EncodeJSON(t byte, v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // our own types
	}
	return append([]byte{t}, b...)
}

// DecodeJSON reads one.
func DecodeJSON(b []byte, v any) error {
	if len(b) == 0 {
		return ErrShort
	}
	return json.Unmarshal(b[1:], v)
}

// EncodeWelcome writes a Welcome.
func EncodeWelcome(w *Welcome) []byte {
	var buf bytes.Buffer
	buf.WriteByte(MsgWelcome)
	z := gzip.NewWriter(&buf)
	if err := json.NewEncoder(z).Encode(w); err != nil {
		panic(err)
	}
	z.Close()
	return buf.Bytes()
}

// DecodeWelcome reads one.
func DecodeWelcome(b []byte) (*Welcome, error) {
	if len(b) == 0 {
		return nil, ErrShort
	}
	z, err := gzip.NewReader(bytes.NewReader(b[1:]))
	if err != nil {
		return nil, err
	}
	w := &Welcome{}
	// A small message must not unpack into all of memory: servers can be
	// other players' machines.
	if err := json.NewDecoder(io.LimitReader(z, 8<<20)).Decode(w); err != nil {
		return nil, err
	}
	return w, nil
}
