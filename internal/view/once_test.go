package view

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"gatepath/internal/data"
)

// Talents are many and made of many smooth shapes, so each is put together
// once: the second time everyone's are drawn, nothing new is made.
func TestTalentsDrawnOnce(t *testing.T) {
	set, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	ic, err := loadIcons()
	if err != nil {
		t.Fatal(err)
	}
	dst := ebiten.NewImage(64, 64)
	draw := func() (n int) {
		for i := range set.Heroes {
			h := &set.Heroes[i]
			for ult := range h.Ultimates {
				for _, l := range set.Talents(h, ult) {
					for k := range l.Options {
						ic.disc(dst, h, ult, &l.Options[k], 32, 32, 13, 1, 1)
						n++
					}
				}
			}
		}
		return n
	}
	if n := draw(); n < 100 {
		t.Fatalf("only %d talents", n)
	}
	made := len(ic.made)
	draw()
	if len(ic.made) != made {
		t.Errorf("%d pictures made, then %d more", made, len(ic.made)-made)
	}
}
