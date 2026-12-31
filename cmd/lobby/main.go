// Command lobby is the server players come to first: it serves the game's
// page, keeps the matchmaking queue and custom rooms, and starts a match
// server for each match.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"gatepath/internal/account"
	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/lobby"
	"gatepath/internal/rating"
	"gatepath/internal/stats"
	"gatepath/maps"
)

func main() {
	log.SetFlags(log.Ltime)
	log.SetPrefix("lobby: ")
	addr := flag.String("addr", ":8080", "address to listen on")
	web := flag.String("web", "web/dist", "folder of the browser build")
	cert := flag.String("cert", "", "certificate file: serves https, and match servers use it for WebTransport")
	key := flag.String("key", "", "key file of -cert")
	public := flag.String("public", "", "host name clients reach match servers by, if not the lobby's own")
	prog := flag.String("match", "", "match server program (default: match, next to this one)")
	udp := flag.String("udp", ":0", "address match servers take WebTransport on; empty turns it off")
	inside := flag.Bool("inprocess", false, "run matches inside the lobby, for development")
	bots := flag.Duration("bots-after", 0, "how long the queue waits for people before bots fill in (default: ladder.json's, 3m)")
	pick := flag.Duration("pick-for", 0, "how long players have to pick heroes before a match (default: rules.json's, 30s)")
	ratings := flag.String("ratings", "ratings.json", "file to keep players' ratings in; empty forgets them")
	accounts := flag.String("accounts", "accounts.json", "file to keep players' accounts in; empty forgets them")
	games := flag.String("matches", "matches.jsonl", "file to keep how matches went in, for the page /balance; empty forgets them")
	proxy := flag.Bool("proxy", false, "the lobby is behind a proxy: take players' addresses from X-Forwarded-For")
	most := flag.Int("max-matches", 50, "matches to run at once")
	noRemote := flag.Bool("no-remote-hosts", false, "don't let players host custom games on their own machines")
	flag.Parse()

	set, err := data.Load()
	if err != nil {
		log.Fatal(err)
	}
	ladder, err := rating.Load()
	if err != nil {
		log.Fatal(err)
	}
	book, err := rating.Open(ladder, *ratings)
	if err != nil {
		log.Fatal(err) // starting without it would write an empty one over it
	}
	people, err := account.Open(*accounts)
	if err != nil {
		log.Fatal(err)
	}
	kept, err := stats.Open(*games)
	if err != nil {
		log.Fatal(err)
	}
	if n, bad := kept.Size(); bad > 0 {
		log.Printf("%s: %d matches, and %d lines that can't be read", *games, n, bad)
	}
	say := func(s string) { log.Print(s) }
	var h host.Host
	if *inside {
		h = &host.Local{Set: set, Maps: maps.FS, Log: say}
	} else {
		p := *prog
		if p == "" {
			p = beside("match")
		}
		if _, err := exec.LookPath(p); err != nil {
			log.Fatalf("no match server at %s: build it with go build -o bin/ ./cmd/match, or use -inprocess", p)
		}
		args := []string{"-udp", *udp}
		if *cert != "" {
			args = append(args, "-cert", *cert, "-key", *key)
		}
		h = &host.Proc{Path: p, Args: args, Log: say}
	}
	l := lobby.New(lobby.Config{Set: set, Host: h, PublicName: *public, BotsAfter: *bots, PickFor: *pick,
		Ladder: ladder, Book: book, Accounts: people, Stats: kept, Proxy: *proxy,
		MaxMatches: *most, NoRemote: *noRemote, Log: say})
	mux := http.NewServeMux()
	l.Routes(mux)
	mux.Handle("GET /", static(*web))
	srv := &http.Server{Addr: *addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		l.Close()
		_ = srv.Close()
	}()
	if _, err := os.Stat(filepath.Join(*web, "client.wasm")); err != nil {
		log.Printf("no browser build in %s: make one with go -C tools/build run . web", *web)
	}
	log.Printf("listening on %s", *addr)
	if *cert != "" {
		err = srv.ListenAndServeTLS(*cert, *key)
	} else {
		err = srv.ListenAndServe()
	}
	if err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond) // for match servers to stop
}

// beside is a program in the same folder as this one.
func beside(name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, err := os.Executable()
	if err != nil {
		return name
	}
	return filepath.Join(filepath.Dir(self), name)
}

// static serves the browser build, the big file compressed if a .gz of it
// is there.
func static(dir string) http.Handler {
	files := http.FileServer(http.Dir(dir))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache") // ask each time; unchanged files aren't sent again
		if r.URL.Path == "/client.wasm" {
			w.Header().Set("Content-Type", "application/wasm")
			w.Header().Add("Vary", "Accept-Encoding")
			if st, err := os.Stat(filepath.Join(dir, "client.wasm")); err == nil {
				w.Header().Set("X-Full-Length", strconv.FormatInt(st.Size(), 10)) // for the loading bar
			}
			gz := filepath.Join(dir, "client.wasm.gz")
			if _, err := os.Stat(gz); err == nil && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				w.Header().Set("Content-Encoding", "gzip")
				http.ServeFile(w, r, gz)
				return
			}
		}
		files.ServeHTTP(w, r)
	})
}
