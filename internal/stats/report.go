package stats

import (
	"cmp"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

// Filter is which matches and heroes to sum up. What is empty takes all.
type Filter struct {
	Patch, Map, Mode string
	Who              string // "people" or "bots"
}

// Tally is how often something was played and won.
type Tally struct {
	N int `json:"n"`
	W int `json:"w"`
}

func (t *Tally) add(won bool) {
	t.N++
	if won {
		t.W++
	}
}

// Report is what the page shows. Rates are left to the page.
type Report struct {
	Patches []PatchRow `json:"patches"` // the latest first
	Patch   string     `json:"patch"`   // the one summed up, empty for all
	Heroes  []Hero     `json:"heroes"`  // those there were in it,
	Every   []Hero     `json:"every"`   // and in any patch
	Maps    []MapRow   `json:"maps"`
	Matches int        `json:"matches"`
	Rows    []HeroRow  `json:"rows"`
	Talents []TalRow   `json:"talents"`
	Builds  []BuildRow `json:"builds"`
	Cut     int        `json:"cut"` // builds that were left out
}

// PatchRow sums a patch up, by the other filters.
type PatchRow struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	First   int64             `json:"first"`
	Last    int64             `json:"last"`
	Matches int               `json:"matches"`
	Seconds float64           `json:"seconds"` // of all of them
	Seats   int               `json:"seats"`
	Heroes  map[string]*Tally `json:"heroes"`
	Talents map[string]*Taken `json:"talents"` // by hero/talent
}

// Taken is how often a talent was taken, and by how many of those who chose
// where it was on offer.
type Taken struct {
	Tally
	Of Tally `json:"of"`
}

// MapRow sums up a map.
type MapRow struct {
	Map
	Matches int     `json:"matches"`
	Seconds float64 `json:"seconds"`
	First   int     `json:"first"` // won by team 0
	Short   float64 `json:"short"` // a tenth are shorter,
	Long    float64 `json:"long"`  // a tenth longer
	all     []float64
}

// HeroRow sums up a hero.
type HeroRow struct {
	ID string `json:"id"`
	Tally
	Level   int               `json:"level"`
	Kills   int               `json:"kills"`
	Deaths  int               `json:"deaths"`
	Assists int               `json:"assists"`
	Creeps  int               `json:"creeps"`
	Damage  int               `json:"damage"`
	Healing int               `json:"healing"`
	Seconds float64           `json:"seconds"`
	Maps    map[string]*Tally `json:"maps"`
	With    map[string]*Tally `json:"with"`
	Against map[string]*Tally `json:"against"`
}

// TalRow sums up a talent.
type TalRow struct {
	Hero string `json:"hero"`
	ID   string `json:"id"`
	Taken
	Maps map[string]*Taken `json:"maps"`
}

// BuildRow sums up a hero's talents taken together.
type BuildRow struct {
	Hero    string   `json:"hero"`
	Talents []string `json:"talents"`
	Tally
}

const mostBuilds = 1500

func at[K comparable, V any](m map[K]*V, k K) *V {
	v := m[k]
	if v == nil {
		v = new(V)
		m[k] = v
	}
	return v
}

// Report sums matches up.
func (s *Store) Report(f Filter) *Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.report(f)
}

