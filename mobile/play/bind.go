//go:build android || ios

package play

import "github.com/hajimehoshi/ebiten/v2/mobile"

func init() { mobile.SetGame(game) }
