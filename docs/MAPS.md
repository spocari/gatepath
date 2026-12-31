# Maps

A map is a folder in `maps/`: `map.json`, and if it has rules of its own a
script. Add the folder and it is built in: the queue plays it (see **mode**) and
players can choose it. `match -maps DIR` reads maps from a folder instead of the built-in
ones, which lets a self-hosted game change them without a rebuild.
`go run ./cmd/botmatch -map NAME` has bots play one.

## map.json

```json
{
	"name": "Twin Roads",
	"script": "map.js",
	"rotate": true,
	"tiles": ["####…", "#00…"],
	"view": {"turns": 0, "flip": true},
	"spawn": [16, 77.2],
	"core": [16, 74],
	"lanes": [{"name": "West", "path": [[16, 71.6], [8, 66.7], [8, 40], [8, 13.3], [16, 8.4]]}],
	"gatepaths": [{"lane": 0, "gate": [6, 52, 9, 53], "towers": [[5, 53], [11, 53]]}],
	"defenders": [{"lane": 0, "at": [8, 69]}],
	"points": [{"name": "Cairn", "text": "Healing for the team", "at": [14.5, 61.5], "radius": 2.2}],
	"pickups": [[16, 44]]
}
```

- **tiles** are rows from the top. `#` is wall. `0` to `3` are floors at that
  height, each step a cliff nobody walks up and which hides what's above.
  `a` to `c` are ramps from 0 to 1, 1 to 2 and 2 to 3, one tile deep, with the
  two levels before and behind them.
- **rotate**: write only the bottom half, team 0's. Team 1's is the same
  turned half around, so the map is fair. Without it, write all rows, both
  teams' things (`"team": 1`), `spawn1` and `core1`.
- Places are in tiles from the top left corner; `[16, 74]` is a corner, and
  `[16.5, 74.5]` the middle of a tile.
- **lanes**: the way team 0's creeps walk. Team 1's walk it backwards. Any
  number of lanes works.
- **gatepaths**: `gate` is the first and last tile, `x0, y0, x1, y1`. Give
  any number of towers; `towersToOpenGate` of them must fall.
- **points**: places a team takes by standing in the ring, 16 at most. What
  holding one does is up to the script; `text` tells players. A point may have
  its own rules: `from`, the second of the match it opens at; `take`, how many
  seconds taking it lasts, however many heroes stand there; `again`, for how many
  seconds it is shut once taken, after which it is nobody's. Players see all
  three count down.
- **look**: `"clockwork"` draws the map as a works of iron and brass; without it
  there is grass, with trees and rocks on the walls. A point has a **look** too:
  `"cannon"`, or without it a stone. Looks change nothing else.
- **mode**: `"aram"` makes the map one for all random, all middle: whoever plays
  on it picks from a few heroes dealt to them. The queue for ARAM plays it, and
  the usual queue and "any map" don't. Leave it out for a usual map.
- **night**: `true` draws the map by night. Heroes see as far as by day.
- A map's music isn't in here: it is the song in `cmd/mkassets/songs.go` with
  the name of the map's folder. A map without one borrows Moonhollow's by night
  and Twin Roads' by day.
- **pickups**: spots where pickups appear, 16 at most. What appears and when is
  in `pickups.json` and `rules.json`. Keep them out of reach of the lanes:
  creeps that strike a hero break the taking off.
- **springs**: `{"at": [13.5, 86.5], "to": [20, 48]}`, 16 at most. A hero of
  its team who stands still at `at` is thrown to `to`, over walls and shut gates.
  Both must be open ground. How long and how fast is `springs` in `rules.json`.
- **view.turns**: quarter turns, 1 to draw lanes across the screen instead
  of up it. **view.flip** shows team 1 the map from their side.

`go test ./internal/mapfile` checks every map: that lanes are walkable, that
shut gates hold, that nothing stands in a wall.

Before a match begins heroes are kept in by their own gates. Have the gates
nearest to spawn, with walls beside them, close it off.

## Scripts

JavaScript, run by [ekuma](https://github.com/hajimehoshi/ekuma) on the match
server. The usual creep waves are part of the script: with no script a map
gets them anyway, with one it sends its own.

```js
let wave = 0;
match.every(match.rules.waveEvery, () => match.wave(++wave), match.rules.waveFirst);

// The first gatepath to fall calls a ram for whoever took it.
let first = true;
match.on("gate", (e) => {
	if (!first) return;
	first = false;
	const g = match.gatepaths[e.arg];
	match.spawn("ram", 1 - g.team, g.lane);
	match.announce(match.lanes[g.lane].name + " is open");
});
```

| | |
|---|---|
| `match.time` | seconds since the start; scripts don't run in the 10 seconds (`warmUp`) before it |
| `match.lanes`, `match.gatepaths` | `{index, name}`, `{index, team, lane}` |
| `match.rules` | `rules.json`, to read |
| `match.onStart(fn)` | once, as the match starts |
| `match.after(s, fn)`, `match.every(s, fn, first)` | timers; they return a number for `match.cancel(n)` |
| `match.on(event, fn)` | see below |
| `match.wave(n)` | the usual wave number n, in every lane, for both teams |
| `match.spawn(unit, team, lane, count)` | creeps from `units.json`; returns their ids |
| `match.spawnAt(unit, team, lane, x, y)` | one creep, which starts at a place and joins its lane from there; returns its id in a list |
| `match.units(filter)`, `match.unit(id)` | `{id, kind, type, team, lane, x, y, level, alive, health, maxHealth}`; `match.units({kind: "hero", team: 0})` |
| `match.damage(id, n)`, `match.heal(id, n)` | |
| `match.shell(team, x, y, id, damage, speed)` | fires from a place at a building of the other team's, 20 tiles a second if nothing is said; armor counts. Everyone sees it. Returns whether there was such a building |
| `match.effect(id, {haste: 0.3, dur: 5})` | any effect a hero's ability can have |
| `match.openGate(i)` | |
| `match.points` | `{index, name, team, x, y, from}` each, as they stand now; `team` is -1 for nobody's |
| `match.setPoint(i, team)` | give a point to a team, or with -1 to nobody |
| `match.announce(text)` | a line on everyone's screen, 80 letters at most |
| `match.win(team)` | ends the match |
| `match.log(…)`, `console.log(…)` | to the server's log |

Events, and what the function gets in its one argument `e`:

| event | |
|---|---|
| `death` | `e.unit` died, `e.by` did it |
| `level` | `e.unit` reached level `e.value` |
| `quest` | `e.unit` finished quest `e.text` |
| `cast` | `e.unit` cast ability `e.arg` (0 to 2, 3 the ultimate, from 20 on the pickups in their order) at `e.x`, `e.y` |
| `respawn` | `e.unit` is back |
| `gate` | gatepath `e.arg` opened |
| `exposed` | team `e.arg`'s core can be hurt |
| `pickups` | pickup `e.arg` appeared at every spot |
| `pickup` | `e.unit` took pickup `e.arg` |
| `point` | point `e.arg` went to team `e.value`, or with -1 to nobody, as when it opens again; `e.unit` took it |

A script has 2 seconds to load and one for each tick. One that takes longer
is stopped for good, and the usual waves take over. A mistake in one function
is logged and the rest goes on. `Date` and `Math.random` come from the match,
so the same seed plays the same. There is no network, files or modules.
