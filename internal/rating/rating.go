// Package rating keeps a number for how strong each player is, and says who
// is close enough to whom for a fair match.
//
// It is Elo for teams: a team is as strong as its players are on average,
// and a result moves everyone by how much of a surprise it was.
package rating

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sync"
)

//go:embed ladder.json
var builtIn []byte

// Ladder is the numbers behind ratings and matchmaking, from ladder.json.
type Ladder struct {
	Start    float64 `json:"start"`    // a new player's rating
	Floor    float64 `json:"floor"`    // nobody falls below it
	Spread   float64 `json:"spread"`   // this much more makes a side ten times as likely to win
	Step     float64 `json:"step"`     // the most one match moves a rating
	StepNew  float64 `json:"stepNew"`  // the same for a player's first matches,
	NewGames int     `json:"newGames"` // this many of them

	Range     float64 `json:"range"`     // how far from their own rating a player is matched at first
	Widen     float64 `json:"widen"`     // and how much further with each second of waiting
	RolesFor  float64 `json:"rolesFor"`  // seconds the queue holds out for one of each role on both teams
	BotsAfter float64 `json:"botsAfter"` // seconds until bots take the seats nobody was found for

	Ranks []Rank `json:"ranks"` // lowest first
}

// Rank is a name for a stretch of ratings.
type Rank struct {
	Name string  `json:"name"`
	From float64 `json:"from"`
}

// Load reads and checks the built-in ladder.
func Load() (*Ladder, error) {
	l := &Ladder{}
	d := json.NewDecoder(bytes.NewReader(builtIn))
	d.DisallowUnknownFields()
	if err := d.Decode(l); err != nil {
		return nil, fmt.Errorf("ladder.json: %w", err)
	}
	if l.Spread <= 0 || l.Step <= 0 || l.StepNew <= 0 || l.Range < 0 || l.Widen < 0 || l.BotsAfter <= 0 || len(l.Ranks) == 0 {
		return nil, errors.New("ladder.json: a number is missing or below 0")
	}
	for i, r := range l.Ranks[1:] {
		if r.From <= l.Ranks[i].From {
			return nil, fmt.Errorf("ladder.json: rank %s must start above %s", r.Name, l.Ranks[i].Name)
		}
	}
	return l, nil
}

// Rank names a rating.
func (l *Ladder) Rank(r float64) string {
	name := l.Ranks[0].Name
	for _, x := range l.Ranks {
		if r >= x.From {
			name = x.Name
		}
	}
	return name
}

// Reach is how far from their own rating a player who has waited this many
// seconds is matched.
func (l *Ladder) Reach(waited float64) float64 { return l.Range + l.Widen*max(0, waited) }

// Player is what is kept about a player.
type Player struct {
	Rating float64 `json:"rating"`
	Games  int     `json:"games"`
	Wins   int     `json:"wins"`
	Last   float64 `json:"last"` // what the latest match changed
}

// Seat is a person's part in a match that is over.
type Seat struct {
	Key  string // see Key
	Team int
	Left bool // they weren't there at the end
}

// Book holds the players. It can be used from several goroutines.
type Book struct {
	ladder *Ladder
	path   string // empty: only in memory

	mu      sync.Mutex
	players map[string]Player
	changes int

	saving sync.Mutex
	saved  int // changes when last written; saving guards it
}

// Key is what a player goes by in the book: not their session itself, so
// that nobody can play as them by reading the file.
func Key(session string) string {
	h := sha256.Sum256([]byte("gatepath " + session))
	return hex.EncodeToString(h[:16])
}

// Open reads a book from a file, which need not exist yet. An empty path
// makes a book that is never written down.
func Open(l *Ladder, path string) (*Book, error) {
	b := &Book{ladder: l, path: path, players: map[string]Player{}}
	if path == "" {
		return b, nil
	}
	f, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return b, nil
	}
	if err == nil {
		err = json.Unmarshal(f, &b.players)
	}
	if err != nil {
		return nil, fmt.Errorf("ratings in %s: %w", path, err)
	}
	return b, nil
}

// Get looks a player up. Someone new has the starting rating.
func (b *Book) Get(key string) Player {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.get(key)
}

func (b *Book) get(key string) Player {
	if p, ok := b.players[key]; ok {
		return p
	}
	return Player{Rating: b.ladder.Start}
}

// Record moves ratings after a match with size seats to a team, and reports
// whether it counted. It does if it was won and people played on both
// sides. Every seat a bot held makes it count for that much less, as a bot
// says little about the people around it.
func (b *Book) Record(seats []Seat, winner, size int) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	sum, n := [2]float64{}, [2]int{}
	for _, s := range seats {
		sum[s.Team] += b.get(s.Key).Rating
		n[s.Team]++
	}
	if winner != 0 && winner != 1 || n[0] == 0 || n[1] == 0 {
		return false
	}
	l := b.ladder
	gap := sum[1]/float64(n[1]) - sum[0]/float64(n[0])
	odds := 1 / (1 + math.Pow(10, gap/l.Spread)) // of team 0 winning
	weight := float64(len(seats)) / float64(2*size)
	for _, s := range seats {
		p := b.get(s.Key)
		step := l.Step
		if p.Games < l.NewGames {
			step = l.StepNew
		}
		won, want := 0.0, odds
		if s.Team == 1 {
			want = 1 - odds
		}
		if s.Team == winner {
			won = 1
			p.Wins++
		}
		d := step * weight * (won - want)
		if s.Left {
			d = min(d, 0) // nothing is won by leaving
		}
		d = max(l.Floor-p.Rating, d)
		p.Rating += d
		p.Last = d
		p.Games++
		b.players[s.Key] = p
	}
	b.changes++
	return true
}

// Save writes the book down if anything changed since the last time. The
// file is replaced whole, so a crash leaves the old one or the new one.
func (b *Book) Save() error {
	if b.path == "" {
		return nil
	}
	b.saving.Lock()
	defer b.saving.Unlock()
	b.mu.Lock()
	n := b.changes
	if n == b.saved {
		b.mu.Unlock()
		return nil
	}
	out, err := json.Marshal(b.players)
	b.mu.Unlock()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(b.path), filepath.Base(b.path)+".*")
	if err != nil {
		return err
	}
	_, err = f.Write(out)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(f.Name(), b.path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	b.saved = n
	return nil
}
