# GLI19 mode: the clauses in short

Chapter 3 of GLI-19 (Interactive Gaming Systems, version 3.0) covers random number generators. This table is
the package's own short reading, in its own words, for a reader who wants to find the code. It is not the
standard and does not replace it; read the standard itself. Where the package does more than the standard
asks, the row says "beyond GLI-19".

| Clause | What it asks, in short | What the package does | Where |
|---|---|---|---|
| 3.2.1 | A lab reads the core code and looks for bias, bugs, hidden switches | Small critical files, cited references, no environment switch or injected source in the production path | `docs/lab/source-map.md` |
| 3.2.2 | Final outcomes are tested, all tests judged together at 99 percent confidence; the standard names seven tests | The seven named tests, with documented sample sizes and fixed bounds | `battery_gli19_test.go`, `task stats` |
| 3.2.3 | Scaling, mapping and shuffling are unbiased | Rejection sampling for every index, Fisher-Yates over the whole deck | `core.go`, `gli19.go` |
| 3.2.4 | Draws are independent unless the game design says otherwise | Nothing kept between shuffles; the only dependency is the without-replacement structure | `gli19.go` |
| 3.2.5 | Every outcome stays possible | Arithmetic in `docs/gli19-reach.md`; fresh entropy per chunk so large shoes are not limited by the generator state | `gli19.go` |
| 3.3.1 | The generator is cryptographically strong | HMAC-DRBG, SHA-256, NIST SP 800-90A, checked against public NIST vectors | `drbg.go` |
| 3.3.2 | Resists attacks on past output, known input and state compromise; never seeded from time alone; refreshed from outside entropy | OS entropy only, a unique start state per instance, reseed before every shuffle, no clock in the seeding path | `drbg.go`, `gli19.go` |
| 3.3.3 | Hardware generators are watched while running | Not applicable to software. Beyond GLI-19: entropy health tests and known-answer tests that stop the shuffler | `health.go`, `selftest.go` |
| 2.3.2, 2.3.3 | Critical software is checked against approved copies with a hash of at least 128 bits, also by an independent method | SHA-256 over the critical files, `VerifyGLI19()`, reproducible build notes | `gli19_hash.go`, `docs/lab/source-map.md` |
| 2.8.2 | A record per game with a unique id | A record per shuffle with a unique id, mode, version, hash, time and test status | `record.go` |
| 4.4.4 | Cards come from a fresh shuffle, are not returned, the deck is not reshuffled mid-game, stored random values are encrypted | A fresh shuffle per call, the shoe has no return, the random bytes of a shuffle are wiped; encrypting stored deck orders is the host's job | `gli19.go`, `shoe.go` |

Things only the host service or the lab can do (disable switch, 24-hour checks over the whole deployment,
clock sync, log retention, encrypting stored values, game rules such as burn and reshuffle, and the
certification itself) are listed in `docs/lab/source-map.md`.
