# Protocol

Version 18 (`proto.Version`). Raise it whenever an older client would misread
a newer server; client, lobby and self-hosted machines are refused if theirs
differs. `internal/proto` is the reference, and holds each layout once for
both reading and writing.

## Lobby

A WebSocket at `/lobby`, one JSON object a message.

Client to lobby, `type` and what goes with it:

| type | fields | |
|---|---|---|
| `hello` | `session`, `name`, `version` | first. `session` is a random string the client keeps, so a reload finds its match |
| `queue` | `anyone`, `aram` | wait for a match, with `aram` for one of all random, all middle; sent again while waiting it changes `anyone`, to meet players of any rating, and only that |
| `bots` | `map` | practice, bots in every other seat. Without `map`, or with one there isn't, any map but those for ARAM |
| `create` | `map` | a room on the lobby's servers |
| `map` | `map` | in a room, from its leader: play there |
| `join` | `code` | a room |
| `team`, `start` | `team` | in a room; only its leader starts |
| `hero` | `hero` | when picking: this one, and not ready |
| `ready` | `ready` | when picking: ready, or not after all |
| `here` | | go on with a match whose ticket says `elsewhere`: the player is on it in another window or on another device |
| `leave` | | the queue, room or match. When picking it calls the match off |

| `friend` | `name` | ask the account of that name to be friends, or say yes to one that asked |
| `unfriend` | `name` | no longer friends; or no to a request; or take one's own back |
| `invite` | `name` | a friend who is online, to the party. Without one that makes one |
| `accept`, `decline` | `name` | an invitation from that friend |
| `quit` | | the party |
| `remove` | `name` | from the party, by its leader |

The leader of a party takes all of it along with `queue`, `bots`, `create`,
`join` and, out of a room, `leave`. The others are refused the first three;
`join` takes only themselves. Anyone's `leave` takes the party out of the queue.

Any of them may carry `hero`, which is what the player starts picking with.

The lobby answers with its whole view of the client each time that changes:

```json
{"state": "room", "online": 12, "room": {"code": "PFEEM", "members": [{"name": "K", "team": 0, "leader": true, "you": true}]}}
```

`rating`, `rank`, `games` and `change` (what the last match that counted did)
are always there. In the queue so are `aram`, if it is that one, `queued` (how many wait in it), `waited`, `reach` (how far from
`around` the player is matched just now; absent for anywhere) and `botsIn`,
the seconds until bots fill in. `around` is the player's rating, or that of the
strongest in their party.

Signed in, there may also be `friends`, `party` and `invites`, the names of
friends who want the player in their party:

```json
{"friends": [{"name": "Kim", "asks": true}, {"name": "Ann", "online": true, "playing": true}, {"name": "Bob", "asked": true}],
 "party": {"members": [{"name": "Kay", "leader": true, "you": true}, {"name": "Ann", "away": true}], "invited": ["Bob"]}}
```

`asks` is a request to the player, `asked` one of theirs. Whether somebody is
`online` is said of friends only. A member who is `away` has lost their connection.

`state` is `idle`, `queue`, `room`, `pick` or `match`. While players pick their
heroes there is a `pick`:

```json
{"left": 24310, "team": 0, "map": "highmoor", "seats": [{"name": "K", "team": 0, "hero": "wick", "you": true, "ready": true}, {"name": "Fern", "team": 1, "bot": true}]}
```

`left` is in milliseconds. On a map for ARAM there is an `offer` too, the ids of
the only heroes the player may pick; `hero` with another is passed over. The other team's seats come without `hero`. With
`begun` the match is being started, and nothing can be changed any more. In a match there is a
`ticket`: the match, a secret `token` for the player's seat, and an `offer`,
the ways to reach the match server:

```json
{"webTransport": "https://host:port/wt", "hashes": ["…"], "webSocket": "/m/ID"}
```

`GET /status` tells how many people and matches there are.

### Accounts

`POST /account/register`, `login`, `reset` or `logout`, JSON:

```json
{"session": "…", "name": "Kay", "password": "…", "code": "…"}
```

`session` is the client's own, as in `hello`; it is what gets signed in or
out. `code`, the recovery code, goes with `reset` only. The answer has `error`,
in words to show, or `name`, and after `register` and `reset` a new `recovery`
code. The lobby then sends its WebSocket clients of that session a new state,
whose `account` is the name signed in.

