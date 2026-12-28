# Gatepath

A 3v3 MOBA for the browser, phones first, in Go. Lanes run up a portrait
screen; each team breaks through gatepaths, fells a core defender and takes
the core. "Gatepath" is a working title.

![On a phone](docs/phone.png)
![On a desktop](docs/desktop.png)

(Both were drawn by a software renderer while testing, not taken from a browser.)

- A **lobby** server with matchmaking and custom rooms, a **match** server
  started for each match, and a **client** that runs in the browser as
  WebAssembly.
- The match server decides everything and sends each team only what it can
  see. Clients predict their own hero. Traffic goes over WebTransport (QUIC)
  where it can and WebSocket where it can't.
- Players are rated, and matched with others near their rating. Accounts carry
  a rating between devices; guests can play too.
- Players can host custom games on their own machine, relayed by the lobby.
- Two maps, each with a script; three heroes for each role; bots.
- Pings: look here, help, defend, attack, retreat. Bots answer them.
- Heroes are picked in a lobby of 30 seconds before each match.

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

Players' ratings and accounts are kept in `ratings.json` and `accounts.json` in
the folder the lobby runs in; `-ratings` and `-accounts` name other files. Back
both up. Use https once people have accounts. `-bots-after 5s` skips the
three-minute wait for people while testing.

### Host a custom game yourself

```sh
bin/match -host https://play.example.com -name "Your name"
```

It prints a room code; players enter it under **Custom game**. No router
setup needed.

## Controls

| | Touch | Mouse and keys |
|---|---|---|
| Walk | left thumb, anywhere; or tap the ground | right button |
| Attack | the sword; or tap an enemy | right button on an enemy; A attacks along the way |
| Spells | tap to cast, drag to aim, drag to Cancel | Q W E R at the cursor |
| Ping | ping button, then press a place and slide | hold G or the middle button at a place and slide |
| Return to spawn | house button, then 5 seconds unhurt and still | B |
| Improve | tap the level-up mark, a card, then the card again | 1 2 3 |
| Talents, taken and to come | tap your level | click your level |
| Scores and menu | tap the menu | Tab, Esc |
| Everyone's talents | the arrows on top of the scores | the same, or T |
| What is this? | rest a finger on it | point at it |

## Change the game

- Rules, creeps and towers: `internal/data/rules.json`, `units.json`.
- Ratings, ranks and matchmaking: `internal/rating/ladder.json`.
- Heroes: `internal/data/heroes/*.json`, and a model in `cmd/mkassets`.
- Icons: `internal/view/icons.txt`, drawn in text.
- Maps: `maps/`; [docs/MAPS.md](docs/MAPS.md) says how.

`go test ./internal/data ./internal/mapfile` says if something doesn't fit.
