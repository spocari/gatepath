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
