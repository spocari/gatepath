package main

// The songs. All grow from one call: up a fifth, back a step, and on. The menu
// tells it, the lobby only hints at it, each map has its own way with it,
// victory turns it bright and defeat lets it sink before it gets up again.
//
// A map's song has the name of the map's folder.
func songs() []song {
	return []song{menuSong(), lobbySong(), twinRoads(), highMoor(), moonHollow(), mainspring(), causeway(), victorySong(), defeatSong()}
}

func menuSong() song {
	const (
		a  = "Dm Bb F C Dm Bb Gm A"
		at = `D4:6 A4:6 G4:2 A4:2 | Bb4:6 A4:2 F4:8 | F4:4 A4:4 C5:6 Bb4:2 | G4:12 E4:4 |
			D4:6 A4:6 C5:2 D5:2 | D5:6 C5:2 Bb4:4 F4:4 | G4:4 Bb4:4 D5:4 C5:4 | C#5:8 A4:8`
		b  = "Bb C Dm Dm Gm Bb Asus A"
		bt = `D5:6 F5:2 D5:4 Bb4:4 | E5:6 G5:2 E5:4 C5:4 | F5:8 E5:2 D5:6 | A5:12 G5:2 F5:2 |
			G5:6 F5:2 D5:4 Bb4:4 | F5:8 D5:8 | E5:12 D5:4 | C#5:12 r:4`
	)
	return song{name: "menu", bar: 16, tempo: 104, again: 1, parts: []part{
		{chords: "Dm Dm Bb C", pad: iStrings, arp: "harp", bass: "hold", drums: "heart", loud: 0.8},
		{chords: a, tune: at, by: iHorn, pad: iStrings, arp: "harp", bass: "hold", drums: "heart", loud: 0.9},
		{chords: b, tune: bt, by: iFlute, under: iHorn, pad: iStrings, arp: "harp", bass: "pulse", drums: "march"},
		{chords: a, tune: at, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: "Dm Bb Gm A Dm Bb C C", pad: iChoir, arp: "harp", bass: "hold", drums: "heart", crash: true, loud: 0.85},
	}}
}

func lobbySong() song {
	const (
		a  = "Dm Dm F C Dm Dm Bb C"
		at = `r:16 | r:8 D4:4 A4:4 | A4:12 r:4 | r:8 G4:4 E4:4 | D4:6 A4:10 | r:16 | F4:6 D5:10 | C5:8 E5:8`
		b  = "Bb C Dm F Gm Gm A A"
		bt = `Bb4:6 F5:10 | E5:8 D5:4 C5:4 | D5:6 A5:10 | A5:4 G5:4 F5:4 C5:4 |
			Bb4:6 D5:6 G5:4 | F5:4 D5:4 Bb4:8 | A4:6 C#5:6 E5:4 | E5:16`
	)
	return song{name: "lobby", bar: 16, tempo: 116, parts: []part{
		{chords: "Dm Dm Dm Dm", arp: "chug", bass: "hold", drums: "heart", loud: 0.9},
		{chords: a, tune: at, by: iHorn, pad: iStrings, arp: "drive", bass: "hold", drums: "march", loud: 0.9},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "pulse", drums: "drive", crash: true},
		{chords: a, tune: at, by: iFlute, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "march"},
		{chords: "Gm Gm A A", pad: iChoir, arp: "drive", bass: "pulse", drums: "drums"},
	}}
}

