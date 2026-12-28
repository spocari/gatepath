// High Moor: whoever holds the old stones gets something from them.
// Cairns heal their team and quicken its step. The Crown sends a ram along
// with the waves, down one road and then the other.

let wave = 0;
match.every(match.rules.waveEvery, () => {
	match.wave(++wave);
	const crown = match.points.find((p) => p.name === "The Crown");
	if (crown.team >= 0) match.spawn("ram", crown.team, (wave + crown.team) % match.lanes.length);
}, match.rules.waveFirst);

match.every(1, () => {
	const held = [0, 0];
	for (const p of match.points) {
		if (p.name === "Cairn" && p.team >= 0) held[p.team]++;
	}
	if (held[0] + held[1] === 0) return;
	for (const u of match.units({ kind: "hero" })) {
		const n = held[u.team];
		if (n > 0) match.effect(u.id, { regen: 5 * n, haste: 0.05 * n, dur: 1.2 });
	}
});
