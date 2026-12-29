// Moon Hollow: the usual waves, and one thing to fight over. The Nightstone
// wakes after a while, and again some time after it was taken. The team that
// holds it for long enough gets the Nightshift, which goes where the enemy is
// doing best: it holds a team's worse lane rather than winning its better one.

let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);

const stone = match.points.find((p) => p.name === "Nightstone");
const wakes = () => match.announce("The Nightstone wakes");
match.after(stone.from, wakes);

// strength is how well a team does in a lane: the health of its creeps, towers
// and defender there, less that of the other team's.
const strength = (team, lane) =>
	match.units({ lane }).reduce((sum, u) => sum + (u.team === team ? u.health : -u.health), 0);

const shifts = new Set();
match.on("point", (e) => {
	if (e.arg !== stone.index) return;
	if (e.value < 0) return wakes();
	const theirs = match.lanes.map((l) => strength(1 - e.value, l.index));
	const best = match.lanes.filter((l) => theirs[l.index] === Math.max(...theirs));
	const lane = best[Math.floor(Math.random() * best.length)];
	for (const id of match.spawnAt("nightshift", e.value, lane.index, stone.x, stone.y)) shifts.add(id);
	match.announce("The Nightshift begins");
});

match.on("death", (e) => {
	if (shifts.delete(e.unit)) match.announce("The Nightshift is over");
});