// Twin Roads is a march: straight ahead, and quick.
func twinRoads() song {
	const (
		a  = "Dm C Bb C Dm C Bb A"
		at = `D4:3 A4:3 A4:2 G4:2 F4:2 G4:4 | E4:3 G4:3 C5:6 Bb4:2 G4:2 | Bb4:3 D5:3 D5:2 C5:2 Bb4:2 A4:2 Bb4:2 | G4:4 A4:4 Bb4:4 C5:4 |
			D5:6 A4:6 F4:2 A4:2 | G4:6 C5:6 D5:2 E5:2 | D5:4 F5:4 D5:4 Bb4:4 | C#5:8 E5:4 A4:4`
		b  = "F C Gm Dm Bb C A A"
		bt = `C5:6 A4:2 F4:4 A4:4 | G4:6 C5:2 E5:8 | D5:6 Bb4:2 G4:4 Bb4:4 | A4:12 r:4 |
			Bb4:4 D5:4 F5:8 | E5:4 G5:4 E5:4 C5:4 | A5:8 G5:4 E5:4 | C#5:12 r:4`
		c  = "Dm Dm Bb Bb Gm Gm A A"
		ct = `A4:16 | F4:16 | D4:16 | F4:16 | G4:16 | D5:16 | C#5:16 | E5:16`
		d  = "Bb C Am Dm Bb C Dm Dm Gm C F Bb Gm A Asus A"
		dt = `D5:6 Bb4:2 F5:8 | E5:6 C5:2 G5:8 | A5:6 E5:2 C5:4 E5:4 | D5:12 A4:4 |
			F5:6 D5:2 Bb4:8 | G5:6 E5:2 C5:8 | F5:6 E5:2 D5:4 A4:4 | D5:12 r:4 |
			Bb4:3 D5:3 G5:6 F5:2 D5:2 | E5:3 C5:3 G4:6 C5:2 E5:2 | F5:3 C5:3 A4:6 C5:2 F5:2 | D5:3 F5:3 Bb5:10 |
			A5:2 G5:6 F5:4 D5:4 | C#5:4 E5:4 A5:8 | A5:8 D5:8 | E5:8 C#5:8`
	)
	return song{name: "twinroads", bar: 16, tempo: 132, parts: []part{
		{chords: "Dm Dm C C", arp: "chug", bass: "pulse", drums: "march"},
		{chords: a, tune: at, by: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: b, tune: bt, by: iFlute, under: iHorn, pad: iStrings, arp: "drive", bass: "pulse", drums: "march"},
		{chords: a, tune: at, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: c, tune: ct, by: iChoir, pad: iStrings, arp: "chug", bass: "hold", drums: "drums"},
		{chords: d, tune: dt, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: c, arp: "harp", pad: iChoir, bass: "hold", drums: "heart", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
	}}
}

// High Moor climbs in six eighths, over wide country in the open air.
func highMoor() song {
	const (
		a  = "Em D C D Em G D Em"
		at = `E4:4 B4:2 B4:4 A4:2 | F#4:4 A4:2 D5:6 | E5:4 C5:2 G4:4 C5:2 | D5:4 A4:2 F#4:6 |
			E4:4 B4:2 E5:4 D5:2 | D5:4 B4:2 G5:4 F#5:2 | F#5:4 D5:2 A4:6 | B4:12`
		b  = "G D Am Em C G D B"
		bt = `D5:4 B4:2 G4:4 B4:2 | A4:4 D5:2 F#5:6 | E5:4 C5:2 A4:4 C5:2 | B4:6 E5:6 |
			G5:4 E5:2 C5:4 E5:2 | D5:4 B4:2 G4:6 | F#5:4 E5:2 D5:4 A4:2 | B4:6 D#5:6`
		c  = "Am Am Em Em F F B B"
		ct = `A4:6 C5:6 | E5:12 | B4:6 G4:6 | E4:12 | F4:6 A4:6 | C5:12 | B4:6 D#5:6 | F#5:12`
		d  = "C D Em Em C D G G Am Em C D C D Em Em"
		dt = `G4:4 C5:2 E5:6 | F#5:4 D5:2 A4:6 | B4:4 E5:2 G5:6 | E5:4 F#5:2 B4:6 |
			G5:4 E5:2 C5:6 | A5:4 F#5:2 D5:6 | B5:4 G5:2 D5:4 G5:2 | B5:6 A5:4 G5:2 |
			A5:4 E5:2 C5:6 | G5:4 E5:2 B4:6 | E5:4 G5:2 C5:6 | D5:4 F#5:2 A5:6 |
			G5:6 E5:4 G5:2 | F#5:6 D5:4 F#5:2 | E5:12 | r:12`
	)
	return song{name: "highmoor", bar: 12, tempo: 126, parts: []part{
		{chords: "Em Em D D", pad: iStrings, arp: "harp", bass: "hold", drums: "heart6"},
		{chords: a, tune: at, by: iFlute, pad: iStrings, arp: "harp", bass: "pulse", drums: "march6"},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "march6", crash: true},
		{chords: a, tune: at, by: iHorn, under: iFlute, pad: iStrings, arp: "drive", bass: "gallop", drums: "war6", crash: true},
		{chords: c, tune: ct, by: iChoir, under: iHorn, pad: iStrings, arp: "chug", bass: "hold", drums: "drums6"},
		{chords: d, tune: dt, by: iFlute, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war6", crash: true},
		{chords: c, pad: iChoir, arp: "harp", bass: "hold", drums: "heart6", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "war6", crash: true},
	}}
}

// Moon Hollow goes on tiptoe, until it doesn't.
func moonHollow() song {
	const (
		a  = "Cm Ab Fm G Cm Ab Db G"
		at = `G4:6 C5:6 D5:2 Eb5:2 | C5:8 Ab4:8 | F4:6 Ab4:6 C5:4 | B4:8 D5:4 G4:4 |
			G4:6 C5:6 D5:2 Eb5:2 | Eb5:6 D5:2 C5:4 Ab4:4 | Db5:8 F5:4 Db5:4 | D5:6 B4:2 G4:8`
		b  = "Eb Bb Cm Ab Fm Cm Db G"
		bt = `Eb5:6 Bb4:2 G4:4 Bb4:4 | D5:6 F5:2 D5:4 Bb4:4 | C5:6 Eb5:2 G5:8 | Eb5:6 C5:2 Ab4:8 |
			Ab4:4 C5:4 F5:8 | Eb5:4 C5:4 G4:8 | F5:8 Db5:4 Ab4:4 | B4:8 D5:8`
		c  = "Cm Cm Ab Ab Fm Fm G G"
		ct = `G4:16 | Eb4:16 | Ab4:16 | C5:16 | F4:16 | Ab4:16 | G4:16 | B4:16`
	)
	return song{name: "moonhollow", bar: 16, tempo: 112, parts: []part{
		{chords: "Cm Cm Ab G", pad: iChoir, arp: "bell", bass: "hold", drums: "heart"},
		{chords: a, tune: at, by: iFlute, pad: iStrings, arp: "bell", bass: "hold", drums: "creep"},
		{chords: c, tune: ct, by: iChoir, pad: iStrings, arp: "chug", bass: "pulse", drums: "creep"},
		{chords: a, tune: at, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: c, pad: iChoir, arp: "bell", bass: "hold", drums: "drums", crash: true},
		{chords: b, tune: bt, by: iFlute, under: iChoir, pad: iStrings, arp: "bell", bass: "pulse", drums: "creep"},
		{chords: a, tune: at, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
	}}
}

// Mainspring runs like clockwork: two ticks to the second, whatever happens.
func mainspring() song {
	const (
		a  = "Gm F Eb D Gm F Eb D"
		at = `G4:4 D5:6 C5:2 D5:4 | C5:6 A4:2 F4:8 | G4:4 Bb4:4 Eb5:6 D5:2 | D5:12 r:4 |
			G4:4 D5:6 C5:2 D5:4 | F5:6 C5:2 A4:8 | G5:6 Eb5:2 Bb4:4 G4:4 | F#4:8 A4:8`
		b  = "Eb F Gm Gm Cm F Bb D"
		bt = `Eb5:6 G5:2 Bb4:8 | F5:6 A5:2 C5:8 | G5:8 D5:8 | Bb5:6 A5:2 G5:8 |
			G5:6 Eb5:2 C5:8 | A5:6 F5:2 C5:8 | D5:6 F5:2 Bb5:8 | A5:8 F#5:8`
		c  = "Cm Cm Gm Gm Eb Eb D D"
		ct = `C5:16 | Eb5:16 | D5:16 | Bb4:16 | G4:16 | Bb4:16 | A4:16 | F#5:16`
	)
	return song{name: "mainspring", bar: 16, tempo: 120, parts: []part{
		{chords: "Gm Gm Eb D", arp: "bell", bass: "hold", drums: "clock"},
		{chords: a, tune: at, by: iFlute, pad: iStrings, arp: "harp", bass: "pulse", drums: "clock"},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: c, tune: ct, by: iChoir, pad: iStrings, arp: "chug", bass: "pulse", drums: "clock"},
		{chords: a, tune: at, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: c, pad: iChoir, arp: "bell", bass: "hold", drums: "clock", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: a, tune: at, by: iHorn, under: iFlute, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
	}}
}

// The Causeway has one way to go, and goes it: the quickest of them, and
// hardly ever at rest.
func causeway() song {
	const (
		a  = "Am G F E Am C Dm E"
		at = `A4:4 E5:6 D5:2 E5:4 | D5:4 B4:4 G4:8 | A4:3 C5:3 F5:6 E5:2 D5:2 | E5:8 B4:4 G#4:4 |
			A4:4 E5:6 D5:2 E5:4 | G5:6 E5:2 C5:8 | F5:4 D5:4 A5:6 G5:2 | G#5:8 E5:8`
		b  = "F G Am Am Dm G C E"
		bt = `A4:4 C5:4 F5:8 | B4:4 D5:4 G5:8 | E5:6 D5:2 C5:8 | A5:12 r:4 |
			F5:4 D5:4 A4:8 | D5:4 G5:4 B5:8 | G5:6 E5:2 C5:8 | B4:8 G#4:8`
		c  = "F F C C Dm Dm E E"
		ct = `A4:16 | C5:16 | G4:16 | E5:16 | F4:16 | A4:16 | G#4:16 | B4:16`
	)
	return song{name: "causeway", bar: 16, tempo: 140, parts: []part{
		{chords: "Am Am F E", arp: "chug", bass: "pulse", drums: "drums"},
		{chords: a, tune: at, by: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: b, tune: bt, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: c, tune: ct, by: iChoir, pad: iStrings, arp: "chug", bass: "pulse", drums: "march"},
		{chords: a, tune: at, by: iFlute, under: iHorn, pad: iStrings, arp: "drive", bass: "pulse", drums: "march"},
		{chords: b, tune: bt, by: iHorn, under: iChoir, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: c, pad: iChoir, arp: "harp", bass: "hold", drums: "heart", crash: true},
		{chords: a, tune: at, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
	}}
}

func victorySong() song {
	const (
		a  = "D A Bm G D G A D"
		at = `D4:6 A4:6 G4:2 A4:2 | C#5:6 B4:2 A4:8 | B4:4 D5:4 F#5:6 E5:2 | D5:12 B4:4 |
			D5:6 A5:6 G5:2 F#5:2 | G5:6 F#5:2 D5:4 B4:4 | E5:4 C#5:4 A4:4 E5:4 | D5:16`
	)
	return song{name: "victory", bar: 16, tempo: 126, again: 1, parts: []part{
		{chords: "D G A D", tune: `D4:3 D4:1 D4:2 F#4:2 A4:8 | B4:3 B4:1 B4:2 D5:2 G5:8 | A5:6 G5:2 E5:4 C#5:4 | D5:16`,
			by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "war", crash: true},
		{chords: a, tune: at, by: iHorn, under: iHorn, pad: iStrings, arp: "drive", bass: "gallop", drums: "drive", crash: true},
		{chords: "G A Bm Bm G A D D", tune: `B4:6 G4:2 D5:8 | C#5:6 A4:2 E5:8 | F#5:6 D5:2 B4:8 | r:16 | G5:6 D5:2 B4:8 | E5:6 C#5:2 A4:8 | D5:16 | r:16`,
			by: iFlute, pad: iStrings, arp: "harp", bass: "pulse", drums: "march"},
	}}
}

func defeatSong() song {
	return song{name: "defeat", bar: 16, tempo: 80, again: 1, parts: []part{
		{chords: "Dm Bb Gm A", tune: `A4:6 G4:2 F4:4 D4:4 | F4:6 D4:2 Bb3:8 | G4:6 Bb4:6 G4:4 | A4:8 C#4:8`,
			by: iHorn, under: iChoir, pad: iStrings, bass: "hold", drums: "heart", crash: true},
		{chords: "Dm C Bb F Gm Dm Bb A", tune: `D4:6 A4:6 G4:2 A4:2 | G4:6 E4:2 C4:8 | D4:6 F4:6 Bb4:4 | A4:8 F4:8 |
			G4:6 A4:2 Bb4:4 D5:4 | A4:8 F4:8 | D5:6 C5:2 Bb4:4 F4:4 | E4:8 A4:8`,
			by: iFlute, under: iChoir, pad: iStrings, arp: "harp", bass: "hold", drums: "heart", loud: 0.9},
		{chords: "Dm Bb F C Dm Bb Gm A", tune: `D4:6 A4:6 G4:2 A4:2 | Bb4:6 A4:2 F4:8 | F4:4 A4:4 C5:8 | G4:12 E4:4 |
			D4:6 A4:6 C5:2 D5:2 | D5:6 C5:2 Bb4:8 | G4:4 Bb4:4 D5:8 | C#5:8 A4:8`,
			by: iHorn, under: iChoir, pad: iStrings, arp: "harp", bass: "pulse", drums: "heart"},
	}}
}