func (s *Store) report(f Filter) *Report {
	r := &Report{Patch: f.Patch}
	patches := map[string]*PatchRow{}
	for _, p := range s.patches {
		patches[p.ID] = &PatchRow{ID: p.ID, Name: p.Name, Heroes: map[string]*Tally{}, Talents: map[string]*Taken{}}
	}
	// Names from the latest patch that has them. Every hero and talent gets a
	// row, or nobody would see what is never picked.
	maps, heroes, tals, builds := map[string]*MapRow{}, map[string]*HeroRow{}, map[string]*TalRow{}, map[string]*BuildRow{}
	for _, p := range slices.Backward(s.patches) {
		for _, m := range p.Maps {
			if maps[m.ID] == nil {
				maps[m.ID] = &MapRow{Map: m}
			}
		}
		for _, h := range p.Heroes {
			r.Every = h.join(r.Every)
			if f.Patch != "" && f.Patch != p.ID {
				continue
			}
			r.Heroes = h.join(r.Heroes)
			if heroes[h.ID] == nil {
				heroes[h.ID] = &HeroRow{ID: h.ID, Maps: map[string]*Tally{}, With: map[string]*Tally{}, Against: map[string]*Tally{}}
			}
			for _, t := range h.Tiers {
				for _, o := range t.Options {
					if k := h.ID + "/" + o.ID; tals[k] == nil {
						tals[k] = &TalRow{Hero: h.ID, ID: o.ID, Maps: map[string]*Taken{}}
					}
				}
			}
		}
	}
	tiers := map[string][]Tier{} // by patch and hero
	for _, p := range s.patches {
		for _, h := range p.Heroes {
			tiers[p.ID+"/"+h.ID] = h.Tiers
		}
	}

	for i := range s.matches {
		m := &s.matches[i]
		pr := patches[m.Patch]
		if pr.First == 0 || m.When < pr.First {
			pr.First = m.When
		}
		pr.Last = max(pr.Last, m.When)
		if f.Map != "" && m.Map != f.Map || f.Mode != "" && m.Mode != f.Mode {
			continue
		}
		here, any := f.Patch == "" || f.Patch == m.Patch, false
		for j := range m.Seats {
			t := &m.Seats[j]
			if f.Who == "people" && (t.Bot || t.Left) || f.Who == "bots" && !t.Bot {
				continue
			}
			any = true
			won := t.Team == m.Winner
			pr.Seats++
			at(pr.Heroes, t.Hero).add(won)
			key := m.Patch + "/" + t.Hero
			var row *HeroRow
			if here {
				if row = heroes[t.Hero]; row == nil {
					continue // a file somebody wrote by hand
				}
				row.add(won)
				row.Level += t.Level
				row.Kills += t.Kills
				row.Deaths += t.Deaths
				row.Assists += t.Assists
				row.Creeps += t.Creeps
				row.Damage += t.Damage
				row.Healing += t.Healing
				row.Seconds += m.Seconds
				at(row.Maps, m.Map).add(won)
				for k := range m.Seats {
					if o := &m.Seats[k]; o.Team != t.Team {
						at(row.Against, o.Hero).add(won)
					} else if k != j {
						at(row.With, o.Hero).add(won)
					}
				}
				b := builds[t.Hero+" "+strings.Join(t.Talents, " ")]
				if b == nil {
					b = &BuildRow{Hero: t.Hero, Talents: t.Talents}
					builds[t.Hero+" "+strings.Join(t.Talents, " ")] = b
				}
				b.add(won)
			}
			for i, id := range t.Talents {
				if i >= len(tiers[key]) {
					break
				}
				for _, opt := range tiers[key][i].Options {
					o := opt.ID
					if n := opt.Needs; n != "" && !slices.Contains(t.Talents, n) {
						continue // not on offer to them
					}
					count := func(x *Taken) {
						x.Of.add(won)
						if o == id {
							x.add(won)
						}
					}
					count(at(pr.Talents, t.Hero+"/"+o))
					if x := tals[t.Hero+"/"+o]; here && x != nil {
						count(&x.Taken)
						count(at(x.Maps, m.Map))
					}
				}
			}
		}
		if !any {
			continue
		}
		pr.Matches++
		pr.Seconds += m.Seconds
		if here {
			r.Matches++
			mr := at(maps, m.Map)
			mr.ID = m.Map
			mr.Matches++
			mr.Seconds += m.Seconds
			mr.all = append(mr.all, m.Seconds)
			if m.Winner == 0 {
				mr.First++
			}
		}
	}

	for _, p := range patches {
		r.Patches = append(r.Patches, *p)
	}
	slices.SortFunc(r.Patches, func(a, b PatchRow) int { return cmp.Or(cmp.Compare(b.First, a.First), cmp.Compare(a.ID, b.ID)) })
	for _, m := range maps {
		if n := len(m.all); n > 0 {
			slices.Sort(m.all)
			m.Short, m.Long = m.all[n/10], m.all[n-1-n/10]
		}
		r.Maps = append(r.Maps, *m)
	}
	slices.SortFunc(r.Maps, func(a, b MapRow) int { return cmp.Compare(a.ID, b.ID) })
	for i := range r.Heroes {
		h := &r.Heroes[i]
		r.Rows = append(r.Rows, *heroes[h.ID])
		for _, t := range h.Tiers {
			for _, o := range t.Options {
				r.Talents = append(r.Talents, *tals[h.ID+"/"+o.ID])
			}
		}
	}
	for _, b := range builds {
		r.Builds = append(r.Builds, *b)
	}
	slices.SortFunc(r.Builds, func(a, b BuildRow) int {
		return cmp.Or(cmp.Compare(b.N, a.N), cmp.Compare(a.Hero, b.Hero), slices.Compare(a.Talents, b.Talents))
	})
	if len(r.Builds) > mostBuilds {
		r.Cut = len(r.Builds) - mostBuilds
		r.Builds = r.Builds[:mostBuilds]
	}
	return r
}

