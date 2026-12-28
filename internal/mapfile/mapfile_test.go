package mapfile

import (
	"io/fs"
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
		// The rules every lane follows unless the map says otherwise.
		if m.ID == maps.Default {
			for team := range 2 {
				for lane := range m.Lanes {
					gates := 0
					for _, g := range m.Gatepaths {
						if g.Team == team && g.Lane == lane {
							gates++
							if len(g.Towers) != 2 {
								t.Errorf("gatepath with %d towers", len(g.Towers))
							}
						}
					}
					if gates != 2 {
						t.Errorf("team %d lane %d has %d gatepaths", team, lane, gates)
					}
				}
			}
		}
	}
}

// With its gates shut, neither team can walk into the other's ground.
func TestGatesSealTheMap(t *testing.T) {
	m, _, err := Load(maps.FS, maps.Default)
	if err != nil {
		t.Fatal(err)
	}
	g, _ := m.Grid()
	way := g.Path(1, m.Spawn1.Vec(), m.Spawn.Vec())
	if end := way[len(way)-1]; end.Y > 52 {
		t.Errorf("team 1 walked to %v past shut gates", end)
	}
	way = g.Path(0, m.Spawn.Vec(), m.Spawn1.Vec())
	if end := way[len(way)-1]; end.Y < 28 {
		t.Errorf("team 0 walked to %v past shut gates", end)
	}
}
