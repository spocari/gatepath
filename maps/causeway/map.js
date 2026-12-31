// The Causeway: the usual waves, but the one road gets as many creeps as two
// lanes would. With half of that, matches between bots take 2 minutes more.
// docs/MAPS.md lists what a map script can do.

let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);
match.every(match.rules.waveEvery, () => match.wave(wave), match.rules.waveFirst + 2);
