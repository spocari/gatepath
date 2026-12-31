// Mainspring: the usual waves, and a cannon in the middle. It is loaded after a
// while, and again some time after it was taken. For the team that holds it
// long enough it fires a volley at the enemy's foremost buildings.

const SHELLS = 4; // in a volley
const DAMAGE = 650; // of each, before armor
const SPEED = 20; // tiles a second
const AIMING = 1.5; // seconds until the first
const RELOAD = 2.2; // and between them: a shell lands before the next is aimed

let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);

const cannon = match.points.find((p) => p.name === "Great Cannon");
const loaded = () => match.announce("The Great Cannon is loaded");
match.after(cannon.from, loaded);

// target is the enemy building nearest to the middle of the map: a forward
// tower while there is one in either lane, then one of those behind, a core
// defender and at last the core. Of several as far forward it is the least
// damaged, and of those as whole any.
const works = ["tower", "defender", "core"];
const target = (foe) => {
	let best = [];
	const before = (u, v) => // above 0 if u is to be hit rather than v
		Math.round(Math.abs(v.y - cannon.y) - Math.abs(u.y - cannon.y)) || u.health / u.maxHealth - v.health / v.maxHealth;
	for (const u of match.units({ team: foe })) {
		if (!works.includes(u.kind)) continue;
		const d = best.length ? before(u, best[0]) : 1;
		if (d > 0) best = [u];
		else if (d === 0) best.push(u);
	}
	return best[Math.floor(Math.random() * best.length)];
};

match.on("point", (e) => {
	if (e.arg !== cannon.index) return;
	if (e.value < 0) return loaded();
	match.announce("The Great Cannon fires");
	for (let i = 0; i < SHELLS; i++) {
		match.after(AIMING + i * RELOAD, () => {
			const u = target(1 - e.value);
			if (u) match.shell(e.value, cannon.x, cannon.y, u.id, DAMAGE, SPEED);
		});
	}
});
