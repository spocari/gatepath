package view

import (
	"testing"

	"gatepath/internal/data"
	"gatepath/internal/netclient"
	"gatepath/internal/proto"
	"gatepath/internal/sim"
)

// What a wheel shows in a direction is what sliding that way says.
func TestWheelsSayWhatTheyShow(t *testing.T) {
	for name, looks := range map[string][]pingLook{"pings": pings[:], "taunts": jeers[:]} {
		for i, p := range looks {
			w := wheel{x: p.dx * 60, y: p.dy * 60}
			if k, off := w.kind(); int(k) != i || off {
				t.Errorf("%s: sliding to %s says number %d, not %d", name, p.word, k, i)
			}
		}
	}
}

// Muting an enemy or a team mate silences them and nobody else, takes back what
// they said already, and can be undone.
func TestMute(t *testing.T) {
	ic, err := loadIcons()
	if err != nil {
		t.Fatal(err)
	}
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	w := &proto.Welcome{Seat: 0}
	for i := range 6 {
		w.Seats = append(w.Seats, proto.Seat{Team: i / 3, Hero: i, Unit: uint16(10 + i), Bot: i == 1 || i == 5})
	}
	m := &matchScene{a: &App{icons: ic, snd: &sounds{muted: true}}, c: &netclient.Client{Team: 0, Welcome: w, Set: set},
		over: -1, jeers: map[uint16]jeer{}, mutes: map[uint16]bool{}}
	for i, want := range []bool{false, true, true, true, true, true} { // not oneself
		if m.canMute(i) != want {
			t.Errorf("seat %d can be muted: %v", i, !want)
		}
	}
	say := func(k sim.EventKind, seat int) { m.event(&proto.Event{Kind: uint8(k), Unit: uint16(10 + seat)}) }
	all := func() [4]int { return [4]int{len(m.jeers), len(m.marks), len(m.nods), len(m.feed)} }
	talk := func() {
		say(sim.EvCall, 2)
		say(sim.EvAnswer, 1)
		say(sim.EvJeer, 3)
		say(sim.EvJeer, 2)
	}
	talk()
	if got := all(); got != [4]int{2, 1, 1, 4} {
		t.Fatalf("shows %v", got)
	}
	m.mute(3) // the enemy
	if got := all(); got != [4]int{1, 1, 1, 3} {
		t.Errorf("with an enemy muted it shows %v", got)
	}
	m.mute(2) // a team mate
	if got := all(); got != [4]int{0, 0, 1, 1} {
		t.Errorf("with a team mate muted too it shows %v", got)
	}
	m.mute(1)
	talk()
	if got := all(); got != [4]int{} {
		t.Errorf("the muted still say %v", got)
	}
	say(sim.EvJeer, 4)
	m.mute(3)
	say(sim.EvJeer, 3)
	if got := all(); got != [4]int{2, 0, 0, 2} {
		t.Errorf("the others say %v", got)
	}
	m.mute(0)
	m.mute(-1)
	m.mute(6)
	if len(m.mutes) != 2 {
		t.Errorf("muted: %v", m.mutes)
	}
}