// join adds a hero to those of later patches, whose names stand.
func (h Hero) join(to []Hero) []Hero {
	i := slices.IndexFunc(to, func(x Hero) bool { return x.ID == h.ID })
	if i < 0 {
		i = len(to)
		to = append(to, Hero{ID: h.ID, Name: h.Name, Role: h.Role})
	}
	for _, t := range h.Tiers {
		to[i].tier(t)
	}
	return to
}

// tier adds a tier's options to those of the same level that aren't there
// yet: over all patches a talent may have come, gone or moved.
func (h *Hero) tier(t Tier) {
	has := func(id string) bool {
		return slices.ContainsFunc(h.Tiers, func(x Tier) bool {
			return slices.ContainsFunc(x.Options, func(o Option) bool { return o.ID == id })
		})
	}
	i := slices.IndexFunc(h.Tiers, func(x Tier) bool { return x.Level == t.Level })
	if i < 0 {
		i = len(h.Tiers)
		h.Tiers = append(h.Tiers, Tier{Level: t.Level})
	}
	for _, o := range t.Options {
		if !has(o.ID) {
			h.Tiers[i].Options = append(h.Tiers[i].Options, o)
		}
	}
}

//go:embed page.html
var page []byte

// Routes adds the page and what it asks for to a server.
func (s *Store) Routes(mux *http.ServeMux) {
	mux.HandleFunc("GET /balance", func(w http.ResponseWriter, _ *http.Request) {
		h := w.Header()
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /balance/data", s.serveData)
}

func (s *Store) serveData(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	b, err := s.answer(Filter{q.Get("patch"), q.Get("map"), q.Get("mode"), q.Get("who")})
	if err != nil {
		http.Error(w, "the matches can't be read", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Vary", "Accept-Encoding")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		_, _ = w.Write(b)
		return
	}
	h.Set("Content-Encoding", "gzip")
	z := gzip.NewWriter(w)
	_, _ = z.Write(b)
	_ = z.Close()
}

// answer is a report as JSON. Until there is another match it is made once.
func (s *Store) answer(f Filter) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.catchUp(); err != nil {
		return nil, err
	}
	if f.Patch == "latest" { // the one played last
		f.Patch = ""
		if n := len(s.matches); n > 0 {
			f.Patch = s.matches[n-1].Patch
		}
	}
	// What there is none of finds nothing, and mustn't fill the memory.
	known := func(have bool, what *string) {
		if *what != "" && !have {
			*what = "?"
		}
	}
	known(s.byID[f.Patch] != nil, &f.Patch)
	known(slices.ContainsFunc(s.patches, func(p *Patch) bool {
		return slices.ContainsFunc(p.Maps, func(m Map) bool { return m.ID == f.Map })
	}), &f.Map)
	known(slices.Contains([]string{Queue, ARAM, Custom, Practice, Bots}, f.Mode), &f.Mode)
	known(f.Who == "people" || f.Who == "bots", &f.Who)
	if b := s.reports[f]; b != nil {
		return b, nil
	}
	b, err := json.Marshal(s.report(f))
	if err != nil {
		return nil, err
	}
	if len(s.reports) >= 64 {
		clear(s.reports)
	}
	s.reports[f] = b
	return b, nil
}
