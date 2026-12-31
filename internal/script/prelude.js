// The script side of a map. Everything a map script may use is on `match`,
// made here from the few host functions Go gives (script.go). docs/MAPS.md
// describes it for people who write maps.
"use strict";
(() => {
	const host = globalThis.__host;
	delete globalThis.__host;

	const starts = [];
	const timers = [];
	const listeners = new Map();
	let nextTimer = 1;

	// A script's mistake must not take the rest of the script down.
	const safely = (what, fn, ...args) => {
		try {
			fn(...args);
		} catch (e) {
			host.log(what + ": " + (e && e.stack ? e.stack : e));
		}
	};
	const isFn = (f, name) => {
		if (typeof f !== "function") throw new TypeError(name + " needs a function");
	};
	const seconds = (x, name) => {
		if (!(x > 0)) throw new RangeError(name + " needs a time above 0, not " + x);
		return x;
	};
	const team = (t) => {
		if (t !== 0 && t !== 1) throw new RangeError("team must be 0 or 1, not " + t);
		return t;
	};

	const match = {
		get time() { return host.time(); },
		get teams() { return [0, 1]; },
		lanes: host.lanes(),
		gatepaths: host.gatepaths(),
		rules: Object.freeze(host.rules()),

		onStart(fn) { isFn(fn, "onStart"); starts.push(fn); },
		on(kind, fn) {
			isFn(fn, "on");
			if (!host.isEvent(kind)) throw new RangeError("no event called " + kind);
			if (!listeners.has(kind)) listeners.set(kind, []);
			listeners.get(kind).push(fn);
		},
		after(s, fn) {
			isFn(fn, "after");
			timers.push({ id: nextTimer, at: host.time() + seconds(s, "after"), every: 0, fn });
			return nextTimer++;
		},
		every(s, fn, first) {
			isFn(fn, "every");
			seconds(s, "every");
			timers.push({ id: nextTimer, at: host.time() + (first ?? s), every: s, fn });
			return nextTimer++;
		},
		cancel(id) {
			const i = timers.findIndex((t) => t.id === id);
			if (i >= 0) timers.splice(i, 1);
		},

		wave(n) { host.wave(n | 0); },
		spawn(unit, t, lane, count = 1) {
			const ids = [];
			for (let i = 0; i < count; i++) {
				const id = host.spawn(String(unit), team(t), lane, i);
				if (!id) throw new RangeError("can't spawn " + unit + " in lane " + lane);
				ids.push(id);
			}
			return ids;
		},
		spawnAt(unit, t, lane, x, y) {
			const id = host.spawnAt(String(unit), team(t), lane, x, y);
			if (!id) throw new RangeError("can't spawn " + unit + " in lane " + lane);
			return [id];
		},
		units(filter = {}) {
			return host.units().filter((u) => Object.entries(filter).every(([k, v]) => u[k] === v));
		},
		get points() { return host.points(); },
		setPoint(i, t) { host.setPoint(i, t === -1 ? -1 : team(t)); },
		unit(id) { return host.unit(id); },
		shell(t, x, y, id, damage, speed = 20) { return host.shell(team(t), x, y, id, damage, speed); },
		damage(id, amount) { host.damage(id, amount); },
		heal(id, amount) { host.heal(id, amount); },
		effect(id, e) { host.effect(id, JSON.stringify(e)); },
		openGate(i) { host.openGate(i); },
		announce(text) { host.announce(String(text)); },
		win(t) { host.win(team(t)); },
		log(...a) { host.log(a.map(String).join(" ")); },
	};
	globalThis.match = Object.freeze(match);
	globalThis.console = { log: match.log, warn: match.log, error: match.log };

	globalThis.__engine = {
		start() { for (const f of starts) safely("onStart", f); },
		hears(kind) { return listeners.has(kind); },
		tick(now) {
			// Timers may add or cancel timers, so walk a copy.
			for (const t of timers.filter((t) => t.at <= now)) {
				if (!timers.includes(t)) continue;
				if (t.every > 0) t.at += t.every;
				else timers.splice(timers.indexOf(t), 1);
				safely("timer", t.fn);
			}
		},
		emit(kind, e) { for (const f of listeners.get(kind) ?? []) safely("on " + kind, f, e); },
	};
})();
