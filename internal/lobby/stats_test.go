package lobby

import (
	"context"
	"testing"
	"time"

	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/match"
	"gatepath/internal/stats"
	"gatepath/internal/transport"
	"gatepath/maps"
)

// quick is a host whose matches are over at once, won by team 0.
type quick struct{ patch string }

type quickly chan match.Result

func (q quick) Start(_ context.Context, cfg match.Config) (host.Running, error) {
	m := &stats.Match{ID: cfg.ID, Patch: q.patch, Map: cfg.Map, Seconds: 60}
	r := match.Result{ID: cfg.ID, Seconds: 60, Stats: m}
	for _, s := range cfg.Seats {
		m.Seats = append(m.Seats, stats.Seat{Team: s.Team, Hero: s.Hero, Bot: s.Token == ""})
	}
	c := make(quickly, 1)
	c <- r
	return c, nil
}
func (quickly) Direct(string) transport.Offer                { return transport.Offer{} }
func (quickly) Dial(context.Context) (transport.Conn, error) { return nil, context.Canceled }
func (q quickly) Done() <-chan match.Result                  { return q }
func (quickly) Stop()                                        {}

// A match that is over is on the balance page, unless it was of another patch.
func TestMatchesAreKept(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	p, err := stats.PatchOf(set, maps.FS)
	if err != nil {
		t.Fatal(err)
	}
	for _, patch := range []string{p.ID, "another"} {
		kept, _ := stats.Open("")
		logged := make(chan string, 20)
		_, base := serve(t, Config{Host: quick{patch}, Stats: kept, Log: func(s string) { logged <- s }})
		u := connect(t, base, "session-of-somebody-1")
		u.until("idle", func(s Status) bool { return s.State == "idle" })
		u.ask(Request{Type: "bots"})
		u.ready("wick")
		if patch != p.ID {
			for deadline := time.After(5 * time.Second); ; {
				select {
				case s := <-logged:
					if len(s) > 14 && s[:14] == "match not kept" {
						goto said
					}
				case <-deadline:
					t.Fatal("nothing said of another patch")
				}
			}
		said:
			if n, _ := kept.Size(); n != 0 {
				t.Error("kept a match of another patch")
			}
			continue
		}
		for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if n, _ := kept.Size(); n == 1 {
				break
			}
			if time.Now().After(end) {
				t.Fatal("the match wasn't kept")
			}
		}
		r := kept.Report(stats.Filter{Mode: stats.Practice, Who: "people", Patch: p.ID})
		for _, x := range r.Rows {
			if want := map[bool]stats.Tally{true: {N: 1, W: 1}}[x.ID == "wick"]; x.Tally != want {
				t.Errorf("%s: %+v, not %+v", x.ID, x.Tally, want)
			}
		}
	}
}
