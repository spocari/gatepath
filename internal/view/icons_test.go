package view

import (
	"reflect"
	"strings"
	"testing"

	"gatepath/assets"
	"gatepath/internal/data"
)

// Everything the data can put on screen has a picture.
func TestIcons(t *testing.T) {
	ic, err := loadIcons()
	if err != nil {
		t.Fatal(err)
	}
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	need := func(what, icon string) {
		if ic.src[icon] == nil {
			t.Errorf("%s: no icon %q", what, icon)
		}
	}
	for i := range set.Heroes {
		h := &set.Heroes[i]
		need(h.ID, h.ID)
		need(h.ID, roles[h.Role])
		for _, a := range h.Abilities {
			need(h.ID, a.ID)
		}
		us := append([]data.Upgrade{h.Feature}, h.Ultimates[0].Final, h.Ultimates[1].Final)
		for _, tier := range h.Tiers {
			us = append(us, tier...)
		}
		for _, u := range h.Ultimates {
			need(h.ID, u.ID)
		}
		for i := range us {
			base, _, cs := ic.about(h, -1, &us[i])
			need(us[i].ID, base)
			if len(cs) == 0 {
				t.Errorf("%s: nothing says what it changes", us[i].ID)
			}
			for _, c := range cs {
				need(us[i].ID, "b-"+c.kind)
			}
			if q := us[i].Quest; q != nil {
				need(us[i].ID, counts[q.Count])
			}
		}
	}
	if len(set.Pickups) == 0 {
		t.Error("no pickups")
	}
	for _, p := range set.Pickups {
		need("pickup", p.ID)
	}
	for i := range set.Units {
		need("unit", ic.ofUnit(&set.Units[i]))
	}
	for _, n := range blowIcons {
		need("recap", n)
	}
	for _, n := range refusals {
		need("refusal", n)
	}
	for _, n := range []string{"stone", "cannon", "spring", "orb", "aram", "map", "dice", "gate", "recall", "mount"} {
		need("maps", n)
	}
	for _, n := range []string{"party", "befriend", "more"} {
		need("friends", n)
	}
	for _, n := range []string{"film", "open", "save", "pause", "go"} {
		need("replays", n)
	}
	for _, p := range jeers {
		need("taunt", p.icon)
	}
	for _, p := range pings {
		need("ping", p.icon)
		if _, err := assets.FS.ReadFile("sfx_" + p.sound + ".it"); err != nil {
			t.Error(err)
		}
	}
}

// Every effect there is has a badge, whoever comes to use it.
func TestBadges(t *testing.T) {
	ic, err := loadIcons()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []any{data.Effect{}, data.Ability{}, data.Stats{}} {
		for f := range reflect.TypeOf(x).Fields() {
			if k := f.Type.Kind(); k != reflect.Float64 && k != reflect.Int && k != reflect.Bool {
				continue
			}
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if ic.src["b-"+badge(name)] == nil {
				t.Errorf("%T.%s has no badge", x, name)
			}
		}
	}
}

func TestChanges(t *testing.T) {
	yes := true
	for _, c := range []struct {
		mods []data.Mod
		want string
	}{
		{[]data.Mod{{Path: "cooldown", Add: -3}}, "cooldown -3s"},
		{[]data.Mod{{Path: "cooldown", Mul: 0.75}}, "cooldown -25%"},
		{[]data.Mod{{Path: "every", Mul: 0.8}}, "attackspeed +25%"},
		{[]data.Mod{{Path: "caster.0.dur", Add: 2}, {Path: "caster.0.mitigate", Add: 0.1}}, "mitigate +10%, duration +2s"},
		{[]data.Mod{{Path: "foe", Effect: &data.Effect{Burn: 20, Dur: 3}}}, "burn +20/s"},
		{[]data.Mod{{Path: "armor", Add: 25}, {Path: "ward", Add: 25}}, "mitigate +25"},
		{[]data.Mod{{Path: "pierce", Set: &yes}}, "pierce"},
	} {
		var got []string
		for _, x := range changes(c.mods) {
			got = append(got, strings.TrimSpace(x.kind+" "+x.by))
		}
		if s := strings.Join(got, ", "); s != c.want {
			t.Errorf("got %q, want %q", s, c.want)
		}
	}
}
