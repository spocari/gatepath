// Twin Roads: just the usual waves. docs/MAPS.md lists what a map script can
// do.

let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);
