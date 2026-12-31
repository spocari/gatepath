package sim_test

import (
	"hash/fnv"
	"math"
	"testing"

	"gatepath/internal/bot"
	"gatepath/internal/data"
	"gatepath/internal/mapfile"
	"gatepath/internal/sim"
	"gatepath/maps"
)

func world(t testing.TB, seats []sim.Seat, seed uint64) *sim.World {
	t.Helper()
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	ids := mapfile.List(maps.FS)
	id := ids[seed%uint64(len(ids))]
	m, _, err := mapfile.Load(maps.FS, id)
	if err != nil {
		t.Fatal(err)
	}
	w, err := sim.New(set, m, seats, seed)
	if err != nil {
		t.Fatal(err)
	}
	w.Begin()
	return w
}

// full is a seat for each hero on each team.
func full(set *data.Set) []sim.Seat {
	var s []sim.Seat
	for team := range 2 {
		for i := range 3 {
			s = append(s, sim.Seat{Team: team, Hero: i % len(set.Heroes)})
		}
	}
	return s
}

func play(t testing.TB, seed uint64, limit float64, each func(*sim.World)) *sim.World {
	set, _ := data.Load()
	w := world(t, full(set), seed)
	bots := make([]bot.Brain, 6)
	for i := range bots {
		bots[i].Seat = i
	}
	wave, next := 0, w.Data.Rules.WaveFirst
	for w.Winner < 0 && w.Time < limit {
		w.BeginStep()
		if w.Time >= next {
			wave++
			w.SpawnWave(wave)
			next += w.Data.Rules.WaveEvery
		}
		for i := range bots {
			bots[i].Think(w)
		}
		w.Step()
		if each != nil {
			each(w)
		}
	}
	return w
}

func digest(w *sim.World) uint64 {
	h := fnv.New64a()
	put := func(v uint64) {
		var b [8]byte
		for i := range b {
			b[i] = byte(v >> (8 * i))
		}
		h.Write(b[:])
	}
	for _, u := range w.Units {
		put(uint64(u.ID))
		put(math.Float64bits(u.Pos().X))
		put(math.Float64bits(u.Pos().Y))
		put(math.Float64bits(u.HP))
	}
	return h.Sum64()
}

func TestSameSeedSameMatch(t *testing.T) {
	for seed := range uint64(len(mapfile.List(maps.FS))) { // one on each map
		a, b := play(t, seed, 150, nil), play(t, seed, 150, nil)
		if digest(a) != digest(b) {
			t.Error("two runs with the same seed came apart")
		}
	}
}

// Bots play whole matches: they must end, and nothing may leave the map or
// break the rules on the way.
func TestBotsFinish(t *testing.T) {
	if testing.Short() {
		t.Skip("plays whole matches")
	}
	wins := [2]int{}
	for seed := range uint64(len(mapfile.List(maps.FS))) { // one on each map
		coreHurt := false
		w := play(t, seed+1, 45*60, func(w *sim.World) {
			for _, u := range w.Units {
				if !u.Alive {
					continue
				}
				p := u.Pos()
				if !nan(p.X, p.Y, u.HP) && !u.Kind.Structure() && w.Grid.At(p) > 50 && (u.Hero == nil || u.Hold() >= 0) {
					t.Fatalf("t=%.1f: unit %d stands in a wall at %v", w.Time, u.ID, p)
				}
				if nan(p.X, p.Y, u.HP) || u.HP > u.Stats.Health+1e-6 {
					t.Fatalf("t=%.1f: unit %d at %v with %g health", w.Time, u.ID, p, u.HP)
				}
				if u.Kind == sim.Core && u.HP < u.Stats.Health && !coreHurt {
					coreHurt = true
					if !w.Exposed[u.Team] {
						t.Error("a core was hurt before a core defender fell")
					}
				}
			}
		})
		if w.Winner < 0 {
			t.Errorf("seed %d: no winner after 45 minutes", seed)
			continue
		}
		wins[w.Winner]++
		t.Logf("seed %d: team %d won at %.1f min, structures lost %v", seed, w.Winner, w.Time/60, w.Fallen)
		for _, u := range w.Heroes {
			s := u.Hero.Score
			t.Logf("  %d %-7s lvl %2d  %d/%d/%d creeps %3d dmg %6.0f heal %6.0f %v", u.Team, w.Data.Heroes[u.Type].Name,
				u.Hero.Level, s.Kills, s.Deaths, s.Assists, s.Creeps, s.Damage, s.Healing, u.Hero.Taken)
		}
	}
	t.Log("wins", wins)
}

func nan(xs ...float64) bool {
	for _, x := range xs {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return true
		}
	}
	return false
}
