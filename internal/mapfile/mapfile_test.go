package mapfile

import (
	"io/fs"
	"slices"
	"testing"

	"gatepath/maps"
)

func TestMaps(t *testing.T) {
	ds, err := fs.ReadDir(maps.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		m, script, err := Load(maps.FS, d.Name())
		if err != nil {
			t.Errorf("%s: %v", d.Name(), err)
			continue
		}
		if script == "" {
			t.Errorf("%s: no script", d.Name())
		}
		// The rules every lane of the game's own maps follows.
		for team := range 2 {
			for lane := range m.Lanes {
				gates := 0
				for _, g := range m.Gatepaths {
					if g.Team == team && g.Lane == lane {
						gates++
						if len(g.Towers) != 2 {
							t.Errorf("%s: gatepath with %d towers", m.ID, len(g.Towers))
						}
					}
				}
				if gates != 2 {
					t.Errorf("%s: team %d lane %d has %d gatepaths", m.ID, team, lane, gates)
				}
			}
		}
	}
}

// With its gates shut, neither team can walk into the other's ground.
func TestGatesSealTheMap(t *testing.T) {
	for _, id := range List(maps.FS) {
		m, _, err := Load(maps.FS, id)
		if err != nil {
			t.Fatal(err)
		}
		g, _ := m.Grid()
		top, bottom := g.H, 0 // the rows between the outermost gates
		for _, gp := range m.Gatepaths {
			if gp.Team == 0 {
				top = min(top, gp.Gate[1])
			} else {
				bottom = max(bottom, gp.Gate[3]+1)
			}
		}
		way := g.Path(1, m.Spawn1.Vec(), m.Spawn.Vec())
		if end := way[len(way)-1]; end.Y > float64(top) {
			t.Errorf("%s: team 1 walked to %v past shut gates", id, end)
		}
		way = g.Path(0, m.Spawn.Vec(), m.Spawn1.Vec())
		if end := way[len(way)-1]; end.Y < float64(bottom) {
			t.Errorf("%s: team 0 walked to %v past shut gates", id, end)
		}
		// Both teams get to everything there is to take with the gates shut.
		if len(m.Pickups) == 0 {
			t.Errorf("%s: no spots for pickups", id)
		}
		take := slices.Clone(m.Pickups)
		for _, p := range m.Points {
			take = append(take, p.At)
		}
		for _, p := range take {
			for team, from := range []XY{m.Spawn, m.Spawn1} {
				way := g.Path(team, from.Vec(), p.Vec())
				if len(way) == 0 || way[len(way)-1].Dist(p.Vec()) > 0.01 {
					t.Errorf("%s: team %d can't get to %v", id, team, p)
				}
			}
		}
	}
}
