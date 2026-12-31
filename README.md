# Gatepath

A 3v3 MOBA for the browser, phones first, in Go. Lanes run up a portrait
screen; each team breaks through gatepaths, fells a core defender and takes
the core. "Gatepath" is a working title.

![On a phone](docs/phone.png)
![On a desktop](docs/desktop.png)

(Both were drawn by a software renderer while testing, not taken from a browser.)

- A **lobby** server with matchmaking and custom rooms, a **match** server
  started for each match, and a **client** that runs in the browser as
  WebAssembly, or as an Android app.
- The match server decides everything and sends each team only what it can
  see. Clients predict their own hero. Traffic goes over WebTransport (QUIC)
  where it can and WebSocket where it can't.
- Players are rated, and matched with others near their rating. Accounts carry
  a rating between devices; guests can play too.
- Players with accounts can be friends, and up to three friends can form a party
  to play on one team.
- Players can host custom games on their own machine, relayed by the lobby.
- Five maps, each with a script; four heroes for each role; bots.
- ARAM, all random, all middle: one lane, and each player picks from three
  heroes dealt to them. Both teams are offered each role as often. It has a queue
  of its own; for practice or a custom game choose its map, The Causeway.
- On Moon Hollow, by night, a stone wakes after 3 minutes. The team that holds it
  for 30 seconds gets the Nightshift, a monster that pushes the lane the enemy is
  stronger in. The stone wakes again 3 minutes later.
- On Mainspring, a works of brass and iron, a cannon is loaded after 2:30. The
  team that holds it for 12 seconds has it fire four shells at the enemy's
  foremost buildings, the least damaged first. It is loaded again 2:30 later.
  Stand still on the spring beside your core, and it throws you to the cannon.
- A priest walks with each wave and slowly heals the creeps and summons around it.
  Kill it and it leaves an orb: touch it to heal yourself and the team mates near
  you by 15%. It is your team's for 5 seconds, then anybody's.
- Pickups appear on the map every 75 seconds: a turret, a golem, a healing ward,
  an escape, stronger spells or faster attacks. Stand still on one to take it.
- Out of combat for 5 seconds, a hero can take 3 to mount up and go 40% faster,
  until it is hurt, stunned, rooted, attacks, uses an ability or is moved by something,
  a team mate too.
- Pings: look here, help, defend, attack, retreat. Bots answer them.
- Taunts: laugh, wave, yawn, dare, cry. Both teams see them.
  Bots taunt too, and a taunt may bait them into a fight they can't win.
- Heroes are picked in a lobby of 30 seconds before each match. It begins with
  10 seconds to walk about behind the first gates.

Read [docs/DESIGN.md](docs/DESIGN.md) for the rules, the reasons and what's
open, [docs/MAPS.md](docs/MAPS.md) to make maps and
[docs/PROTOCOL.md](docs/PROTOCOL.md) for the messages.

## Run it

Needs Go 1.27 or newer.

```sh
go mod tidy                     # once: writes go.sum
go -C tools/build mod tidy      # once
go -C tools/build run . run     # builds all, then serves http://localhost:8080
```

Open http://localhost:8080 and press the robot to practice
with bots. For a phone on the same network, open `http://<this computer's address>:8080`.

