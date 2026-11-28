# Source map: GLI19 mode

## Critical files

`GLI19AlgorithmHash` is the SHA-256 over these files, in this order (see `gli19_hash.go` for the exact
method: for each file its name, a zero byte, its length in decimal, a zero byte and its bytes; in `core.go`
the value of the `AlgorithmHash` constant is cut out because it cannot contain its own hash).

| File | What it holds |
|---|---|
| `core.go` | entropy read, rejection sampler `uniform`, Mode 1 shuffle, `Verify()` |
| `drbg.go` | HMAC-DRBG |
| `gli19.go` | the GLI19 shuffler: reseed, Fisher-Yates, per-chunk entropy, schedule, latch |
| `health.go` | entropy health tests |
| `selftest.go` | known-answer vectors, `SelfTestError`, `HealthChecker` |
| `gli19_hash.go` | the hash method and `VerifyGLI19()` |

Not in the hash: `gli19_const.go` (the constants), `record.go` (record format), tests, docs.

## Pinned value

The pinned value is `GLI19AlgorithmHash` in `gli19_const.go`.
`TestGLI19AlgorithmHashPinsCriticalFiles` fails when a critical file changes without the constant and
`GLI19Version` being updated on purpose.

## Independent check of the hash

A lab can recompute it with its own tools: join the six files by the method under "Critical files" and take SHA-256.
`VerifyGLI19()` does the same on the source embedded in the build; it checks the embedded source, not the
machine code. To tie a binary to the source, build reproducibly:
`go build -trimpath -buildvcs=false ./...` with the same Go version, and compare the binary hashes.

## No hidden switches

- No environment variable or build tag changes the randomness path. `GO_CARD_SHUFFLE_MODE` only picks the
  mode.
- No injectable source in the production API. The seeded and reader-backed constructors for tests live in
  `_test.go` files, and a test fails if a release file defines one (`TestReleaseBuildHasNoTestAPI`).
- No import of `math/rand` anywhere in production code (a test enforces it).

## What only the host or the lab can do

- Choose the regulator, the lab and the change policy; certify a build on a host. (Lab)
- Run `VerifyGLI19()` at start and at least every 24 hours over the whole deployment; keep binaries,
  configuration and libraries under the same check. (Host)
- Disable switch, log retention, export, backups, clock synchronisation. (Host)
- Encrypt stored deck orders and keys; never log them in clear. (Host)
- Game rules: burn, reshuffle, cut, near-miss, display. (Host)