## Match

One connection a player, either:

- **WebTransport** at `/wt`. One stream the client opens, each message on it
  after its length in 4 bytes, big-endian; and datagrams, one message each.
  Unless the server has a real certificate it makes its own, whose SHA-256
  is in `hashes`.
- **WebSocket**, one binary message each. What would be a datagram is sent
  as any other.

Every message starts with a byte for its type. Numbers are little-endian.
*D* marks datagrams, which may be lost, doubled or late.

| | type | | body |
|---|---|---|---|
| client | 1 | Hello | JSON: `version`, `token`, `name` |
| | 2 | Input *D* | up to 6 orders, newest last, each with its number |
| | 3 | Cast | slot (0 to 3, or 20 for the pickup held), aim, target |
| | 4 | Pick | option, how many the client had taken |
| | 5 | Ping *D* | client's clock |
| | 6 | Call | what players know as a ping: kind, place, unit it is on or 0 |
| | 7 | Jeer | what players know as a taunt: its kind |
| server | 65 | Welcome | gzipped JSON: seats, map, and all rules, units and heroes |
| | 66 | Snapshot *D* | tick, part, parts, bytes |
| | 67 | Events | tick, list |
| | 68 | Kit | JSON: what the player has picked, can pick, and quests |
| | 69 | Scores | JSON, once a second. Each seat's `t` lists the options it has taken, by its levels in order |
| | 70 | Pong *D* | the ping, with the server's tick |
| | 71 | Refuse | text; the connection ends |
| | 72 | No | why a cast or a call didn't happen |
| | 73 | Recap | JSON, to the player whose hero died, and again on joining: `span`, the seconds from the start of the first blow to the death, and up to 8 `blows`, the last one last |

A blow is `{"s": 4, "u": -1, "h": 0, "d": 180}`: the seat it came from, or -1
and the kind of unit; how; and the damage. `h` is an ability's slot, with 3 and 4
the two ultimates and from 20 the pickups, or below 0: -1 a basic attack, -2
damage sent back, -3 the map. `u` is -1 as well where it was nobody's. Enemies are
named even if the team never saw them.

Welcome carries the rules and the map, so changing numbers or maps needs no
new client.

### Orders

One a tick, 30 a second: idle, walk a way, walk to a point, attack-move,
attack a unit, stop, return to spawn, mount up. The last two carry a number of the
client's own, counted for both together: one that was broken off starts again only under another. The server carries one out each tick and acknowledges
its number in the next snapshot. The client then takes the server's position
and carries out again what came after.

### Snapshots

15 a second: the player's own hero in full (exact position, speed, how long
it can't move, cooldowns, how far a return to spawn, taking a pickup or mounting
up is, with 1 for mounted, how much of the wait after combat is left, the pickup held), the seconds left until the match begins, then every unit, projectile and area effect the
**team** can see. A shell from a map's cannon (look 255) everybody sees: it flies
from one known place to another. Positions are in 1/256 tile. An ordinary one fits a
datagram; longer ones are cut in parts of 1100 bytes, and one with a part
missing is skipped.

How the map's points stand comes next. Whose they are everybody is told; that
somebody is taking one, only those who see it. With each goes the second of the
match it can be taken from. After them, for each spot, the
pickup the team last knew to lie there: one taken out of its sight stays in.
Last come the healing orbs the team can see: who may take each (255 for either),
how much of its time as that is left, and where it lies.

While there are seconds left, no gate lets anybody through, its own team
neither; the client's prediction has to keep to that. Casts are refused.

A taunt goes to both teams as an event with the unit it is from and no place.

What a team can't see isn't in there, nor in Events. `internal/match` has a
test that holds every message against the true state.

## Self-hosted machines

`match -host` opens a WebSocket to `/host` on the lobby. JSON:

| from | type | |
|---|---|---|
| host | `hello` | `version`, `name` |
| lobby | `code` | the room's code |
| lobby | `start` | `id` and the match's settings |
| host | `ready` or `error` | |
| lobby | `player` | `relay`, a ticket for one use |
| lobby | `stop` | `id` |
| host | `over` | `result` |

For each `player` the host opens another WebSocket, `/host/relay?ticket=…`,
and the lobby copies bytes between it and the player's own.
