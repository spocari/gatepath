// Package mapfile reads maps: a map.json with tiles, lanes and structures,
// and the script that runs on it.
package mapfile

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"gatepath/internal/nav"
)

// XY is a place on the map, written [x, y] in tiles.
type XY [2]float64

// Vec is the place as a nav.Vec.
func (p XY) Vec() nav.Vec { return nav.Vec{X: p[0], Y: p[1]} }

// Lane is a way creeps walk, from team 0's core to team 1's.
type Lane struct {
	Name string `json:"name"`
	Path []XY   `json:"path"`
}

// Gatepath is a gate across a lane with the towers that hold it.
type Gatepath struct {
	Team   int    `json:"team,omitempty"`
	Lane   int    `json:"lane"`
	Gate   [4]int `json:"gate"` // x0, y0, x1, y1 in tiles, both ends included
	Towers []XY   `json:"towers"`
}

// Defender is a lane's core defender.
type Defender struct {
	Team int `json:"team,omitempty"`
	Lane int `json:"lane"`
	At   XY  `json:"at"`
}

// Point is a place to take and hold. The map's script says what for.
type Point struct {
	Name   string  `json:"name"`
	Text   string  `json:"text,omitempty"` // what holding it does, for players
	Look   string  `json:"look,omitempty"` // "cannon", or a stone if empty
	At     XY      `json:"at"`
	Radius float64 `json:"radius"`

	From float64 `json:"from,omitempty"` // seconds into the match before it can be taken
	Take float64 `json:"take,omitempty"` // seconds it takes, however many stand there; 0 is as the rules say
	// Again is for how many seconds nobody can take it once a team has. Then
	// it is nobody's. With 0 the other team can take it at once.
	Again float64 `json:"again,omitempty"`
}

// Spring is a launcher that throws a team's heroes over the map.
type Spring struct {
	Team int `json:"team,omitempty"`
	At   XY  `json:"at"`
	To   XY  `json:"to"` // where they come down
}

// View says how the client looks at the map.
type View struct {
	Turns int  `json:"turns"` // quarter turns clockwise: 0 draws lanes up the screen, 1 across it
	Flip  bool `json:"flip"`  // turn it half around for team 1, so everyone's core is at the bottom
}

// ARAM is the mode of maps for "all random, all middle": one lane, and
// everyone picks from a few heroes dealt to them.
const ARAM = "aram"

// Map is a whole map, both halves written out.
type Map struct {
	ID      string `json:"id,omitempty"`
	Name    string `json:"name"`
	Text    string `json:"text,omitempty"`
	Script  string `json:"script,omitempty"` // file next to map.json
	Mode    string `json:"mode,omitempty"`   // ARAM, or empty: any hero, and the usual queue plays it
	Night   bool   `json:"night,omitempty"`  // it is drawn dark; nothing else changes
	Look    string `json:"look,omitempty"`   // what it is built of: "clockwork", or grass and trees if empty
	Comment string `json:"comment,omitempty"`
	// Rotate says the file has only team 0's half: rows from the middle of
	// the map down, and team 0's things. Expand makes the rest.
	Rotate    bool       `json:"rotate,omitempty"`
	Tiles     []string   `json:"tiles"`
	View      View       `json:"view"`
	Spawn     XY         `json:"spawn"`
	Spawn1    XY         `json:"spawn1"`
	Lanes     []Lane     `json:"lanes"`
	Gatepaths []Gatepath `json:"gatepaths"`
	Defenders []Defender `json:"defenders"`
	Points    []Point    `json:"points,omitempty"`
	Pickups   []XY       `json:"pickups,omitempty"` // spots where pickups appear
	Springs   []Spring   `json:"springs,omitempty"`
	Core      XY         `json:"core"`
	Core1     XY         `json:"core1"`
}

// List names the maps of fsys, in alphabetical order.
func List(fsys fs.FS) (ids []string) {
	ds, _ := fs.ReadDir(fsys, ".")
	for _, d := range ds {
		if _, err := fs.Stat(fsys, path.Join(d.Name(), "map.json")); err == nil {
			ids = append(ids, d.Name())
		}
	}
	return ids
}

// Load reads the map in folder id of fsys and its script's text.
func Load(fsys fs.FS, id string) (*Map, string, error) {
	if id == "" || strings.ContainsAny(id, `/\.`) {
		return nil, "", fmt.Errorf("map name %q", id)
	}
	b, err := fs.ReadFile(fsys, path.Join(id, "map.json"))
	if err != nil {
		return nil, "", err
	}
	m, err := Parse(b)
	if err != nil {
		return nil, "", fmt.Errorf("map %s: %w", id, err)
	}
	m.ID = id
	script := ""
	if m.Script != "" {
		if m.Script != path.Base(m.Script) {
			return nil, "", fmt.Errorf("map %s: script %q must be a file next to map.json", id, m.Script)
		}
		s, err := fs.ReadFile(fsys, path.Join(id, m.Script))
		if err != nil {
			return nil, "", err
		}
		script = string(s)
	}
	return m, script, nil
}

// Parse reads a map.json, expands it and checks it.
func Parse(b []byte) (*Map, error) {
	m := &Map{}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.DisallowUnknownFields()
	if err := d.Decode(m); err != nil {
		return nil, err
	}
	m.expand()
	return m, m.Check()
}

