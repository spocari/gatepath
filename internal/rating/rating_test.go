package rating

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func open(t *testing.T, path string) *Book {
	t.Helper()
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	b, err := Open(l, path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func six() (out []Seat) {
	for i := range 6 {
		out = append(out, Seat{Key: fmt.Sprint(i), Team: i / 3})
	}
	return out
}

func TestRecord(t *testing.T) {
	b := open(t, "")
	l := b.ladder
	if !b.Record(six(), 1, 3) {
		t.Fatal("a full match didn't count")
	}
	for i := range 6 {
		want := l.Start - l.StepNew/2
		if i >= 3 {
			want = l.Start + l.StepNew/2
		}
		if p := b.Get(fmt.Sprint(i)); math.Abs(p.Rating-want) > 1e-9 || p.Games != 1 {
			t.Errorf("player %d is at %+v, not %v", i, p, want)
		}
	}
	// The stronger side wins less than it would lose.
	b.Record(six(), 1, 3)
	if d := b.Get("3").Last; d <= 0 || d >= l.StepNew/2 {
		t.Errorf("favourites won %v", d)
	}
}

func TestWhatDoesNotCount(t *testing.T) {
	b := open(t, "")
	alone := []Seat{{Key: "a"}, {Key: "b"}}
	if b.Record(alone, 0, 3) || b.Record(six(), -1, 3) {
		t.Error("a match against bots only, or without a winner, counted")
	}
	// Two people and four bots: a third of a match.
	b.Record([]Seat{{Key: "a"}, {Key: "b", Team: 1}}, 0, 3)
	if d, want := b.Get("a").Last, b.ladder.StepNew/2/3; math.Abs(d-want) > 1e-9 {
		t.Errorf("with bots a win gave %v, not %v", d, want)
	}
	// Leaving: no gain from a win, the full price of a loss.
	s := []Seat{{Key: "c", Left: true}, {Key: "d", Team: 1, Left: true}}
	b.Record(s, 0, 3)
	if b.Get("c").Last != 0 || b.Get("d").Last >= 0 {
		t.Errorf("leavers got %v and %v", b.Get("c").Last, b.Get("d").Last)
	}
}

func TestSaved(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ratings.json")
	b := open(t, path)
	b.Record(six(), 0, 3)
	if err := b.Save(); err != nil {
		t.Fatal(err)
	}
	if got, want := open(t, path).Get("0"), b.Get("0"); got != want || got.Games != 1 {
		t.Errorf("read back %+v, not %+v", got, want)
	}
	if fs, _ := os.ReadDir(filepath.Dir(path)); len(fs) != 1 {
		t.Errorf("%d files left behind", len(fs))
	}
	// A broken file is an error, not an empty book that then replaces it.
	os.WriteFile(path, []byte("{"), 0o600)
	if _, err := Open(b.ladder, path); err == nil {
		t.Error("took a broken file")
	}
}

func TestRank(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range l.Ranks {
		if l.Rank(r.From) != r.Name || i > 0 && l.Rank(r.From-1) != l.Ranks[i-1].Name {
			t.Errorf("rank %s starts wrong", r.Name)
		}
	}
}

// Players of known skill, matched at random: ratings must come to order them.
func TestFindsSkill(t *testing.T) {
	b := open(t, "")
	r := rand.New(rand.NewPCG(1, 2))
	const people = 120
	skill := make([]float64, people)
	for i := range skill {
		skill[i] = 1000 + r.NormFloat64()*200
	}
	order := r.Perm(people)
	for range 60 { // matches each
		r.Shuffle(people, func(i, j int) { order[i], order[j] = order[j], order[i] })
		for g := 0; g < people; g += 6 {
			var ss []Seat
			sum := [2]float64{}
			for i, p := range order[g : g+6] {
				ss = append(ss, Seat{Key: fmt.Sprint(p), Team: i / 3})
				sum[i/3] += skill[p] / 3
			}
			win := 0
			if r.Float64() > 1/(1+math.Pow(10, (sum[1]-sum[0])/400)) {
				win = 1
			}
			b.Record(ss, win, 3)
		}
	}
	place := func(of func(i int) float64) []float64 {
		ix := make([]int, people)
		for i := range ix {
			ix[i] = i
		}
		slices.SortFunc(ix, func(x, y int) int { return int(math.Copysign(1, of(x)-of(y))) })
		out := make([]float64, people)
		for n, i := range ix {
			out[i] = float64(n)
		}
		return out
	}
	a, c := place(func(i int) float64 { return skill[i] }), place(func(i int) float64 { return b.Get(fmt.Sprint(i)).Rating })
	d := 0.0
	for i := range a {
		d += (a[i] - c[i]) * (a[i] - c[i])
	}
	if rho := 1 - 6*d/(people*(people*people-1)); rho < 0.75 {
		t.Errorf("ratings follow skill by only %.2f", rho)
	} else {
		t.Logf("rank correlation %.2f", rho)
	}
}
