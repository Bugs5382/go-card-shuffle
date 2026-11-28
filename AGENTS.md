# AGENTS.md - go-card-shuffle

Guide for AI agents working in this repository. Pair with `CLAUDE.md` (the working agreement and
hook-enforced rules). Keep this file current when the build, layout, or public API changes.

## What this is

Unbiased card shuffler in Go for any card type, with shoes and verifiable commit-and-reveal. Standard library only.

A Go library only: no Node.js, no npm, no WebAssembly. Rules to keep when changing it: production code draws randomness from `crypto/rand` only and never imports `math/rand` (a test enforces it); every index is drawn by rejection sampling; a failed entropy read returns an error, never a fallback; there is no seed in the production API (seeded sources live in a separate, clearly named test API); every shuffle record names its mode; the package claims no certification.

## Using go-card-shuffle

Consumers create a shuffler with `shuffle.New(mode)`, `shuffle.ModeFromString` or `shuffle.NewFromEnv` and shuffle a slice of any type. Modes `standard` and `gli19` both work; `gli19` is built to GLI-19 Chapter 3, is not certified, and refuses to run (typed `SelfTestError`) when a self test fails. An unknown mode is an error, never a silent default.

## Layout

The package sits at the module root.

- `doc.go` - package documentation
- `.github/workflows/` - CI (Go lint and test, security, golic, DCO, PR checks)

## Build, test, lint

- Build: `task build` (`go build ./...`)
- Test: `task test` (`go test ./...`); no service or fixture is needed
- Lint: `task lint` (gofmt, golangci-lint, yamllint)
- License headers: `task license` (check) and `task license:fix` (golic writes the Apache-2.0 header; needs `$(go env GOPATH)/bin` on PATH)

## Logging

Follow the logging rules in `CLAUDE.md`. In short:

- Log generously: entry and exit of significant operations, decisions and branches, retries, state
  changes, external calls (target, duration, outcome), and every error with its context.
- Levels: `trace` for step-by-step detail, `debug` for flow, `info` for lifecycle, `warn` and
  `error` for problems. The environment filters the volume, so err on the side of too much.
- Environments: local dev `trace` with `LOG_FORMAT=console` (never JSON), dev cluster `debug`,
  qa/staging `info`, production `error`. Every cluster environment logs JSON. Set levels through
  `LOG_LEVEL` and `LOG_FORMAT`, never in code; local settings live in the run target or
  `.env.example`.
- Never log secrets, tokens, or personal data, not even at `trace`. Log an opaque or keyed ID.

## Conventions and gotchas

- See `CLAUDE.md` for the branch/commit/PR rules; they are enforced by the git hooks in
  `.claude/hooks` (run `bash .claude/hooks/install.sh` once per clone).
- Open every PR as a draft. CI skips drafts, so run the full checks locally, push once they pass,
  and mark the PR ready when the work is finished; see CLAUDE.md "CI and Actions minutes".
- Go only. Do not add package.json, npm, WASM or any Node tooling.
- Stay generic: no product names or game-specific wording in code, tests, examples or docs.
- Commits carry a DCO sign-off (`git commit -s`); CI checks it.
- No attribution trailers and no AI references anywhere.
