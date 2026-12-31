// Command mkassets makes every picture and sound of the game from code:
//
//	go run ./cmd/mkassets
//
// It writes assets/units.png and assets/works.png (voxel models as sprite
// stack sheets, in the staxie format ebistack reads) and assets/*.it (music
// and sounds as Impulse Tracker modules, which spocari/tracker plays).
// The same code gives the same files, so git shows what a change did.
package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
)

func main() {
	log.SetFlags(0)
	dir := flag.String("o", "assets", "folder to write to")
	flag.Parse()
	put := func(name string, b []byte, err error) {
		if err == nil {
			err = os.WriteFile(filepath.Join(*dir, name), b, 0o644)
		}
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		log.Printf("%-12s %7d bytes", name, len(b))
	}
	b, err := sheet(units())
	put("units.png", b, err)
	b, err = sheet(works())
	put("works.png", b, err)
	b, index, err := music()
	put("music.it", b, err)
	put("music.json", index, err)
	for _, s := range sounds() {
		b, err := s.module()
		put("sfx_"+s.name+".it", b, err)
	}
}
