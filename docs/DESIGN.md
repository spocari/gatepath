# Design

Gatepath (a working title) is a 3v3 MOBA for the browser, phones first. This
page says what the rules are, how the programs fit together, why the network
works the way it does, and what is still open.

**From the brief** marks a rule taken as K wrote it. **Default** marks a
choice made while building: every one can change, nearly all of them in
`internal/data/*.json` without touching code.

## Rules

### The map

From the brief:

- Two teams of three. Two lanes.
- Each lane has, for each team, two forward gatepaths with two defensive
  towers each, and one core defender.
- Once a team has lost at least one core defender, its core can be hurt.
- Lanes run up a portrait screen.
- One map to begin with; maps can be scripted. K then asked for a second one,
  larger and more complex, and for a third by night: a point opens 3 minutes in,
  and the team that holds it for 30 seconds gets a large monster, the
  Nightshift. It first pushed the lane its team was stronger in; K then had it
  push the one the opponent is stronger in, to press an advantage less, and the
  point open again after 3 minutes. The fourth is of clockwork: K asked for an
  area that unlocks, now and again, a cannon that fires at the opposing team's
  most forward and least damaged structures.

Defaults:

| Rule | Value | Where |
|---|---|---|
| A gatepath is a wall-to-wall gate its own team walks through and the enemy doesn't | | `internal/nav/grid.go` |
| Both of a gatepath's towers must fall to open it | 2 | `towersToOpenGate` |
| Core defenders that must fall to expose the core | 1, from the brief | `defendersToOpen` |
| Losing the core loses the match | | `internal/sim/hero.go` |
| Everyone sees their own core at the bottom of the screen | on | `view.flip` in `map.json` |
| Spell damage structures take | 40% | `spellToStructures` |
| Health of a tower, a core defender, the core | 1150, 2300, 3000 | `units.json` |
| Towers hit the same hero harder each time | +25%, up to +150% | `towerHeat`, `towerHeatMax` |
| Creep waves | every 25 s: 3 blades, 2 slings, a priest; every third with a ram | `wave`, `bigWave` |
| Creeps get stronger | 15% a minute | `creepGrow` |

**Priests** walk with every wave, as K asked. One heals each other creep and
summoned unit of its team within its range, 4.5 tiles, by 2 health a second,
growing as creeps do: very slowly, so that it matters in a long standoff and not
in a fight. It doesn't heal itself, heroes or buildings, nor while stunned or
silenced. It is weak, with 150 health.

**Healing orbs** are what a killed priest leaves, whoever killed it. For 5 s one
is for the side that killed the priest; then it is anybody's for 10 s, and then
gone. A hero takes it by touching it, which heals them and each hero of their team
within 8 tiles of them by 15% of their full health. A screen shows 25 tiles a side
or so, and 8 is a third of that. A team is told only of the orbs it can see. Bots
go for one within 8 tiles that would do some good, but not under an enemy tower. The
numbers are `orbs` in `rules.json`, and the priest in `units.json`. Over 120
matches between bots on each map, before and after, matches took about as long:
9.6 minutes and 9.1 on Twin Roads, 10.0 and 9.7 on High Moor, 13.0 and 12.1 on Moon
Hollow, 9.7 and 9.8 on Mainspring.

Five maps ship. Four are for the usual game, and all keep these rules:

| | Twin Roads | High Moor | Moon Hollow | Mainspring |
|---|---|---|---|---|
| Size in tiles | 32 by 80 | 44 by 104 | 36 by 88 | 40 by 92 |
| Ground | flat | three levels, with ramps | flat, with a hollow in the middle | flat, with a platform in the middle |
| Lanes | straight, alike | winding; each crosses a ridge on one half and runs low on the other | nearly straight, alike | bent inwards around wheels at the rim, alike |
| Between the lanes | broken ground | a hill two levels high, a terrace behind each forward gate, a sunken way behind each ridge | the hollow, with ramps down to it | the platform, with a ramp on each side |
| Points to take | none | the Crown on the hill, a Cairn on either side of it | the Nightstone in the hollow | the Great Cannon on the platform |
| Between bots a match lasts | 9 minutes | 10 minutes | 12 minutes | 10 minutes |

**High ground** is hidden from below and sees down. Nobody walks up or down a
cliff: ramps are the ways. Leaps go over, and so does whoever hangs on a hook;
a push ends there.

**Points** are taken by standing in their ring: 5 s for one hero, faster with
more, not while both teams are there, and not by somebody hiding. A point
stays its team's until the other takes it. On High Moor a Cairn gives every
hero of its team 5 health a second and 5% speed. The Crown sends a ram with
each wave, down one lane and then the other. The rules for taking are `points`
in `rules.json`; what they give is in `maps/highmoor/map.js`.

**The Nightstone** on Moon Hollow has rules of its own. It opens at 3:00 and
takes 30 s, however many stand there. While both teams are there the time
stands still; when nobody is, it runs back within seconds. Once taken it is
shut for 3 minutes, and then anybody's again. The Nightshift rises from it and
joins the lane where the enemy is doing best: the health of the enemy's creeps,
towers and defender there, less that of its own team's. Lanes that are equal are chosen between by
chance. It is a creep like others, only larger: it can be fought, slowed and
stunned. Its numbers are in `units.json`, its choice in
`maps/moonhollow/map.js`. Over 240 matches between bots, the team that
got the first one won 78%. With a Nightshift that did no harm it was 62%, as the
better team tends to take the stone. That was before respawns grew with time.

