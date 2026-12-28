package data

import "slices"

// Talent is what a hero chooses at one level.
type Talent struct {
	Level   int
	Options []Upgrade
}

// Talents lists a hero's choices in the order of their levels, which is the
// order they are made in. ult is the ultimate picked, 0 or 1. Before that,
// -1, the last level offers what either of them could.
func (s *Set) Talents(h *Hero, ult int) []Talent {
	var out []Talent
	for i, l := range s.Rules.ImproveLevels {
		out = append(out, Talent{l, h.Tiers[i]})
	}
	pick, last := Talent{Level: s.Rules.UltimateLevel}, Talent{Level: s.Rules.FinalLevel}
	for i, u := range h.Ultimates {
		pick.Options = append(pick.Options, Upgrade{ID: u.ID, Name: u.Name, Text: u.Text})
		if ult < 0 || ult == i {
			last.Options = append(last.Options, u.Final)
		}
	}
	last.Options = append(last.Options, h.Feature)
	out = append(out, pick, last)
	slices.SortStableFunc(out, func(a, b Talent) int { return a.Level - b.Level })
	return out
}
