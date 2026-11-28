# Algorithm description: GLI19 mode

Version: `GLI19Version` (see `gli19_const.go`). Hash: `GLI19AlgorithmHash`.

## Overview

One call, one fresh shuffle. `Permutation(n)` returns an ordering of the indexes 0 to n-1 and a `Record`.

1. **Start.** Building the shuffler runs the self tests (known-answer test of the generator on public NIST
   vectors, known-answer test of the shuffle, entropy health sample). A failure returns no shuffler.
2. **Reseed.** The generator is reseeded with 48 bytes read from `crypto/rand`. If the read fails, the call
   stops with an error and returns no ordering.
3. **Record id.** 16 more bytes from `crypto/rand` become the record id. Generator output is never written
   to a record.
4. **Fisher-Yates.** The identity ordering is shuffled from the last position down. Each index in
   `[0, i]` is drawn by rejection sampling: 64-bit words are read from the generator and any word below
   2^64 mod (i+1) is discarded, so no residue is more likely than another.
5. **Fresh entropy while shuffling.** The generator output is read in chunks of 128 bytes. Every chunk is
   produced with 32 fresh bytes from `crypto/rand` as additional input (NIST SP 800-90A 10.1.2.5).
6. **Wipe.** The chunk buffer is zeroed when the shuffle ends. Nothing is kept for the next shuffle except
   the generator state.

## Generator

HMAC_DRBG with SHA-256 as in NIST SP 800-90A Rev. 1, section 10.1.2: instantiate (10.1.2.3), update
(10.1.2.2), reseed (10.1.2.4) and generate (10.1.2.5). Security strength 256 bits. Reseed interval 2^48
requests, request size at most 64 KiB; the shuffler reseeds before every shuffle, so the interval is never
reached. Each instance gets a nonce and a personalization string made of a process counter and random bytes.
Checked against 24 public NIST CAVP vectors (`testdata/hmac_drbg_sha256_kat.txt`).

## Scheduled self tests (beyond GLI-19)

At start, every hour or every 10,000 shuffles (whichever comes first), and on request through
`HealthChecker.SelfTest`. A failure latches: the shuffler returns a typed `SelfTestError` and deals nothing
until the host builds a new one. The schedule is checked inside `Permutation`; there is no background
goroutine.

## References

- R. Durstenfeld, "Algorithm 235: Random permutation", Communications of the ACM 7(7), 1964.
- R. A. Fisher and F. Yates, Statistical Tables, 1938.
- NIST SP 800-90A Rev. 1, Recommendation for Random Number Generation Using Deterministic Random Bit Generators.
- NIST SP 800-90B, Recommendation for the Entropy Sources Used for Random Bit Generation (health tests).
- FIPS 180-4 (SHA-256) and RFC 2104 (HMAC).

## Reach of every outcome

See `docs/gli19-reach.md`.
