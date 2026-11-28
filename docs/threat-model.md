# Threat model

What the package guarantees, what it does not, and what the host service must still do. The package
shuffles; the host owns the table, the money, the storage and the people.

## What is protected

- The order of the cards before anyone sees them.
- The claim "this deck was fixed before the hand" (commit and reveal).
- The record of how each shuffle was made.

## Threats

| Threat | What the package does | What the host must still do |
|---|---|---|
| **Insider tampering** (someone changes the shuffle code, swaps in a chosen deck, or picks the deck after seeing the bets) | The critical path is one small file, `core.go`, pinned by `AlgorithmHash`; a test fails when file and constant differ. `Verify()` runs a known-answer self test. The seeded test shuffler lives in a `_test.go` file, so it is not in a release build. Commit and reveal lets players check the deck against a commitment made earlier. | Build releases reproducibly (`go build -trimpath`) and pin the hash in the deployment. Call `Verify()` at start up and refuse to deal if it fails. Require review for any change to `core.go`. Publish the commitment before bets are placed and never change it. |
| **RNG failure** (the operating system generator fails or returns bad bytes) | A failed read is an error (`ErrEntropy`) and the cards are left as they were. There is no fallback to another source. ModeGLI19 adds start-up and scheduled entropy health tests that stop the shuffler. | Treat `ErrEntropy` and self test errors as "stop dealing". Monitor the host entropy source. Keep the operating system patched. |
| **Seed prediction** (an attacker learns or guesses a seed) | There is no seed in the production API. Commit and reveal seeds are 32 bytes from `crypto/rand`. A seed that was revealed cannot start new rounds. Nonces must increase. | Keep unrevealed seeds out of logs, backups and error reports. Never reuse a seed. Reveal only after the hand is settled. Do not publish a second commitment and pick one later: publish one per stretch of play and keep to it. |
| **Bias** (some orderings come up more often) | Rejection sampling and Fisher-Yates (see [proof notes](proof-notes.md)). A statistics suite on 20,000 shuffles with fixed bounds, and known-bad shuffles that it must flag. | Re-run the suite on the build you deploy. Add your own tests for your game rules (burn, cut, deal order). A lab test on the real host is still needed for regulated use. |
| **Replay** (an old shuffle or reveal is presented again, or two hands get the same deck) | Every shuffle returns a `Record` with a unique id and a UTC time. Nonces must increase on one commitment. A revealed seed is closed. | Keep the audit record per shuffle and reject a request that reuses an id or nonce. Treat a revealed seed's decks as public: never deal from them again. |
| **Timing** (a shuffle takes longer for some outcomes) | The sampler repeats only when a word is rejected, which for decks up to 312 cards has chance below `2^-55`. The commitment check is constant time. | Keep response time independent of the cards dealt. Guard against network and scheduling leaks in the service. |
| **Memory and side channels** (reading a seed from memory or a core dump) | None. Go does not guarantee wiping memory, and this package does not claim to. | Isolate the process, disable core dumps, protect the host, and use short-lived seeds. |

## What the package does not do

- It does not store the commitment, publish the reveal, run the table, check the player's age or place, or
  keep a ledger. Those belong to the host service.
- It is not a certified random number generator. Real-money play is regulated: the generator must be tested
  and certified by an accredited lab and by the gaming regulator for the place it runs, on a specific build
  and a specific host. Get a written external review before any real-money use.
- ModeGLI19 is built to GLI-19 Chapter 3 and is not certified. The package is generic and makes no gambling
  claim.

## Checklist for the host service

1. Call `Verify()` at start up (and `VerifyGLI19()` or the mode's self tests for ModeGLI19). Refuse to deal on failure.
2. Pin `AlgorithmHash` for the build you run.
3. Stop dealing on `ErrEntropy` or a self test error. Never retry with a different source.
4. For commit and reveal: store and publish the commitment before bets; use increasing nonces; reveal after
   the hand; never reuse a seed; verify your own reveals with `VerifyReveal`.
5. Keep an audit record per shuffle: the `Record`, the commitment, the nonce and the call index.
6. Run the statistics suite on your build and keep the report.
