package data

import "testing"

func TestLoad(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	roles := map[string]int{}
	for _, h := range s.Heroes {
		roles[h.Role]++
	}
	for _, r := range []string{"tank", "support", "damage"} {
		if roles[r] == 0 {
			t.Errorf("no %s", r)
		}
	}
}

func TestKitIsACopy(t *testing.T) {
	s, _ := Load()
	h := &s.Heroes[s.Hero("cinder")]
	k := NewKit(h)
	before := h.Abilities[0].Foe[0].Damage
	if err := k.Apply(Mod{Slot: 0, Path: "foe.0.damage", Add: 50}); err != nil {
		t.Fatal(err)
	}
	if got := k.Abilities[0].Foe[0].Damage; got != before+50 {
		t.Errorf("upgraded damage %g", got)
	}
	if h.Abilities[0].Foe[0].Damage != before {
		t.Error("the upgrade changed the hero for everyone")
	}
	for _, p := range []string{"nope", "foe.9.damage", "cooldown.x", "foe"} {
		if k.Apply(Mod{Slot: 0, Path: p}) == nil {
			t.Errorf("path %q accepted", p)
		}
	}
}

func TestTalents(t *testing.T) {
	s, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	h := &s.Heroes[0]
	levels := []int{2, 4, 6, 8, 10, 12}
	for ult, want := range map[int]int{-1: 3, 0: 2, 1: 2} {
		ts := s.Talents(h, ult)
		if len(ts) != len(levels) {
			t.Fatalf("%d choices", len(ts))
		}
		for i, x := range ts {
			if x.Level != levels[i] {
				t.Errorf("choice %d is at level %d", i, x.Level)
			}
		}
		if n := len(ts[5].Options); n != want || ult >= 0 && ts[5].Options[0].ID != h.Ultimates[ult].Final.ID {
			t.Errorf("with ultimate %d, %d options at the end", ult, n)
		}
	}
}

func TestBadPickups(t *testing.T) {
	for name, spoil := range map[string]func(*Pickup){
		"shape":        func(p *Pickup) { p.Shape = "bolt" },
		"summon":       func(p *Pickup) { p.Summon = &Summon{Unit: "tower", Count: 1, Life: 1} },
		"life":         func(p *Pickup) { p.Summon = &Summon{Unit: "golem", Count: 1} },
		"radius":       func(p *Pickup) { p.Radius, p.Friend = 0, []Effect{{Heal: 1}} },
		"both effects": func(p *Pickup) { p.Radius, p.Friend, p.Caster = 1, []Effect{{Heal: 1}}, []Effect{{Heal: 1}} },
	} {
		s, err := Load()
		if err != nil {
			t.Fatal(err)
		}
		spoil(&s.Pickups[0])
		if s.Check() == nil {
			t.Errorf("a wrong %s is let through", name)
		}
	}
}
