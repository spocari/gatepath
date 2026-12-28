// Twin Roads: the usual waves, and a word when one side is losing ground.
// docs/MAPS.md lists what a map script can do.

let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);

match.onStart(() => match.announce("Welcome to Twin Roads"));

match.on("gate", (e) => {
	const g = match.gatepaths[e.arg];
	match.announce(match.lanes[g.lane].name + " gatepath is open");
});
