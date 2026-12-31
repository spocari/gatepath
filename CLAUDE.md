# CLAUDE.md

README.md has the commands, docs/DESIGN.md the rules and reasons. Keep both
true in the commit that changes them.

- `go vet ./... && go test ./...` before each commit; `gofmt -l .` prints
  nothing; `GOOS=js GOARCH=wasm go build -o /dev/null ./cmd/client` still
  builds. `go test -short ./...` leaves out the slow bot matches.
- The client must not import `internal/lobby`, `internal/host` or
  `internal/match`: they pull server code into the wasm. What both sides need
  goes in `internal/proto`.
- `internal/nav` runs on both sides. A change that makes it answer
  differently on one breaks prediction.
- `internal/sim` uses no clock, no global random numbers and no map
  iteration that changes the outcome: `TestSameSeedSameMatch` holds it to that.
- Raise the name in `internal/data/patch.json` when a release changes how
  matches go. `internal/stats` never names a player, and what it writes to
  `matches.jsonl` must stay readable: old patches are only there.
- Raise `proto.Version` when a message changes.
- Numbers belong in `internal/data/*.json`, not in code.
- Never send a client what its team can't see. `TestNoLeaks` checks.
- `assets/` is made by `cmd/mkassets`; change that, not the files. All art,
  sound, names and maps are original: keep it so.
- gobl is GPL-3.0. Import it only in `tools/build`.
- The screen speaks in icons, not words: give a new button an icon and a
  `data-hint`, a new effect a badge (`b-…` in `internal/view/icons.txt`).
  `TestIcons` finds what is missing.
- Smooth circles and lines are dear to draw. A picture made of several that
  doesn't change goes through `icons.once`.
