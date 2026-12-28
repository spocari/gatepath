// Command match runs matches.
//
// The lobby starts it with -config - and one match on standard input. Run
// by hand with -host it offers this machine to a lobby for a custom game:
//
//	match -host https://lobby.example -name Kay
//
// It prints a room code; everyone who enters the code in the game plays
// here. Nothing needs to be opened in a router: this program only connects
// out.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/signal"

	"gatepath/internal/data"
	"gatepath/internal/host"
	"gatepath/internal/match"
	"gatepath/maps"
)

func main() {
	log.SetFlags(log.Ltime)
	log.SetPrefix("match: ")
	config := flag.String("config", "", "run the one match described in this JSON file, - for standard input")
	tcp := flag.String("tcp", "127.0.0.1:0", "address of the WebSocket, which only the lobby needs to reach")
	udp := flag.String("udp", ":0", "address of WebTransport, which clients must reach; empty for none")
	cert := flag.String("cert", "", "certificate file for WebTransport; without one it makes its own")
	key := flag.String("key", "", "key file of -cert")
	lobby := flag.String("host", "", "offer to host custom games for the lobby at this address")
	name := flag.String("name", "Player", "with -host: your name, shown in the room")
	dir := flag.String("maps", "", "folder of maps to use instead of the built-in ones")
	flag.Parse()

	set, err := data.Load()
	if err != nil {
		log.Fatal(err)
	}
	var mapFS fs.FS = maps.FS
	if *dir != "" {
		mapFS = os.DirFS(*dir)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	say := func(s string) { log.Print(s) }

	switch {
	case *lobby != "":
		l := &host.Local{Set: set, Maps: mapFS, Log: say}
		err := host.Offer(ctx, *lobby, *name, l, func(code string) {
			fmt.Printf("Room code: %s\nPlayers join with it under Custom game. Ctrl+C stops hosting.\n", code)
		})
		if err != nil && ctx.Err() == nil {
			log.Fatal(err)
		}
	case *config != "":
		var in io.Reader = os.Stdin
		if *config != "-" {
			f, err := os.Open(*config)
			if err != nil {
				log.Fatal(err)
			}
			in = f
		}
		var cfg match.Config
		d := json.NewDecoder(in)
		if err := d.Decode(&cfg); err != nil {
			log.Fatal(err)
		}
		ctx, cancel := context.WithCancel(ctx)
		defer cancel()
		if *config == "-" {
			// The lobby holds this pipe open for as long as it wants the
			// match.
			go func() {
				_, _ = io.Copy(io.Discard, in)
				cancel()
			}()
		}
		m, err := match.New(cfg, set, mapFS, say)
		if err != nil {
			b, _ := json.Marshal(host.Line{Error: err.Error()})
			fmt.Printf("%s\n", b)
			os.Exit(1)
		}
		if err := host.Serve(ctx, m, host.ServeOptions{TCP: *tcp, UDP: *udp, Cert: *cert, Key: *key}, os.Stdout, say); err != nil {
			log.Fatal(err)
		}
	default:
		flag.Usage()
		os.Exit(2)
	}
}
