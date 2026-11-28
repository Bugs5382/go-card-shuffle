# What each mode guarantees

The mode is one value, chosen when the shuffler is created: `shuffle.New(shuffle.ModeStandard)` or
`shuffle.New(shuffle.ModeGLI19)`, or by name through `shuffle.ModeFromString` and the optional
environment variable `GO_CARD_SHUFFLE_MODE`. There is no default. An unknown value is an error. Every
`Record` names the mode that produced the shuffle.

| Guarantee | Standard | GLI19 |
|---|---|---|
| Randomness | `crypto/rand`, read directly | HMAC-DRBG (SHA-256, NIST SP 800-90A) reseeded from `crypto/rand` before every shuffle, with fresh entropy mixed in during the shuffle |
| Entropy failure | Error, no ordering, no fallback | Same |
| No seed in production | Yes | Yes |
| Unbiased scaling | Rejection sampling | Same sampler |
| Shuffle | Fisher-Yates (Durstenfeld) | Same |
| Fresh shuffle each call, no reshuffle on its own | Yes | Yes |
| Record per shuffle | Unique id, UTC time, mode, version, algorithm hash | The same, plus self test status and time, and the honest-limits notice |
| Start-up and scheduled self tests | `Verify()` on request | Known-answer tests and entropy health tests at start, hourly or every 10,000 shuffles, and on request; a failure stops the shuffler with a typed error (beyond GLI-19) |
| Algorithm hash a lab can pin | `AlgorithmHash` | `GLI19AlgorithmHash`, checked by `VerifyGLI19()` |
| Statistics in the test suite | Yes | Yes, the seven tests the standard names (see `docs/gli19-clauses.md`) |
| Shoe with a cut card | `NewShoe`, same Shuffler | Same |
| Commit and reveal | `NewCommit`, `VerifyReveal` (HMAC-SHA256 stream, 256-bit seed) | Not offered |
| Cost per shuffle | Light | Higher (HMAC work, extra entropy reads, record id) |

## Honest limits

GLI19 mode is built to GLI-19 Chapter 3. It is not certified. Certification is a lab and regulator process
on a specific build and a specific host system, and no package can be certified alone. This package is
generic and makes no gambling claim. The Standard mode makes no certification claim either. A written
external review is recommended before any real-money use anywhere.