**The Great Cannon** on Mainspring is loaded at 2:30 and takes 12 s to take, by
the Nightstone's rules; 2:30 after that it is loaded again. It fires four shells,
one every 2.2 s, and aims each anew: at the enemy building nearest to the middle
of the map, and of several as near at the least damaged, chance deciding
between equals. So a volley is spread over the forward towers of both lanes, and
goes for those behind once they are gone, then the defenders, and at last the
core if that can be hurt. A shell does 650 before armor, 481 to a tower: a
volley wears the forward line down and by itself fells none of four whole
towers. The numbers are in `maps/mainspring/map.js`. Between bots a match sees
3 volleys, and their shells finish off 2 buildings. The team that got the first won
58% of 240 matches, against 55% with shells that did no harm, a difference
within chance: it opens the map up more than it settles the match. With shells
of 850 it was 58% as well, but 4 buildings fell to them.

**Springs** throw a hero over the map. Mainspring has one beside each core,
as K asked, which throws onto the cannon's platform in about 2 s. It works for its
own team only, at any time once the match has begun, whoever has the cannon.
One has to stand still on it for 0.6 s, so that nobody is thrown for walking
by. In the air a hero can't act or be turned aside, but can be hurt, as in a leap.
Both ends of the flight are known to everybody, so running into an ambush is a
risk to weigh. The numbers are `springs` in `rules.json`. Bots
use it to get to the cannon, some 20 times a match. Over 240 matches the first
volley then came at 3:30, not 3:00, as more is fought over it, and the team that
got it won 66%, not 58%; matches last as long as without.

**Night** is a matter of looks: nobody sees less far.

