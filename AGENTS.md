# plugin-http — agent rules

> The org rulebook is the umbrella [`AGENTS.md`](https://github.com/opencharly/opencharly/blob/main/AGENTS.md)
> (opencharly/opencharly). It governs this repo. This file adds the rules only this repo has; read
> the org rulebook first. The D-numbers are rows of the umbrella's
> [`DESIGN.md`](https://github.com/opencharly/opencharly/blob/main/DESIGN.md), and the `http` word's of this
> repository's [`DESIGN.md`](DESIGN.md).

## C0 for this repo

- `/charly-internals:plugin` — before any change to the verb or its manifest.
- `/charly-internals:go` — before any change to Go code or to `schema/http.cue`.
- `/charly-check:check` — before a check is written or run.

## One implementation asks, from the venue

*Enforces: C3 (D-HTTP-1, D-HTTP-2), C4.* **When:** you change how the verb reaches a server. **Do:** open every
connection with the host method `forward`, those of a redirect too, and read certificate authorities in the venue.
Never add a second way, such as `curl`: a field that only one of two ways knows passes unread in the other.
**Done when:** `TestTheAnswerOfAServerOfTheVenueIsCompared`, `TestACertificateIsJudgedAsInTheVenue` and
`TestNoConnectionOutlivesTheCheck` pass. *Detail:* `/charly-internals:plugin`.

## The schema is the one source of the input

*Enforces: C4 (D-HTTP-1, D-HTTP-2).* **When:** you change what a check may write under `http`.
**Do:** edit `#HttpCheck` in `schema/http.cue` and run `go test ./params -update`, which writes
`params/cue_types_gen.go`. `#HttpCheck` describes the value under the word, never the word as a key, and
none of the check's own fields, such as `run_as`, `timeout` and `retry`: they are `spec`'s, the same for
every verb. **Done when:** `TestTheSchemaTakesAnAddressOrAnEndpoint` has a case for the change, and
`go test ./...` passes without `-update`. *Detail:* `/charly-internals:go`, `/charly-check:check`.

## The gate

Before a push, run the commands of every class the change has, in this repository's root.

| Change class | Command |
|---|---|
| Go code or the schema | `go vet ./...`, `golangci-lint run ./...`, `go test -race ./...` |
| A `charly.yml` | `charly box validate` |

## Where things are documented

- `README.md` — what the verb does and how a check uses it.
- `schema/http.cue` — the input the verb takes.