func (m *Map) expand() {
	if !m.Rotate {
		return
	}
	m.Rotate, m.Comment = false, ""
	n := len(m.Tiles)
	if n == 0 {
		return
	}
	w, h := len(m.Tiles[0]), 2*n
	rows := make([]string, 0, h)
	for i := n - 1; i >= 0; i-- {
		r := []byte(m.Tiles[i])
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		rows = append(rows, string(r))
	}
	m.Tiles = append(rows, m.Tiles...)
	turn := func(p XY) XY { return XY{float64(w) - p[0], float64(h) - p[1]} }
	lane := func(l int) int { return len(m.Lanes) - 1 - l }
	for _, g := range m.Gatepaths {
		o := Gatepath{Team: 1, Lane: lane(g.Lane)}
		o.Gate = [4]int{w - 1 - g.Gate[2], h - 1 - g.Gate[3], w - 1 - g.Gate[0], h - 1 - g.Gate[1]}
		for _, t := range g.Towers {
			o.Towers = append(o.Towers, turn(t))
		}
		m.Gatepaths = append(m.Gatepaths, o)
	}
	for _, d := range m.Defenders {
		m.Defenders = append(m.Defenders, Defender{Team: 1, Lane: lane(d.Lane), At: turn(d.At)})
	}
	for _, p := range m.Points {
		if o := turn(p.At); o.Vec().Dist(p.At.Vec()) > 0.1 { // not the one in the middle
			p.At = o
			m.Points = append(m.Points, p)
		}
	}
	for _, p := range m.Pickups {
		if o := turn(p); o.Vec().Dist(p.Vec()) > 0.1 {
			m.Pickups = append(m.Pickups, o)
		}
	}
	for _, s := range m.Springs {
		m.Springs = append(m.Springs, Spring{Team: 1, At: turn(s.At), To: turn(s.To)})
	}
	m.Spawn1, m.Core1 = turn(m.Spawn), turn(m.Core)
}

// Check looks for mistakes in the map. Clients run it on what a server sends.
func (m *Map) Check() error {
	g, err := m.Grid()
	if err != nil {
		return err
	}
	if m.Look != "" && m.Look != "clockwork" {
		return fmt.Errorf("look %q", m.Look)
	}
	if m.Mode != "" && m.Mode != ARAM {
		return fmt.Errorf("mode %q", m.Mode)
	}
	if len(m.Lanes) == 0 || len(m.Gatepaths) > 32 {
		return fmt.Errorf("%d lanes and %d gatepaths; need a lane, and at most 32 gatepaths", len(m.Lanes), len(m.Gatepaths))
	}
	for t, p := range []XY{m.Spawn, m.Spawn1} {
		if !g.Fits(t, p.Vec()) {
			return fmt.Errorf("team %d's spawn %v is not on open ground", t, p)
		}
	}
	for i := range g.Gates {
		g.Gates[i].Open = true
	}
	for i, l := range m.Lanes {
		if len(l.Path) < 2 {
			return fmt.Errorf("lane %d has no path", i)
		}
		for j, p := range l.Path {
			if !g.Fits(0, p.Vec()) {
				return fmt.Errorf("lane %d point %d %v is not on open ground", i, j, p)
			}
			if j > 0 {
				// With every gate open there must be a way along the lane.
				way := g.Path(0, l.Path[j-1].Vec(), p.Vec())
				if len(way) == 0 || way[len(way)-1].Dist(p.Vec()) > 0.01 {
					return fmt.Errorf("lane %d: no way from %v to %v", i, l.Path[j-1], p)
				}
			}
		}
	}
	for _, gp := range m.Gatepaths {
		if gp.Lane < 0 || gp.Lane >= len(m.Lanes) || gp.Team < 0 || gp.Team > 1 || len(gp.Towers) == 0 {
			return fmt.Errorf("gatepath %+v", gp)
		}
	}
	if len(m.Points) > 16 {
		return fmt.Errorf("%d points; the most is 16", len(m.Points))
	}
	for _, p := range m.Points {
		if p.Radius <= 0 || p.Radius > 10 || !g.Fits(0, p.At.Vec()) {
			return fmt.Errorf("point %q at %v, radius %g", p.Name, p.At, p.Radius)
		}
		if p.Look != "" && p.Look != "cannon" {
			return fmt.Errorf("point %q: look %q", p.Name, p.Look)
		}
		if min(p.From, p.Take, p.Again) < 0 || max(p.From, p.Take, p.Again) > 3600 {
			return fmt.Errorf("point %q: from %g, take %g and again %g must be from 0 to 3600", p.Name, p.From, p.Take, p.Again)
		}
	}
	if len(m.Pickups) > 16 {
		return fmt.Errorf("%d spots for pickups; the most is 16", len(m.Pickups))
	}
	for _, p := range m.Pickups {
		if !g.Fits(0, p.Vec()) {
			return fmt.Errorf("the spot for pickups %v is not on open ground", p)
		}
	}
	if len(m.Springs) > 16 {
		return fmt.Errorf("%d springs; the most is 16", len(m.Springs))
	}
	for _, s := range m.Springs {
		if s.Team < 0 || s.Team > 1 || !g.Fits(s.Team, s.At.Vec()) || !g.Fits(s.Team, s.To.Vec()) || s.At == s.To {
			return fmt.Errorf("spring %+v must go from open ground to open ground", s)
		}
	}
	for t := range 2 {
		n := 0
		for _, d := range m.Defenders {
			if d.Team == t {
				n++
			}
		}
		if n == 0 {
			return fmt.Errorf("team %d has no core defender", t)
		}
	}
	return nil
}

// Grid makes the map's tiles, with its gates shut, in the order of
// Gatepaths.
func (m *Map) Grid() (*nav.Grid, error) {
	g, err := nav.ParseTiles(m.Tiles)
	if err != nil {
		return nil, err
	}
	for _, gp := range m.Gatepaths {
		g.AddGate(gp.Team, gp.Gate[0], gp.Gate[1], gp.Gate[2], gp.Gate[3])
	}
	return g, nil
}
