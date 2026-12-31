// Command botmatch plays bot matches as fast as the machine can and sums
// them up, to see what a change to the numbers does.
//
//	go run ./cmd/botmatch -n 40
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"time"

	"gatepath/internal/bot"
	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/script"
	"gatepath/internal/sim"
	"gatepath/internal/stats"
	"gatepath/maps"
)

func main() {
	n := flag.Int("n", 24, "matches to play")
	name := flag.String("map", maps.Default, "map")
	seed := flag.Uint64("seed", 1, "first seed")
	only := flag.String("heroes", "", "ids of those who play, with commas between; empty for everyone. One of each role gives both teams the same, which shows whether a side has it easier")
	both := flag.Bool("both", false, "play each pair of teams twice, with sides swapped the second time")
	record := flag.String("record", "", "file to add the matches to, for the lobby's page /balance: its matches.jsonl")
	flag.Parse()
	set, err := data.Load()
	if err != nil {
		log.Fatal(err)
	}
	var in []int
	for i := range set.Heroes {
		if *only == "" || slices.Contains(strings.Split(*only, ","), set.Heroes[i].ID) {
			in = append(in, i)
		}
	}
	if len(in) == 0 {
		log.Fatalf("no hero is called any of %q", *only)
	}
	m, src, err := mapfile.Load(maps.FS, *name)
	if err != nil {
		log.Fatal(err)
	}
	out := make([]*sim.World, *n)
	var wg sync.WaitGroup
	slots := make(chan bool, 8)
	for i := range out {
		wg.Add(1)
		slots <- true
		go func() {
			defer func() { <-slots; wg.Done() }()
			from := *seed + uint64(i)
			if *both {
				from = *seed + uint64(i/2)
			}
			seats := draw(set, in, from)
			if *both && i%2 == 1 {
				k := set.Rules.TeamSize
				for j := range k {
					seats[j].Hero, seats[j+k].Hero = seats[j+k].Hero, seats[j].Hero
				}
			}
			out[i] = play(set, m, src, seats, *seed+uint64(i))
		}()
	}
	wg.Wait()

	if *record != "" {
		if err := keep(*record, set, out, *seed); err != nil {
			log.Fatal(err)
		}
	}

	wins, mins := [3]int{}, []float64{}
	type sum struct {
		n, won, k, d, a, lvl, own, dmg, heal float64
	}
	sums := make([]sum, len(set.Heroes))
	for _, w := range out {
		wins[w.Winner+1]++
		mins = append(mins, w.Time/60)
		for _, u := range w.Heroes {
			s, h := &sums[u.Type], u.Hero
			s.n++
			if u.Team == w.Winner {
				s.won++
			}
			s.k += float64(h.Score.Kills)
			s.d += float64(h.Score.Deaths)
			s.a += float64(h.Score.Assists)
			s.lvl += float64(h.Level)
			s.own += 100 * h.XPOwn / h.XPAll
			s.dmg += h.Score.Damage
			s.heal += h.Score.Healing
		}
	}
	slices.Sort(mins)
	fmt.Printf("%d matches: %d won by team 0, %d by team 1, %d unfinished after an hour\n", *n, wins[1], wins[2], wins[0])
	fmt.Printf("minutes: shortest %.1f, middle %.1f, longest %.1f\n", mins[0], mins[len(mins)/2], mins[len(mins)-1])
	for i, s := range sums {
		if s.n == 0 {
			continue
		}
		each := max(s.n, 1)
		fmt.Printf("%-8s %3.0f played  won %2.0f%%  level %.1f  own xp %.0f%%  kills %.1f  deaths %.1f  assists %.1f  damage %.0f  healing %.0f\n",
			set.Heroes[i].Name, s.n, 100*s.won/each, s.lvl/each, s.own/each, s.k/each, s.d/each, s.a/each, s.dmg/each, s.heal/each)
	}
}

// keep adds matches to a stats file. The same match played again, by the
// same bots with the same seed and numbers, is there already.
func keep(path string, set *data.Set, ws []*sim.World, seed uint64) error {
	s, err := stats.Open(path)
	if err != nil {
		return err
	}
	p, err := stats.PatchOf(set, maps.FS)
	if err != nil {
		return err
	}
	var ms []stats.Match
	for i, w := range ws {
		m := stats.Of(w, p.ID)
		m.ID, m.Mode, m.When = fmt.Sprint("bots-", m.Map, "-", seed+uint64(i)), stats.Bots, time.Now().Unix()
		for j := range m.Seats {
			m.Seats[j].Bot = true
			m.ID += "-" + m.Seats[j].Hero
		}
		ms = append(ms, m)
	}
	return s.Add(p, ms...)
}

// draw gives both teams a hero of each role, by chance.
func draw(set *data.Set, in []int, seed uint64) (seats []sim.Seat) {
	r := rand.New(rand.NewPCG(seed, 2))
	order := slices.Clone(in)
	r.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	for team := range 2 {
		roles := map[string]bool{}
		for range set.Rules.TeamSize {
			best := -1
			for _, i := range order {
				if h := &set.Heroes[i]; !roles[h.Role] && (best < 0 || r.IntN(2) == 0) {
					best = i
				}
			}
			if best < 0 {
				best = order[0]
			}
			roles[set.Heroes[best].Role] = true
			seats = append(seats, sim.Seat{Team: team, Hero: best})
		}
	}
	return seats
}

func play(set *data.Set, m *mapfile.Map, src string, seats []sim.Seat, seed uint64) *sim.World {
	w, err := sim.New(set, m, seats, seed)
	if err != nil {
		log.Fatal(err)
	}
	bots := make([]bot.Brain, len(seats))
	for i := range bots {
		bots[i].Seat = i
	}
	e, err := script.New(w, m.Script, src, func(s string) { log.Print(s) })
	if err != nil {
		log.Fatal(err)
	}
	for w.Winner < 0 && w.Time < 3600 {
		last := slices.Clone(w.Events)
		w.BeginStep()
		if err := e.Tick(last); err != nil {
			log.Fatal(err)
		}
		for i := range bots {
			bots[(i+w.Tick)%len(bots)].Think(w)
		}
		w.Step()
	}
	return w
}