**The Causeway** is the fifth, and the only one for ARAM (see
[below](#aram)): 24 by 74 tiles, one straight lane with the same two gatepaths, one
core defender a side, and no points. The road is raised, with a ditch on either
side. Pickups appear down there, where one is seen from the road and doesn't see
it. The road gets two lanes' worth of creeps: with one lane's, matches between bots
took 14.6 minutes, and with two 12.2. Of 120, team 0 won 63.

**Which map** is played: the queue picks one by chance for each match, never
that for ARAM. For
practice and custom games the player, or the room's leader, chooses, or leaves
it to chance.

A team outside its gates can go through the broken ground between the lanes,
but not past a shut gatepath: walls close the rest of that row. Heroes whose
mobility spell leaps can cross walls; whether they should be able to leap a
shut gate is an open choice (today they can).

### Heroes

From the brief:

- Three roles. Tanks last through mitigation, health or vampirism. Supports
  mitigate, make enemies vulnerable, deny healing, heal, shield, share life
  or give vampirism. Damage does damage by many means, some of them a tank's
  or support's.
- Three primary abilities: one direct heal or damage, one support action or
  other damage or heal, one mobility or support.
- Every other level improves an ability.
- Level 6 unlocks one of two ultimates.
- Level 12 unlocks an ultimate upgrade or a substantial feature.
- Levels go on after 12 and unlock nothing more.
- Some improvements are quests.
- Two sources of damage: basic (right-click or the attack button) and spells
  (casting, or a spell effect on a basic attack).

Defaults:

| Rule | Value | Where |
|---|---|---|
| Improvements come at | 2, 4, 8, 10 | `improveLevels` |
| Each offers | one of three, one for each ability or the hero | `tiers` in `heroes/*.json` |
| Level 12 offers | the chosen ultimate's upgrade, or the hero's feature | `final`, `feature` |
| After 12 | stats keep growing; no cap | `growth` |
| Spells grow | 5% a level | `abilityGrowth` |
| Level 2 takes | 110 experience, then 45 more for each level | `xpBase`, `xpStep` |
| Experience for a death that every ally gets, near or far, dead or alive | 75%, as K asked | `xpShared` |
| Who gets the other 25% | living allies within 10 tiles, and whoever killed or helped kill a hero | `xpRadius` |
| How much of it each gets when one, two or three do | 100%, 75%, 67% | `xpSplit` |
| Experience for beating a hero | 30, plus 11 for each of its levels | `xpHeroBase`, `xpHeroLevel` |
| Experience over time | 2 a second to everyone | `xpPassive` |
| A quest helps a little at once and a lot when done | | `quest` |
| Quests can count | damage, spellDamage, healing, blocked, kills, takedowns, creeps, basics, casts | `internal/sim` |
| Basic damage is cut by armor, spell damage by ward | 100 / (100 + x) | `armor`, `ward` |
| Back after dying | 6 s, plus 1.5 s a level, plus 1 s for each 10 s the match has lasted beyond 7 minutes, as K asked; 120 s at most | `respawn*` |
| No items and no gold | | |
| No mana: cooldowns only | | |
| The same hero can be picked twice in a team | | lobby |

Four heroes for each role ship:

| Hero | Role | Direct | Support | Mobility | Ultimates |
|---|---|---|---|---|---|
| Basalt | tank | Fault Line | Stoneskin | Landslide | Monolith, Blood Quarry |
| Cinder | damage | Flare | Tinder | Updraft | Cinderfall, Overheat |
| Wick | support | Glimmer | Kindred | Draft | Hearth, Snuff Out |
| Tarn | tank | Undertow | Spindrift | Breaker | Maelstrom, Unsinkable |
| Gloam | damage | Crescent | Last Light | Dusk | Nightfall, Witching Hour |
| Sorrel | support | Pollen | Snare | Runner | Overgrowth, Second Spring |
| Hasp | tank | Grapnel | Portcullis | Gatecrash | All Hands, Iron Keep |
| Hail | damage | Hailstone | Thin Air | Black Ice | Cold Front, Shatter |
| Lark | support | Lullaby | Rise and Shine | Change Places | Daybreak, Lie-In |
| Kettle | tank | Scald | Head of Steam | Cowcatcher | Blow-Off, Through Train |
| Rivet | damage | Hot Rivet | Wind Up | Kickback | Keg, Overwound |
| Gimbal | support | Popgun | Pump | Cast Off | Automaton, Tailwind |

The second three each do what nobody in the first does. Tarn pulls enemies
in, sends basic attacks back and can't be killed for a while. Gloam goes
unseen, silences, and hits harder the less health is left. Sorrel's spells hop
from one to the next, lie hidden in the ground, and bring back the dying.

The third three add more of their own:

- **Hasp's hook** takes the first hero of either side or enemy creep it meets.
  Enemies are hurt, allies shielded, and both are hauled to Hasp's feet, over
  cliffs too, but not through walls or gates shut to them. An ally isn't asked
  first. Tapping the button aims it at an enemy, or at a hurt ally if there is
  none around; dragging aims it anywhere. Hasp also stops enemy shots at the
  bars around it, though not those of towers, and stuns whoever it knocks
  against something.
- **Hail** throws a stone that bounces off walls and does more the further it
  has flown, leaves ice where it slid away, and has a wave that goes through
  walls. Its aim shows the bounces.
- **Lark** puts enemies to sleep until something hurts them, ends what is
  harmful on an ally, shortens cooldowns, changes places with an ally, and can
  heal the whole team wherever it is.

The fourth three are of steam and clockwork:

- **Kettle** is a locomotive. Under pressure it keeps a share of the damage it
  takes, up to a limit, and lets it off at enemies around it when the time is
  up; walking away from it in time is the answer. It has to live to do so. Its
  charge takes everyone it hits along to the end. Those carried can't act, and
  are left behind at a wall, a cliff or a gate shut to them.
- **Rivet** hits late: what it nails to an enemy goes off after a moment and
  hurts those around too, so the one who has it does well to leave the others.
  Ending what is harmful takes it out. Each basic attack that hits winds the
  next ones up, and its way out is the kick of a shot fired the other way. Tapped
  while walking with no enemy near, that throws it the way it walks.
- **Gimbal** builds: a gun, a pump that heals, a machine that fights. All of
  them can be broken, grow with Gimbal's level, and count as Gimbal's for kills,
  damage and healing. It takes allies next to it along over walls; like Hasp's
  hook, that doesn't ask them first. Bots do it only to get somebody hurt out.

A hero is a JSON file, a voxel model and a few icons. Abilities are built
from six shapes (bolt, area, around, unit, dash, trap) and a list of effects
(damage, missing, heal, push, shield, stun, root, silence, taunt, slow, haste,
mitigate, vulnerable, healCut, vamp, spellVamp, attackSpeed, power, spellPower, onHit,
regen, burn, share, thorns, hide, undying, rebirth, reel, slam, sleep, cleanse,
hurry, reach, splash, wind, fuse, store). A bolt can come `back`, `bounce`, go `through` walls or
grow with how `far` it flew, and `recoil` on its caster; a unit spell can take more `hops`, `join` its
caster to an ally or `swap` the two; a dash can `leave` something where it
began, `carry` enemies along or `tow` allies; an area can `summon` units; and what is around a hero can `catch` shots. `internal/data/data.go` documents every field and `go test
./internal/data` rejects a file that breaks the rules above.

### How heroes look

Heroes are some 40 pixels high and often in a crowd, so they have to be told
apart by outline, before colour or face:

- **Size says the role.** Tanks are big; damage and support are small.
- **The body says who.** Each hero has a body plan nobody else has, not another
  outfit on the same one: Basalt goes on all fours, Tarn is a curling wave, Hasp
  an open gate, Gloam crouches under a crescent, Hail holds a boulder up, Cinder is
  all arms and legs, Wick a candle in its dish, Sorrel a flower in its pot, Lark
  is a bird, Kettle a locomotive, Rivet a gun on six legs, and Gimbal hangs under a
  balloon. A new hero starts from a shape that isn't taken: hollow, leaning,
  stacked, winding, lopsided.
- **One thing sticks out** that belongs to what they do: a hook, a flame, a stone.
- **The side's colour** is on every side of them, but never in the same place for
  all: shoulders on everyone would make them one again.

`go test ./cmd/mkassets` holds models to it: seen in black from four sides, no
two heroes' outlines may share more than 68%, and at least 11% of each must be in
its side's colour. `-v` lists the pairs that come close.

### Before the start

As K asked, players can walk about behind their first gates for 10 seconds
(`warmUp` in `rules.json`, 0 for none) before the match begins. The rest are
defaults:

- **Every gate is shut to its own team too,** so everybody stays between spawn
  and the gates nearest to it. A hero sent further waits at the gate and goes on
  when it lets them through.
- **No casting yet.** A leap would clear the gate, and quests count casts.
  Pings and the return to spawn work.
- **The match's clock stands at 0:00.** Experience over time, creeps, pickups
  and the map's script all count from the start, so the first wave comes 8 s
  after it.
- **It begins once everybody has joined,** or 12 s after the match server
  started waiting, and then counts down on the screen.
- **Bots** wait behind the gate of their lane.

### Pickups

As K asked, things that grant an ability appear on the map from time to time.
A hero can hold one, and taking it needs a channel that moving or being hurt
breaks off. The rest are defaults:

| Rule | Value | Name |
|---|---|---|
| They first appear | after 60 s | `first` |
| and again | every 75 s, in place of what still lies there | `every` |
| Taking one | 2.5 s of standing still within 1.2 tiles | `take`, `radius` |

| Pickup | |
|---|---|
| Turret | stands and shoots for 25 s; can be destroyed |
| Golem | follows its hero and fights for 30 s, whom its hero fights before others |
| Healing Ward | heals allies within 3.5 tiles 30 a second for 10 s; grows with level as spells do |
| Escape | back at spawn after 0.4 s, which only a stun, a silence or death stops |
| Spell Surge | spells do, heal and shield 50% more for 15 s |
| Quick Hands | basic attacks 50% faster for 15 s |

- **No button to take one.** Standing still on it is enough, which suits
  thumbs. Attacking, casting, a stun, a push, a return to spawn and hiding
  break it off as walking and damage do, and it starts over from nothing.
- **All spots get the same pickup,** never the same twice running, so that luck
  favours neither side. Everyone is told which.
- **Each is cast once,** then gone. Holding one keeps a hero from taking
  another, and dying loses it.
- **That one was taken** the other team learns only by looking. Until then
  their map still shows it. What an enemy
  holds only those know who saw it taken.
- **Kills by what was summoned** count as its hero's. Killing it gives
  experience; its time running out doesn't.
- **Bots** take those near their way, the third of a team those far off too,
  and use them when they help.

The numbers are `pickups` in `rules.json`; the pickups are in `pickups.json`,
each an ability of the shape area or around that may also summon or bring home.
At most 8. Where they lie is up to the map: Twin Roads has two spots between
the lanes, High Moor two at the foot of its hill, Mainspring one on either side of its
platform, Moon Hollow one above and one below
its hollow.

### Return to spawn

Any hero can go back to spawn from anywhere by standing still for 5 seconds
(`recallTime` in `rules.json`). Being hurt breaks it off, through a shield too;
so do walking, attacking, casting, a stun and a push. Then it starts over when
the player asks again. There is no cooldown. Who sees the hero sees it going.
Bots use it when they are hurt and nobody is near.

### Mounts

A hero out of combat for 5 seconds can stand still for 3 to mount up, and then
goes 40% faster (`mount` in `rules.json`: `calm`, `channel`, `speed`). It is
haste like any other: only the strongest counts, and slows work on it.

- **What ends it**, and breaks the 3 seconds off: any damage, through a shield
  too; a stun, sleep, taunt or root; starting a basic attack; any ability or pickup used, helpful ones too;
  a taunt of its own; and being moved by anything but its own feet: a push, a pull, a change of places, a
  team mate's dash, a spring, the return to spawn. Walking
  breaks off the 3 seconds only. A slow leaves a hero mounted, but as an
  enemy's effect it is combat, so it breaks the 3 seconds off. Dying ends it.
- **Combat** is being hurt, hurting somebody, attacking, using an ability, and
  putting an effect on an enemy or getting one from them. What a hero summoned
  fights on its own. Being moved without an enemy in it isn't combat, so
  one can mount up again at once.
- **Without an order a mounted hero attacks nobody**, or it would get off
  whenever a creep came by. Told to attack, also along the way, it does.
- Touching orbs, taking a pickup and standing on a point go on as on foot.
- **It pays on long ways only.** The 3 seconds are won back only on a way that
  takes 10.5 seconds on foot, some 40 tiles, about half a map. For shorter ones it is worth it when one
  stands still anyway: getting well at spawn, or before the match begins. That is
  when bots do it, and for ways longer than that.

Everybody who sees the hero sees it mounting and mounted.

### Sight

A team sees what its heroes, creeps and structures see. Walls block sight.
Hurting someone shows you to them for 1.5 s.

Someone hidden is seen only from within 1.6 tiles (`noticeRadius`) of an enemy
hero or building; creeps don't notice. Striking or casting ends it. An enemy's
trap is never seen, and the client isn't told of it until it springs.

### Pings

As K asked, players can tell their team something by marking a place: look
here, help, defend, attack or retreat.

| | How |
|---|---|
| Mouse and keys | hold G or the middle button at a place, slide, let go |
| Fingers | tap the ping button, then press the place, slide, let go |
| What the slide says | none: look here; left: help; right: defend; up: attack; down: retreat |
| Changing one's mind | slide far away, or Esc |

The minimap works as well as the ground. On a hero or a building the ping goes
with it for as long as the team sees it. It shows for 6 s on the ground, on the
minimap and in the news; one out of view shows at the screen's edge with an
arrow. The dead can ping too. Each player has four at once and gets another
every 2.5 s (`pings` in `rules.json`). Only the own team is told, and pinging a
unit the team doesn't see gives nothing away.

**Bots** act on the newest ping by a team mate, and answer with a tick when
they do:

- **Look here:** the nearest one goes, has a look and goes back.
- **Help:** all go to whoever called, and take worse odds in a fight there.
- **Defend:** all go and hold the place for 20 s.
- **Attack:** all go for it, a hero that was pinged before any other. With
  somebody at their side they dare to go under a tower.
- **Retreat:** those within 14 tiles fall back to the next building behind them.

A bot that is badly hurt goes home first, and none walks past a tower alone.
Bots don't ping themselves.

### Taunts

A wheel like that of the pings, but for everybody, the other team too: a face or
a gesture over one's hero for 3 s. Hold V, or press the button with the laughing
face, slide, let go.

| Slide | |
|---|---|
| none | laugh |
| left | wave goodbye |
| right | yawn |
| up | dare them |
| down | cry |

- **It gets the hero off its mount**, and breaks mounting up off. It does nothing
  else to the match: it isn't combat, so one can mount up again at once, and
  who hides stays hidden. The dead can taunt too.
- **It tells nobody where a hero is.** Who sees the hero sees the bubble; the rest
  see who it was in the news and hear it faintly. The server sends no place with it.
- **It can't be used to flood anybody.** Each player has two at once and gets another
  every 4 s (`taunts` in `rules.json`). In the news a player's new taunt takes the
  place of the one before.
- **Bots taunt** for a takedown (`boast`, 35%), and now and then answer an enemy's
  taunt or dare somebody from under their own tower (`reply`, 25%).
- **Bots can be baited.** An enemy's taunt that a bot sees has a 35% chance (`bait`) to
  make it go after them for 5 s (`mad`), whatever the odds and under any tower. It
  dares them back, which shows that it worked. It gives up when they are out
  of sight, when it is badly hurt, or when a team mate pings a retreat. A bot takes
  notice of a taunt only once in 12 s (`cool`), so that nobody can bait one over
  and over.
- **Players can be muted** in the scores: of an enemy that mutes the taunts, of a
  team mate the taunts and the pings, with a bot's answers to them. Bots can be too. What they said
  goes at once. Only the player's own client does it, for that match, until the page is
  loaded again; nobody is told, and bots go on acting on a muted team mate's pings.

In the code they are jeers: a taunt there is the effect that makes somebody attack.

## Programs

```
 browser ──wss /lobby──▶ lobby ──starts──▶ match (one process a match)
    │                      │                 ▲
    ├──QUIC datagrams──────┼─────────────────┤  WebTransport, straight there
    └──wss /m/{id}────────▶└──ws─────────────┘  or through the lobby
```

- **lobby** (`cmd/lobby`) serves the page, runs the queue and custom rooms,
  starts match servers, and carries traffic for players who can't reach one
  directly.
- **match** (`cmd/match`) runs one match and exits. It takes its settings on
  standard input, says where it listens, and prints the result.
- **client** (`cmd/client`) is the game: js/wasm for browsers, or a window on
  a desktop for development.
- **Android app** (`mobile`) is the same client as a native library with a thin
  app around it; see below.

| Package | What it does |
|---|---|
| `internal/nav` | tiles, gates, sight, pathfinding, walking. Server and client share it, which is what makes prediction exact |
| `internal/data` | rules, units and heroes, read from JSON and checked |
| `internal/mapfile`, `maps` | maps |
| `internal/sim` | the match itself. No clock, network or global state: same seed and orders, same match |
| `internal/script` | map scripts, on ekuma |
| `internal/bot` | bots |
| `internal/proto` | messages |
| `internal/transport` | WebTransport, WebSocket, in memory |
| `internal/match` | seats, joining, who may see what, bots stepping in |
| `internal/host` | runs matches in the lobby, in a process, or on a player's machine |
| `internal/lobby` | queue, rooms, parties, picking heroes, relaying |
| `internal/account` | names, passwords, who is signed in, friends |
| `internal/rating` | ratings, ranks, how far the queue looks |
| `internal/stats` | how matches went, by patch, and the page `/balance` |
| `internal/netclient` | prediction and interpolation |
| `internal/replay` | recordings of matches, as files |
| `internal/view` | drawing, sound, touch, menus |

### What each library is for

- **gobl** runs the build, watch and run tasks. They are a Go module of their
  own in `tools/build`, because gobl is GPL-3.0: it stays a tool and never
  becomes part of the game's programs.
- **ebistack** draws units and works as voxel stacks. The models are made by
  `cmd/mkassets` and stored in ebistack's own sheet format, so they open in
  a staxie editor.
- **tracker** plays the music and every sound effect. All are Impulse Tracker
  files, so they open in a tracker.
- **ui** lays out the menus and the HUD.
- **ekuma** runs map scripts.

### Music

- There is a song for the menu, one for the lobby (the queue, a room, picking
  and the way into a match), one for each map, one for a win and one for a loss.
  They share a theme, a leap of a fifth upwards, so that they belong together.
- `cmd/mkassets/songs.go` has them as chords and tunes in text, and
  `music.go` arranges them. All are in one file, `music.it`, because they share
  their instruments, which are most of its size. `music.json` says where each
  begins.
- A map's song holds back its drums and tune while nobody is near and brings
  them in as enemies come. The other songs play in full.
- One song fades before the next begins, except that a win or a loss is
  heard at once.
- A map's song is found by the name of the map's folder. It isn't in `map.json`,
  because the balance page tells patches apart by what is in there, and
  music doesn't change how matches go.
- The tests of `cmd/mkassets` measure that songs are about equally loud, never
  too loud for the sound card, go round where they should, and that no long
  note grates on its chord. Whether they are any good takes ears:
  `WAV=DIR go test -run TestSongs ./cmd/mkassets` writes them to listen to.

### Ratings and matchmaking

As K asked: players have a rating, the queue looks for people of about the
same one, how far it looks grows with waiting, bots fill in after 3 minutes,
and players can opt out with **Any rank**. The rest are defaults, all in
`internal/rating/ladder.json`:

| Rule | Value | Name |
|---|---|---|
| Everyone starts at | 1000 | `start` |
| How it moves | Elo for teams: a team is as strong as its players' average | `spread` |
| One match moves it by at most | 24, or 48 in a player's first 10 | `step`, `stepNew`, `newGames` |
| How far the queue looks | 100 either way, and 3 more each second: 280 after a minute, 637 at 3 minutes | `range`, `widen` |
| Bots fill the empty seats after | 3 minutes | `botsAfter` |
| Ranks | Clay, Copper 800, Iron 950, Silver 1100, Gold 1250, Diamond 1400 | `ranks` |

- Two players meet once each is within the **other's** reach. So opting out
  widens a player's own search, but never forces them on someone who hasn't
  opted out and hasn't waited long enough.
- A party is matched as one player with the rating of its strongest member, so
  that a strong player can't reach beginners through a friend who is one.
- The six are split into the fairest teams: equal numbers, then equal
  ratings, and no party on both. Heroes come later, so the queue knows nothing of roles.
- Only matches from the queue count. Practice, custom and self-hosted games
  don't, and neither does a match with people on one side only.
- Each bot seat makes a match count for a sixth less.
- Leaving gains nothing from a win and costs a loss in full. A match everyone
  abandons doesn't count.

Ratings are kept in one file, `lobby -ratings ratings.json`, rewritten after
each match that counts.

### Picking heroes

As K asked, heroes are picked in a lobby of 30 seconds before the match, where
anyone may pick any hero. That goes for the queue, practice and custom games.
The rest are defaults:

- **Ready.** The match starts early once every person has said so. Picking
  another hero takes it back.
- **No restrictions.** Two on a team, or all three, may play the same hero.
- **Own team's picks show, the other team's don't,** or the last to pick would
  have the better of it.
- **Bots** take the roles their team still lacks, and change with its picks.
  Which hero of a role they like differs from match to match.
- **Doing nothing** plays the hero last played.
- **Leaving calls the match off.** People from the queue go back to it with the
  time they had waited, people from a room to the room. A party that has lost
  somebody doesn't look on without them. There is no penalty
  yet. Someone whose connection breaks has 8 seconds to come back.

The time is `pickTime` in `internal/data/rules.json`, or `lobby -pick-for 20s`.
It all happens in the lobby (`internal/lobby/draft.go`): a match still starts
with its seats and heroes settled.

### ARAM

All random, all middle, as K asked: one lane, and each player picks only from three
heroes dealt to them.

- **The deal is even.** Each seat has one across from it on the other team. One
  is dealt any three heroes, the other three of the same roles, by chance. So
  if one team is offered a support, so is the other, and as often, whether anybody
  takes it or not. Bots' seats are dealt to as well, and bots keep to that.
- **A role can be missing**, by the deal (about 1 match in 20) or as nobody picks it.
- **Each seat is dealt to by itself**, so two of a team can be offered the same
  hero. Dealt without repeats, a team would see 9 of the 12 heroes, and
  every role always.
- One's own three show, not those of others. The rest is as when picking
  usually: 30 seconds, ready, the own team's picks. Doing nothing plays the first
  of the three, or the hero last played if it is among them.
- **A queue of its own**, matched by the same ratings, but its matches don't move
  them: chance has too much of a say. For practice and custom games
  the map says it: whoever chooses The Causeway plays ARAM.
- Leaving calls the match off, and the next one deals anew. That lets people
  leave until they like what they get; there is no penalty yet.
- Healing at home, returning there and levels are as in the usual game.

How many are dealt is `aramChoices` in `rules.json`. The dealing is `Deal` in
`internal/lobby/draft.go`. The balance page keeps matches of this queue apart.

### Accounts

As K asked, so that a rating follows the player across devices. How they work
is a default:

- **Guests stay welcome.** Nobody needs an account to play, be rated or join
  a room. A guest's rating belongs to the random id their browser keeps.
- **An account is a name and a password.** No email, so nothing to verify and
  no mail server to run. Making one takes the guest's rating along; signing in
  to an existing one leaves the guest's behind in that browser.
- **A lost password** needs the recovery code shown once when the account was
  made. It sets a new password, signs other devices out and gives a new code.
  Lose both and the account is gone: that is the price of no email.
- **One player, many devices.** They share a rating and a running match, so a
  match can go on on another device: press **Play it here** there. They can't
  queue twice.
- **Names** have 3 to 16 letters, digits, `-` or `_`, whatever the case. An
  account plays under its name; a guest using it is shown as "(guest)".
- A second account is still easy to make, so a strong player can start over
  among beginners. Faster steps in the first 10 matches shorten that; nothing
  prevents it.

Safety:

- Passwords are kept as PBKDF2-SHA256 with 600,000 rounds and a salt each;
  sessions and recovery codes as hashes. `accounts.json` is readable only by
  the user the lobby runs as.
- The sign-in form belongs to the page, not the game, so passwords never pass
  through the WebAssembly and password managers work.
- Signing in ties the browser's session to the account; at most 10 browsers,
  and 90 days after the last visit.
- Limits: 10 wrong passwords for a name, then one a minute; 20 tries from an
  address, then one every 15 seconds; 5 new accounts from an address, then one
  every 10 minutes. Somebody can use up the first to keep a player from signing
  in on a new device, but not from playing where they already are.
- **Serve the lobby over https before letting people in.** On plain http
  passwords and sessions can be read on the way; the form says so.
- Behind a proxy start the lobby with `-proxy`, or everyone shares one
  address's limits. Without a proxy leave it off, or anyone can dodge them.

## Network model

**Server-authoritative**, as agreed. The match server runs the only real
simulation. Clients send orders ("walk that way", "attack this", "cast that
there") and get back what their team can see.

- The server steps 30 times a second and sends 15 snapshots a second.
- The client carries its own hero's walking out at once and corrects it when
  the server answers, using the same `nav` code as the server.
- Everyone else is drawn 0.12 s in the past, between two snapshots.
- Orders are repeated in the next few datagrams, so a lost one costs nothing.
- A snapshot is whole, not a difference from an earlier one: about 0.5 KB, so
  8 KB/s in a quiet match. Delta compression would roughly halve that and is
  left for when it's needed.

### Against lockstep

| | Lockstep | Server-authoritative |
|---|---|---|
| Wallhacks | Every client has the whole match in memory. Nothing can stop a modified one from showing it | Units a team can't see are never sent |
| Other cheats | Caught as a desync, if clients compare | Orders are checked: range, cooldown, sight |
| A slow phone | Everyone waits for it, or it's dropped | Only its own player notices |
| Mobile networks | Late inputs stall all six | Lost packets are covered by the next |
| Coming back after a drop | Replay the match so far | One snapshot |
| Bandwidth | Very low, whatever the unit count | Grows with units in sight |
| Determinism | Must hold to the last bit across browsers and CPUs | Only wanted for tests |
| Your own hero | Moves after a round trip or more | Moves at once, by prediction |
| Server cost | Almost none | A core runs many matches, but not free |

Lockstep's one real gain is bandwidth and server cost. For six players and
some thirty creeps neither is worth what it gives up, on phones least of all.

What is left to a cheater: a script that aims or reacts for them, and reading
what the screen already shows. Neither model prevents those.

### Getting through

Browsers can't open UDP sockets, so classic NAT punching isn't available to
a web page. What is:

1. **WebTransport**: QUIC with datagrams, browser to match server. Nothing
   needs punching when the server has a public address. Used first.
2. **WebSocket through the lobby**: TCP, works anywhere the page loads. Used
   when UDP is blocked, the browser has no WebTransport, or the page isn't
   on https or localhost. One lost packet delays those behind it. The Android
   app isn't held to that last rule and tries WebTransport everywhere.
3. **WebRTC data channels**: the only way two home machines reach each other
   from a browser, with ICE doing the punching. Not built. It would let a
   self-hosted game skip the relay, at the cost of showing players each
   other's addresses, a signalling step in the lobby, and a large library
   (pion) in the match server.

### Self-hosted custom games

`match -host https://lobby.example` puts a room on the lobby whose match runs
on that player's machine.

- The host only ever connects **out**, so routers need no setup. It opens one
  connection for control and one for each player, which the lobby joins to
  that player's own.
- Players and host never learn each other's address.
- Whoever runs a match can cheat in it. So only custom games can be hosted
  this way, the queue never uses such a machine, and the lobby marks results
  as custom.
- `lobby -no-remote-hosts` turns the feature off.
- The relayed bytes pass through the lobby and use its bandwidth: some
  50 KB/s for a full match.

### Friends and parties

As K asked: players can be friends, and friends can make a party to join as a
team. How that works is a default:

- **Friends need accounts.** A guest is somebody else in the next browser, so
  the button brings guests to the sign-in form.
- **One asks by name, the other says yes.** Only then does either see whether
  the other is online or in a match. A request that is turned down just goes
  away. An account has room for 50 friends, those it has asked included, and 50
  requests to it. They are kept in `accounts.json`.
- **A party is made by inviting a friend** who is online and not in a match. It
  holds a team, 3. Anyone in it may invite friends of their own, so not all
  need to know each other. An invitation stands for 2 minutes.
- **The leader says where to**: the queue, practice or a custom room. All of
  the party goes, on one team, bots in what seats are left. In a room anyone
  may still change teams. Only the leader can take somebody out; if the leader
  goes, the next one leads.
- **Together or not at all.** If one leaves the queue, all do. Three pairs are
  six people but no two teams, so the queue doesn't put them together.
- **It outlasts a match and a reload.** Somebody whose connection broke keeps
  their place for a minute.
- Matches of parties move ratings like any other from the queue.
- Limits: 60 requests or answers, then one every 20 seconds; 10 invitations,
  then one every 10 seconds.

It is in `internal/account/friends.go` and `internal/lobby/party.go`.

### Dropped players

A bot takes a hero over as soon as its connection drops, and gives it back
when the player returns. A reload finds the match again. When everyone has
been gone for a minute the match ends.

### Replays

A replay is what the server told one player, message for message, with the tick
each came at (`internal/replay`). The client records it and plays it back to
itself (`internal/netclient/watch.go`): the same scene draws it, with a film in
place of a server.

The other way is to keep the seed and all orders and have `internal/sim` play the
match again. That file would be far smaller and show both sides, but:

- any change to a rule, a number or a bot would spoil every older replay. A
  recording has the rules and the map in it;
- the client would have to carry the simulation, scripts and bots;
- only the server has all orders, so it would have to store and hand out files.
  As it is, servers do nothing for replays, and those that players run
  themselves need no change;
- it would show what a team couldn't see. A recording can't leak anything: its
  player was told all of it.

What follows from that:

- It shows one team's view. Where the enemy went unseen, so it does again.
- Snapshots are whole, so any place can be gone to at once: the last few
  snapshots before it, and the last word on talents, scores and the last death.
- Nothing is predicted. The player's own hero is drawn from snapshots, as late as
  all others.
- A minute is about 130 KB, packed. It is kept in memory until the player saves
  it. A page loaded anew in the middle of a match has only the rest; after a lost
  connection the recording goes on, with a gap.
- A file is read only by a client of the same `proto.Version`. It may come from
  anybody, so nothing in it is trusted: lengths are checked, and what it unpacks to
  is limited.
- A match that is found or running comes before a replay: the replay closes.

### Balance

To see which heroes and talents are too strong, too weak or never picked, the
lobby keeps how each match went and sums it up on `/balance` (`internal/stats`).

- **From the server, not from replays.** A replay has one team's view, lies on a
  player's machine and can be changed there. The match server knows all six heroes
  and all they took, so it says so with its result.
- **Not kept:** matches nobody won, and those on players' own machines, whose
  results nobody can check. Custom games and practice are kept, but marked.
- **A patch** is the name in `patch.json` and a fingerprint of the rules, units,
  heroes and maps, words left out. So a changed number never mixes with what came
  before, and going back to old numbers goes on with the old patch. The file has
  each patch's heroes and talents by name, as later ones may have others.
- **The file** only grows, a line for each match, about 1.2 KB. The lobby
  has all of it in memory; 100,000 matches take 1.6 s to sum up, once after each
  new match for each choice of filters.
- **People and bots are apart.** A person who had left by the end counts as
  neither. Bots choose talents by chance, so how often they take one says nothing.
- **Talents are measured against their level:** everyone who chose at that
  level with that hero. Whoever got to choose at level 12 was in a long match,
  which says more about the match than about the talent. An ultimate's last
  upgrade counts only for those who had that ultimate.
- **Chance is shown.** Each win rate has its 95% range, rows with few matches are
  grey, and flags need 99%.

## Map scripts

A map's `map.js` runs on the match server only; see [MAPS.md](MAPS.md).

- Clock and chance come from the match, so a seed replays a scripted match.
- A script that runs too long is stopped, and the match goes on with the
  usual waves.
- Ekuma has no memory limit. Every match being a process of its own means a
  greedy script can only take its own match down, **if** the process is
  capped: before running maps from strangers, start `match` under a memory
  limit (systemd's `MemoryMax` or a container). `lobby -match` can
  point at a wrapper that does so.

## Touch and screens

- Left thumb: a stick appears where it lands. Right thumb: attack and spells.
- Tap a spell to cast it at the best target; hold and drag to aim; drag to
  **Cancel** to take it back.
- Tapping the ground walks there and tapping an enemy attacks it.
- Mouse: right-click walks and attacks, Q W E R cast at the cursor, G pings, A
  attack-moves, S stops, 1 2 3 take an improvement, Tab shows the scores and, with
  them, T everyone's talents and D the last death.
- **While dead one can look about**: what walks the hero moves the camera instead,
  the stick or the right button held. Dragging the ground moves it too, and so
  does the minimap, after which it stays there. It is back on the hero at its
  respawn. It shows no more than the team sees.
- Every screen shows the same area of ground, so a large monitor sees no
  further than a phone. Portrait sees further along the lanes, landscape
  further across them.

## Icons before words

As K asked, the game is told in icons. Words are left where a picture can't
do: names, numbers, room codes, errors, a map script's own lines and the
sign-in form.

- **What something is called** shows with the mouse on it, or with a finger
  resting on it; letting go then doesn't press it.
- **A level** brings a level-up button. It opens cards with an icon each and
  the change in numbers under it. The words come for the card under the mouse,
  or the one a finger has tapped once; a second tap, or the tick, takes it.
- **The level by the health bar** opens the same cards at any time, with a
  button for each level that has a choice: those behind show what was taken and
  passed over, those ahead what is to come. Until the ultimate is picked, the
  last level shows both ultimates' upgrades.
- **The scoreboard has a second side** with everyone's talents, level by level,
  the other team's too, as K asked. The words come for the one under the mouse
  or tapped.
- **Its third side is the player's last death**: a bar for each of the last 8
  blows in the 5 seconds before it (`recapTime`), as high as its damage, the killing one last. Under a bar is
  what it was and who did it; over them all the damage and the seconds it
  took. A burn is one blow, counted from those 5 seconds on, and a summoned unit's are its
  hero's, under the icon of the pickup or ability that called it. It names whoever did
  damage, hidden or not, by choice: the one thing told of enemies the
  team can't see, besides who killed whom. It doesn't say where they are, and
  only the player who died is told.
- **An upgrade's icon is the ability's own, worked on**, on the ability's
  colour. More range underlines it with a measure, a wider area rings it, less
  cooldown runs a clock hand round it, passing through everyone puts an arrow
  through it, more pulses repeat it, a new effect recolours it. Badges in the
  corners name the change.
- **An upgrade for the hero** starts from a sword, heart, armor or eye.
- **A quest** has a gold mark, its reward as the icon, and what to do as an
  icon and a number.
- **An ability's button** wears the badges of what it has been improved by.

All of that is worked out from the hero's JSON, so a new upgrade needs no
artwork. A new ability or hero needs one icon, named after its id, in
`internal/view/icons.txt`: 16 lines of 16 characters. Without one an ability
borrows that of another that works like it, and a hero its role's.

## The Android app

`tools/android` has ebitenmobile make a library of `mobile/play`, then Gradle
the app in `mobile/android`. The view asks for what a page or a phone has to do
for it through one interface, `view.Device`: keep settings, ask for a line of
text, say where the notch is, open the sign-in form, save and open a file. The page does it for
browsers and two Java classes do it for Android.

- **Text** comes from Android's own boxes, never the game's, so keyboards and
  password managers work. The game doesn't wait for the answer.
- **Files** go through Android's own picker, so the app needs no permission.
- **Back** does what Escape does. Where there is nothing to close the app goes
  to the background; a match goes on without its player, as in a browser.
- **The lobby's address** is built in or asked for. Each lobby gets a session
  secret of its own: with another lobby's it could pass for the player there.
- **Match certificates** are signed by nobody. The app accepts only the one
  whose hash the lobby named, the rule browsers go by.
- A phone and the servers must be of the same version. An old app is told so;
  a page is never old, since the lobby serves it.
- iOS would need the same two things: a build with ebitenmobile, and a thin app
  that does what `play.Phone` asks.

## Limits today

- The Android app has been compiled and tried only in parts: its Go code
  against a simulated phone, its Java code against stand-ins for Android's
  classes. It hasn't run on a phone yet.
- Five maps, one of them for ARAM; twelve heroes.
- Replays show one team's view, and only in the version they were made with.
- No chat or spectators, and no way to mute a team mate's pings.
- Friends are added by typing their name, not from a match one has just played.
  Nobody can be blocked, only turned down.
- Bots play fair but plainly. Between bots a match lasts about 9 minutes on
  Twin Roads, 10 on High Moor and Mainspring and 12 on Moon Hollow; the longest of 480
  took 25.
  To make matches shorter, structures got half the health they had and creeps
  grow by 15% a minute, not 10%. Heroes' damage was left alone on purpose: no one
  cast should beat a hero at full health, let alone a team. The most one can do is
  67%, by a whole Cinderfall with its last upgrade on a Cinder of level 12 who
  stays in it. In 1200 matches before there were priests, 400 on each map, each hero won between 44%
  (Wick, Gloam) and 59% (Hail), the three newest between 49% and 54%. Team 1 won
  634 of them, and 626 of 1200 between two teams of Basalt, Cinder and Wick: it may
  have it a little easier, but that is still within chance. How heroes fare between
  people is not known yet.
- The lobby keeps everything in memory: restarting it forgets rooms, parties
  and the queue (ratings, accounts and friends are kept), and it can't be spread over several machines.

## Open choices

Each works as described above until you say otherwise.

1. **Name.** Gatepath is a placeholder.
2. **Items and gold.** Left out, so power comes from levels and quests.
3. **Leaping shut gates.** Allowed for leaping heroes.
4. **Pick restrictions.** None but in ARAM: any hero, any number of times. And nothing
   happens to those who leave while picking.
5. **Match length.** About 9 to 12 minutes, tuned for phones.
6. **Direct connections for self-hosted games** (WebRTC), against relaying
   everything.
7. **A licence for this repository.** None is set, so nobody else may use it.
   ebistack has no licence file in its repository either; it is used here on
   K's word that it is K's own.

## Licences of what it builds on

ekuma is 0BSD; tracker and ui are MIT; Ebitengine is Apache-2.0; quic-go and
webtransport-go are MIT. ui's fonts have terms of their own, listed in its
`fonts/README.md`: include them with a release. gobl is GPL-3.0 and is used
only as a build tool. All art, sound and music here is made by this
repository's own code.
