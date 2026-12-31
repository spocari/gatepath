// Command client is the game. Built for js/wasm it is the browser client
// the lobby serves; built for a desktop it is the same game in a window,
// for development.
package main

import (
	"flag"
	"log"
	"os"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/view"
)

func main() {
	var o view.Options
	flag.StringVar(&o.Lobby, "lobby", defaultLobby, "address of the lobby")
	flag.StringVar(&o.Name, "name", "", "your name")
	flag.StringVar(&o.Hero, "hero", "", "hero to start with")
	flag.StringVar(&o.Map, "map", "", "map for practice and your own rooms; empty for the one you last chose")
	flag.BoolVar(&o.Bots, "bots", false, "start a match with bots at once")
	film := flag.String("replay", "", "a replay to watch")
	flag.Parse()
	if *film != "" {
		b, err := os.ReadFile(*film)
		if err != nil {
			log.Fatal(err)
		}
		o.Replay = b
	}
	a, err := view.New(o)
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(1280, 800)
	ebiten.SetWindowTitle("Gatepath")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetRunnableOnUnfocused(true) // the match goes on without us
	if err := ebiten.RunGame(a); err != nil {
		log.Fatal(err)
	}
}
