package view

import (
	"fmt"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/kettek/ebistack"

	"gatepath/assets"
)

// models are the game's voxel models, drawn as sprite stacks by ebistack.
type models struct {
	units, works ebistack.Sheet
	names        map[string]*ebistack.Sheet
	sprites      map[uint32]*sprite // by unit, and riding and its id for what one rides
	loose        map[string]*ebistack.Sprite
	still        map[string]*ebiten.Image // models that never move, drawn once
	tile         float64
	dim          ebiten.ColorScale // what works are drawn in: as they are, or by night
	scrap        *ebiten.Image
}

type sprite struct {
	ebistack.Sprite
	model, anim string
	seen        int
}

func loadModels() (*models, error) {
	m := &models{names: map[string]*ebistack.Sheet{}, sprites: map[uint32]*sprite{}, loose: map[string]*ebistack.Sprite{},
		still: map[string]*ebiten.Image{}}
	for name, s := range map[string]*ebistack.Sheet{"units.png": &m.units, "works.png": &m.works} {
		b, err := assets.FS.ReadFile(name)
		if err != nil {
			return nil, err
		}
		if *s, err = ebistack.NewSheetFromStaxie(b); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		for i := range s.Stacks {
			m.names[s.Stacks[i].Name] = s
		}
	}
	return m, nil
}

// unitScale makes the 26 pixel unit models fit the ground; the works'
// models are drawn finer, for tiles of 28 pixels.
const unitScale, workScale = 1.25 / 26, 1.0 / 28

// flat squashes what is drawn with it as the ground is, and puts it at x, y.
func flat(x, y float64) *ebiten.DrawImageOptions {
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(1, squash+0.08)
	op.GeoM.Translate(x, y)
	return op
}

// riding marks the sprites of what units ride.
const riding = 1 << 16

// unit draws a moving unit.
func (m *models) unit(dst *ebiten.Image, id uint32, model, anim string, x, y, angle, tile float64, tick int, faint bool) {
	if m.names[model] == nil {
		return
	}
	s := m.sprites[id]
	if s == nil || s.model != model {
		s = &sprite{Sprite: ebistack.MakeSprite(m.names[model], model, anim), model: model, anim: anim}
		m.sprites[id] = s
	}
	if s.anim != anim {
		s.SetAnimation(anim)
		s.anim = anim
	}
	if s.seen != tick { // once a tick, however often drawn
		s.seen = tick
		s.Update()
	}
	s.Scale = tile * unitScale
	s.Rotation = angle
	if !faint {
		s.Draw(dst, flat(x, y))
		return
	}
	// Its slices overlap, so to be seen through it is drawn whole first.
	w := int(tile*4) + 1
	if m.scrap == nil || m.scrap.Bounds().Dx() < w {
		m.scrap = ebiten.NewImage(w, w)
	}
	m.scrap.Clear()
	s.Draw(m.scrap, flat(float64(w)/2, float64(w)*0.7))
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(x-float64(w)/2, y-float64(w)*0.7)
	op.ColorScale.ScaleAlpha(0.45)
	dst.DrawImage(m.scrap, &op)
}

// forget drops sprites of units not drawn for a while.
func (m *models) forget(tick int) {
	for id, s := range m.sprites {
		if tick-s.seen > 600 {
			delete(m.sprites, id)
		}
	}
}

// show draws a model on its own, for menus.
func (m *models) show(dst *ebiten.Image, model string, x, y, angle, scale float64) {
	s := m.loose[model]
	if s == nil {
		if m.names[model] == nil {
			return
		}
		n := ebistack.MakeSprite(m.names[model], model, "idle")
		s = &n
		m.loose[model] = s
	}
	s.Update()
	s.Scale, s.Rotation = scale, angle
	s.Draw(dst, flat(x, y))
}

// work draws a building or a tree. They have dozens of layers and never
// turn, so each is drawn to a picture of its own once.
func (m *models) work(dst *ebiten.Image, model string, x, y, angle, size, tile float64) {
	if m.names[model] == nil {
		return
	}
	if m.tile != tile {
		clear(m.still)
		m.tile = tile
	}
	scale := tile * workScale * size
	k := fmt.Sprintf("%s/%.2f/%.2f", model, angle, size)
	img := m.still[k]
	w := int(64*1.42*scale) + 4
	h := w + int(64*scale)
	foot := float64(h) - float64(w)/2
	if img == nil {
		img = ebiten.NewImage(w, h)
		s := ebistack.MakeSprite(m.names[model], model, "idle")
		s.Scale, s.Rotation = scale, angle
		s.Draw(img, flat(float64(w)/2, foot))
		m.still[k] = img
	}
	var op ebiten.DrawImageOptions
	op.GeoM.Translate(float64(int(x-float64(w)/2)), float64(int(y-foot)))
	op.ColorScale = m.dim
	dst.DrawImage(img, &op)
}
