// Command botmatch plays bot matches as fast as the machine can and sums
// them up, to see what a change to the numbers does.
//
//	go run ./cmd/botmatch -n 40
package main

import (
	"flag"
	"fmt"
	"log"
	"slices"
	"sync"

	"gatepath/internal/bot"
	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/sim"
	"gatepath/maps"
)

func main() {
	n := flag.Int("n", 24, "matches to play")
	name := flag.String("map", maps.Default, "map")
	seed := flag.Uint64("seed", 1, "first seed")
	flag.Parse()
	set, err := data.Load()
	if err != nil {
		log.Fatal(err)
	}
	m, _, err := mapfile.Load(maps.FS, *name)
	if err != nil {
		log.Fatal(err)
	}
	var seats []sim.Seat
	for i := range 2 * set.Rules.TeamSize {
		seats = append(seats, sim.Seat{Team: i / set.Rules.TeamSize, Hero: i % set.Rules.TeamSize % len(set.Heroes)})
	}
	out := make([]*sim.World, *n)
	var wg sync.WaitGroup
	slots := make(chan bool, 8)
	for i := range out {
		wg.Add(1)
		slots <- true
		go func() {
			defer func() { <-slots; wg.Done() }()
			out[i] = play(set, m, seats, *seed+uint64(i))
		}()
	}
	wg.Wait()

	wins, mins := [3]int{}, []float64{}
	type sum struct {
		k, d, a, lvl, own, dmg, heal float64
	}
	sums := make([]sum, len(set.Heroes))
	for _, w := range out {
		wins[w.Winner+1]++
		mins = append(mins, w.Time/60)
		for _, u := range w.Heroes {
			s, h := &sums[u.Type], u.Hero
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
	each := float64(2 * *n)
	for i, s := range sums {
		fmt.Printf("%-8s level %.1f  own xp %.0f%%  kills %.1f  deaths %.1f  assists %.1f  damage %.0f  healing %.0f\n",
			set.Heroes[i].Name, s.lvl/each, s.own/each, s.k/each, s.d/each, s.a/each, s.dmg/each, s.heal/each)
	}
}

func play(set *data.Set, m *mapfile.Map, seats []sim.Seat, seed uint64) *sim.World {
	w, err := sim.New(set, m, seats, seed)
	if err != nil {
		log.Fatal(err)
	}
	bots := make([]bot.Brain, len(seats))
	for i := range bots {
		bots[i].Seat = i
	}
	wave, next := 0, set.Rules.WaveFirst
	for w.Winner < 0 && w.Time < 3600 {
		w.BeginStep()
		if w.Time >= next {
			wave++
			w.SpawnWave(wave)
			next += set.Rules.WaveEvery
		}
		for i := range bots {
			bots[(i+w.Tick)%len(bots)].Think(w)
		}
		w.Step()
	}
	return w
}
