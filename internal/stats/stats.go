// Package stats keeps how matches went, for balancing: who played what, on
// which map, with which talents, and who won. It sums them up in tables, for
// each patch of the game apart (see Report and page.html).
//
// No player is named in it.
package stats

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"strings"

	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/sim"
)

// Patch is a state of the game's numbers, with what its heroes and talents
// were called: a later one may have others.
type Patch struct {
	ID     string `json:"id"` // Name, and a fingerprint of the rules, heroes, units and maps
	Name   string `json:"name"`
	Heroes []Hero `json:"heroes"`
	Maps   []Map  `json:"maps"`
}

// Hero is what a patch's hero could choose.
type Hero struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Role  string `json:"role"`
	Tiers []Tier `json:"tiers"` // in the order of their levels
}

// Tier is a choice at a level.
type Tier struct {
	Level   int      `json:"level"`
	Options []Option `json:"options"`
}

// Option is one of a Tier's.
type Option struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Text  string `json:"text"`
	Needs string `json:"needs,omitempty"` // the option it is only offered after
}

// Map is a map's name.
type Map struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// How a match came about.
const (
	Queue    = "queue"
	ARAM     = "aram" // from the queue for it
	Custom   = "custom"
	Practice = "practice"
	Bots     = "bots" // cmd/botmatch
)

// Match is one that was won.
type Match struct {
	ID      string  `json:"id"`
	Patch   string  `json:"patch"`
	Map     string  `json:"map"`
	Mode    string  `json:"mode"`
	When    int64   `json:"when"` // it ended, Unix time
	Seconds float64 `json:"seconds"`
	Winner  int     `json:"winner"`
	Seats   []Seat  `json:"seats"`
}

// Seat is a hero's part in a match.
type Seat struct {
	Team    int      `json:"team"`
	Hero    string   `json:"hero"`
	Bot     bool     `json:"bot,omitempty"`
	Left    bool     `json:"left,omitempty"` // a person's, but a bot had it at the end
	Talents []string `json:"talents"`        // in the order of the hero's Tiers
	Level   int      `json:"level"`
	Kills   int      `json:"kills"`
	Deaths  int      `json:"deaths"`
	Assists int      `json:"assists"`
	Creeps  int      `json:"creeps"`
	Damage  int      `json:"damage"`
	Healing int      `json:"healing"`
}

// PatchOf describes the game as it is.
func PatchOf(set *data.Set, maps fs.FS) (*Patch, error) {
	p := &Patch{Name: set.Patch}
	sum := sha256.New()
	b, err := json.Marshal(set)
	if err != nil {
		return nil, err
	}
	var all any
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	if b, err = json.Marshal(numbers(all)); err != nil {
		return nil, err
	}
	sum.Write(b)
	for _, id := range mapfile.List(maps) {
		m, script, err := mapfile.Load(maps, id)
		if err != nil {
			return nil, err
		}
		p.Maps = append(p.Maps, Map{id, m.Name})
		b, err := fs.ReadFile(maps, id+"/map.json")
		if err != nil {
			return nil, err
		}
		// Git may have changed the line ends.
		sum.Write([]byte(strings.ReplaceAll(string(b)+"\x00"+script+"\x00", "\r", "")))
	}
	p.ID = p.Name + "-" + hex.EncodeToString(sum.Sum(nil))[:6]
	for i := range set.Heroes {
		h := &set.Heroes[i]
		x := Hero{ID: h.ID, Name: h.Name, Role: h.Role}
		for _, t := range set.Talents(h, -1) {
			y := Tier{Level: t.Level}
			for _, o := range t.Options {
				z := Option{ID: o.ID, Name: o.Name, Text: o.Text}
				for _, u := range h.Ultimates {
					if u.Final.ID == o.ID {
						z.Needs = u.ID
					}
				}
				y.Options = append(y.Options, z)
			}
			x.Tiers = append(x.Tiers, y)
		}
		p.Heroes = append(p.Heroes, x)
	}
	return p, nil
}

// numbers leaves out of decoded JSON what doesn't change how a match goes:
// words, and what is zero, so that a field nobody uses yet makes no patch.
func numbers(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			switch k {
			case "name", "text", "model", "color":
				delete(v, k)
				continue
			}
			if x = numbers(x); x == nil {
				delete(v, k)
			} else {
				v[k] = x
			}
		}
		if len(v) == 0 {
			return nil
		}
	case []any: // places in a list count, so what is empty stays
		for i := range v {
			v[i] = numbers(v[i])
		}
		if len(v) == 0 {
			return nil
		}
	case string:
		if v == "" {
			return nil
		}
	case float64:
		if v == 0 {
			return nil
		}
	case bool:
		if !v {
			return nil
		}
	}
	return v
}

// Of is how a match stands. ID, Mode and When, and whose seats were bots',
// are for the caller to say.
func Of(w *sim.World, patch string) Match {
	m := Match{Patch: patch, Map: w.Map.ID, Seconds: w.Clock(), Winner: w.Winner}
	for _, u := range w.Heroes {
		h := u.Hero
		m.Seats = append(m.Seats, Seat{Team: u.Team, Hero: w.Data.Heroes[u.Type].ID, Talents: append([]string{}, h.Taken...),
			Level: h.Level, Kills: h.Score.Kills, Deaths: h.Score.Deaths, Assists: h.Score.Assists, Creeps: h.Score.Creeps,
			Damage: int(h.Score.Damage), Healing: int(h.Score.Healing)})
	}
	return m
}
