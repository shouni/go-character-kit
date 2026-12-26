# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What this is

`github.com/shouni/go-character-kit` is a small **library module** (no `main` package, no binary)
that loads, validates and looks up character definitions — `id`, `name`, `seed`, `reference_url` /
`reference_urls`, `visual_cues`, `is_default` — for image and comic generation pipelines.

It does nothing else. It builds no prompts, calls no AI, touches no network or filesystem beyond
the one embedded JSON in `assets`. The module has **zero dependencies**: `go.mod` lists nothing
but the `go` directive, and the tests use the standard library alone. Keep it that way — a
`require` here reaches every consumer, and a definition-holder is the last place that should
drag one in.

Which repositories read these definitions is a question for the sibling `go.mod`s, not for this
file — a list written here goes stale and some of those repos are private:

    grep -l "shouni/go-character-kit" ~/GolandProjects/*/go.mod

## Commands

```bash
go build ./...
go vet ./...
go test ./...
go test ./character -run TestWithSeedOverride -v   # single test
test -z "$(gofmt -l .)"                           # CI fails on unformatted files
golangci-lint run                                 # config in .golangci.yml
```

`.github/workflows/ci.yml` is a thin caller of the shared
`shouni/workflows/.github/workflows/go-ci.yml@v1` and passes no inputs, so it gets that
workflow's defaults (build / vet / gofmt / race test, golangci-lint, govulncheck) on `main` and
`develop`. The job list and the linter pin live in that shared workflow, not here.

## Packages

Two packages, at the repository root — no `pkg/` prefix.

- **`character`** — the data model (`Character`), the validated collection (`Characters`), JSON
  parsing, the lookup helpers, and `Live`, the holder that swaps in a reloaded roster
  (`live.go`). Depends on nothing.
- **`assets`** — one function, `LoadCharacters()`, over a `go:embed`-ed
  `assets/characters/characters.json`. It is a separate package **because the embedded roster is a
  convenience, not part of the model**: a consumer supplying its own JSON imports `character` only
  and never carries the bundled bytes in its binary. Everything `assets` knows how to do is
  `character.ParseCharacters` on a fixed byte slice.

## Design decisions

- **Validated at construction, read-only afterwards.** `NewCharacters` / `ParseCharacters` are the
  only doors in, and both run `validateList` before anything is stored. The input list is deep-copied
  (`cloneList`), and every accessor — `All`, `GetCharacter`, `GetDefault`, `GetCharacterWithDefault`
  — hands back a copy too. There is deliberately no path by which a character definition can change
  while a generation run is in flight: the whole point of the type is that the seed and the
  reference URL a pipeline read at panel 1 are the same ones it reads at panel 12. `WithSeedOverride`
  follows the same rule — it derives a **new** collection through `newValidated` rather than mutating
  the receiver, and returns the receiver unchanged when the ID does not match.
- **Reloading swaps the pointer, never the collection** (`Live`, v1.6.0). Services that read a
  shared `characters.json` used to need a restart to see an edit; `Live` holds an
  `atomic.Pointer[Characters]` and `Reload` / `Watch` replace it when the source's bytes change.
  It keeps the immutability rule above intact: a run calls `Current()` once and keeps that
  `*Characters`, so panel 1 and panel 12 still read the same roster even when a reload lands in
  between. **The kit still does no I/O**: the caller passes a `Source` (`func(ctx) ([]byte,
  error)`) that reads wherever the roster lives, and the kit only compares bytes and parses.
  Identical bytes skip the parse (and keep the pointer, so a caller caching per roster can
  compare pointers). **A failed read or parse keeps the last good roster** and is reported
  through `OnReloadError` on every check until fixed, because a typo in a shared file must not
  take characters away from a running service; only `LoadLive`'s initial load is strict, since a
  process with no roster has nothing to fall back to. `NewLive` (no source) never reloads, so a
  consumer takes a `*Live` whether the roster is fixed or not, and `Watch` returns at once for it
  or for a non-positive interval, so callers can start it unconditionally.
- **"Not found" is decided by the type, not by every caller.** `GetCharacterWithDefault` falls back
  to the `is_default` character for an unknown or empty ID, so consumers do not each write a nil
  check plus their own answer to "then who?". `GetCharacter` still returns `nil` for callers that
  genuinely need to know. Validation enforces **at most one** `is_default`, which is what makes the
  fallback a single well-defined answer; more than one is rejected with all the offending IDs
  listed. Every method is also nil-receiver safe (`Len` → 0, `All`/`GetCharacter` → nil), so an
  optional roster needs no wrapper.
- **Reference images are chosen by aspect ratio.** `Character.ReferenceURLFor(aspectRatio)` prefers
  the `reference_urls` entry matching the ratio being generated and falls back to the
  aspect-agnostic `reference_url`. The same character needs a different reference depending on the
  target shape — feeding a wide three-pose sheet into a portrait keyframe is what makes colours,
  props and hair drift between generations. The rationale sits on the `ReferenceURLs` field's doc
  comment; keep it there when the field changes.
- **`reference_url` is optional.** A new character has no image until her first design sheet is
  drawn, and that sheet has to come from `visual_cues` alone: generation prompts treat an attached
  reference as the ground truth, so a blank placeholder (a stopgap once used for a new character)
  would be "the truth". `ReferenceURLFor` therefore returns `""` for such a character, and callers
  must skip it rather than attach it — panels, pages and cover art already did. A
  whitespace-only value is still rejected: it is a typo, not "no reference".
- **Supplementary sheets live in `sheets`, keyed by a closed list of kinds** (`SheetExpressions`,
  `SheetOutfit`, `SheetParts`). They are not reference images: the anchor stays full-body only,
  because insets and detached parts on an anchor made the model split or fuse figures, so the face
  in several moods and the accessories laid out singly get sheets of their own, attached next to
  the anchor when a caller needs them (cover art with the parts sheet, to keep the
  armband on the right arm). Unknown kinds are rejected like unknown fields. `SheetKinds()` returns
  a copy so a caller cannot widen what validation accepts.
- **A look is a difference, resolved at lookup** (`look.go`, v1.7.0). An outfit for one work used to
  need a second character, which copied every cue and appeared in rosters as another person. A look
  stores only `drop_cues` / `add_cues` and its images, and `GetCharacter("id@look")` builds the
  dressed character, so consumers that pass IDs through need no change. `drop_cues` must match a cue
  exactly: a reworded cue would otherwise stay beside its replacement. Once a look has its own
  `reference_url`, the character's images are not used at all, because they show the replaced
  outfit and an attached image outweighs the text.
- **Field names are validated too, and lookups tolerate padding.** `ParseCharacters` decodes with
  `DisallowUnknownFields` and rejects trailing data, for the same reason ratio keys are checked: a
  typo like `"sead"` or `"referense_urls"` used to parse cleanly and just silently change the
  output (seed nil, ratio-specific reference falling back to the default). On the other side,
  `GetCharacter` / `WithSeedOverride` trim the *lookup* key (`lookupKey`), because IDs arrive from
  model output and forms; the definition side already forbids padded IDs, so trimming loses
  nothing — and without it every caller writes `GetCharacter(strings.TrimSpace(id))`, which four
  did. Reference URLs are held to the same rule as IDs — padded ones are rejected at construction —
  so a validated character's `ReferenceURLFor` never returns whitespace and callers can drop their
  `TrimSpace` around it. **Bumping this in a consumer is a behaviour change for its production
  roster**: a `characters.json` with an unknown field now fails at startup instead of loading.
- **Ratio keys are validated for shape, not for membership.** `aspectRatioKeyPattern` accepts any
  `\d+:\d+`, so this module has no opinion on which ratios exist — that vocabulary belongs to the
  generation kits. The check exists only to catch the typo (`"16x9"`) that would otherwise fail
  silently as a lookup miss that quietly falls back to `reference_url`.
- **ID matching is case-insensitive** (`byID` is keyed on the lower-cased ID, and duplicates that
  differ only in case are rejected at construction). IDs arrive from AI output and hand-written
  JSON alike, so a case difference should not decide who gets drawn.
- **`Seed` is `*int64`, not a bare `int64`.** Nil means "this character pins no seed", which a
  consumer must be able to tell apart from a real seed of 0 (to pick its own seed instead). Whether
  to send a registered seed at all is the consumer's call, not this module's: some image models
  refuse seeds, so the comic pipeline stopped sending them, while other consumers still use them.

## Conventions

- **English everywhere in code and docs** (moved 2026-11-10; do not mix Japanese back in):
  comments, doc comments (pkg.go.dev style), error and validation messages, log and panic
  messages, and test assertion messages. Error strings follow Go style — lowercase, no trailing
  punctuation (ST1005). Japanese stays only as data, such as character definitions whose text
  becomes prompt input. Subtest names (`t.Run` / table `name` fields) are English
  too.
- Tests are standard-library only (`testing` + hand-written comparisons), table-driven where the
  cases justify it, and named for the behaviour they pin (`TestAccessorsReturnCopies`,
  `TestNilReceiverSafety`). The copy-on-read and nil-receiver guarantees above are load-bearing for
  the consumers, so they each have a dedicated test — do not fold them into a broader case.
- README.md is the user-facing entry point (definition format, validation list, usage), in
  English; `README.ja.md` is its Japanese version, and the two are updated together. Keep the
  field table and the validation list in sync when changing either.