| Task | |
|---|---|
| `go -C tools/build run . watch` | build, serve, and again on every change |
| `… run` | build and serve, each match a process of its own |
| `… web`, `… servers`, `… all` | build only: `web/dist`, `bin/` |
| `… test` | vet and all tests |
| `… balance` | 40 matches between bots |
| `… assets` | make the art and sound again after changing `cmd/mkassets` |
| `… desktop` | the game in a window, against a lobby on this machine |
| `… android`, `… android-install` | the Android app; [see below](#on-android) |

The tasks use [gobl](https://github.com/kettek/gobl). Without it:

```sh
GOOS=js GOARCH=wasm go build -ldflags="-s -w" -o web/dist/client.wasm ./cmd/client
go run ./tools/pack
go build -o bin/ ./cmd/lobby ./cmd/match
bin/lobby
```

The window build on Linux needs Ebitengine's
[usual headers](https://ebitengine.org/en/documents/install.html).

### On the internet

```sh
bin/lobby -addr :443 -cert cert.pem -key key.pem -public play.example.com -udp :0
```

Browsers offer WebTransport only to https pages (and localhost), so with
plain http everyone plays over WebSocket. Match servers take a free UDP port
each: leave the ports open to them, or give `-udp ""` to send everyone
through the lobby. Behind a proxy that does TLS, leave `-cert` out and add `-proxy`.

Players' ratings, and accounts with their friends, are kept in `ratings.json` and `accounts.json` in
the folder the lobby runs in; `-ratings` and `-accounts` name other files. Back
both up. Use https once people have accounts. `-bots-after 5s` skips the
three-minute wait for people while testing.

### Balance

`/balance` on the lobby, such as http://localhost:8080/balance, shows in tables how
every hero, talent, build, matchup and map does: how often it is picked and
wins, map by map, and what changed since the patch before. It can be filtered,
sorted and saved as CSV, and flags what is picked or wins too much or too
little. Anybody who can open the lobby can open it; it names no players. To keep
it to yourself, have your proxy turn `/balance` away.

It is made from `matches.jsonl` in the folder the lobby runs in (`-matches` names
another), to which every match that was won is added. Back it up: it is the only
record of older patches.

**When you release changes, give the patch a new name in
`internal/data/patch.json`.** Changed numbers and maps are told apart even if you
forget, but changed code isn't. Build and restart the lobby and the match server
together.

Bots can fill the tables before people do. They show under **Played by: Bots**:

```sh
go run ./cmd/botmatch -n 200 -map highmoor -record matches.jsonl
```

### On Android

The browser is enough to play on a phone. The app is the same client built
natively with [ebitenmobile](https://ebitengine.org/en/documents/mobile.html).
It uses WebTransport on plain http lobbies too, which browsers don't.

Needs [Android Studio](https://developer.android.com/studio). In its settings
under **Languages & Frameworks > Android SDK**, have:

- **SDK Platforms**: Android 16 (API 36)
- **SDK Tools**: NDK (Side by side), 28 or newer, and Android SDK Platform-Tools

Then, with a phone on USB and
[USB debugging](https://developer.android.com/studio/debug/dev-options) on:

```sh
go mod tidy                          # once: the app brings a few more modules
go run ./tools/android -install      # builds, installs, starts
```

Without `-install` it only makes
`mobile/android/app/build/outputs/apk/debug/app-debug.apk`, to be copied to a
phone. `-target android/arm64` is faster and fits nearly every phone.

On its first start the app asks for the server's address. For a lobby on your
computer that is the computer's address on the home network, such as
`192.168.1.5`: http and port 8080 are filled in. The computer's firewall has to
let the lobby and match programs in. To change it later, open **Custom game**.
To build an app for one lobby, which then doesn't ask:

```sh
go run ./tools/android -lobby https://play.example.com
```

For a store, first choose your own `applicationId` in
`mobile/android/app/build.gradle`, then run it with `-bundle` and sign the
`.aab`. To work on the app in Android Studio, run it with `-library`, then open
`mobile/android`. Android 8 or newer.

### Host a custom game yourself

```sh
bin/match -host https://play.example.com -name "Your name"
```

It prints a room code; players enter it under **Custom game**. No router
setup needed.

### Play with friends

All need an account: press the person next to your name. Then press the two
people with a heart, then the one with a plus, and type your friend's name. Once
they have said yes, the button beside their name asks them into your party, and
whoever began it starts the match for all of you.

### Watch a match again

Every match is recorded while you play it. When it is over, the arrow into the
tray beside **Continue** saves it as a `.gpreplay` file, about 130 KB for each
minute. The film on the first page opens such a file, and also has the match you
played last, until you leave the game or play another. In a browser and in the
window you can drop a file on the game instead.

A browser downloads the file, the app asks where to put it, and the window
writes it to `replays/` where it was started; there it asks for the file to open
on the terminal. The window can also start with one:

```sh
go run ./cmd/client -replay replays/gatepath-twinroads-2026-12-31-1504.gpreplay
```

You see what your team saw. A replay can be watched only with the version of
the game it was made with.

| In a replay | Touch | Mouse and keys |
|---|---|---|
| Stop, go on | the first button | the same, or Space |
| Faster, up to 8x, then half speed | the second button | the same, or Up |
| Go elsewhere | press or drag on the bar; marks are heroes' deaths | the same, or Left and Right for 10 seconds |
| Look about | drag the ground, or the minimap | the same |
| Go with the hero again | the person | the same |
| Leave | the door | the same |

## Controls

| | Touch | Mouse and keys |
|---|---|---|
| Walk | left thumb, anywhere; or tap the ground | right button |
| Attack | the sword; or tap an enemy | right button on an enemy; A attacks along the way |
| Spells | tap to cast, drag to aim, drag to Cancel | Q W E R at the cursor |
| Take a pickup | stand still on it, 2.5 seconds unhurt | the same |
| Use a pickup | its gold button: tap, or drag to aim | F at the cursor |
| Ping | ping button, then press a place and slide | hold G or the middle button at a place and slide |
| Taunt, for all to see | press the laughing face and slide | hold V and slide |
| Return to spawn | house button, then 5 seconds unhurt and still | B |
| Mount up | steed button, 5 seconds after combat, then 3 seconds still | Z |
| Improve | tap the level-up mark, a card, then the card again | 1 2 3 |
| Talents, taken and to come | tap your level | click your level |
| Scores and menu | tap the menu | Tab, Esc |
| Mute a player | in the scores, tap their row | in the scores, the speaker beside them |
| Everyone's talents | the arrows on top of the scores | the same, or T |
| What is this? | rest a finger on it | point at it |

## Change the game

- Rules, creeps and towers: `internal/data/rules.json`, `units.json`.
- The patch's name: `internal/data/patch.json`.
- Pickups: `internal/data/pickups.json`; when they appear is `pickups` in `rules.json`.
- Ratings, ranks and matchmaking: `internal/rating/ladder.json`.
- Heroes: `internal/data/heroes/*.json`, and a model in `cmd/mkassets`,
  whose test says if it looks too much like another.
- Icons: `internal/view/icons.txt`, drawn in text.
- Music: `cmd/mkassets/songs.go`, then `go run ./cmd/mkassets`.
- Maps: `maps/`; [docs/MAPS.md](docs/MAPS.md) says how.

`go test ./internal/data ./internal/mapfile` says if something doesn't fit.
