# Proof notes

These notes show why the shuffle is unbiased, and where the guarantee stops. They are the package's own
reasoning, written so a reviewer can check each step against `core.go`.

## 1. The sampler draws every value equally often

`uniform(r, n)` returns a value in `[0, n)`. It reads a 64-bit word `x`, uniform on `[0, 2^64)`, and rejects
the word when `x < r`, where `r = 2^64 mod n`. Otherwise it returns `x mod n`.

- The accepted words are `[r, 2^64)`. Its length is `2^64 - r`, which is a multiple of `n` because `r` is
  `2^64` modulo `n`. Call it `q * n`.
- That interval is `q` complete runs of `n` consecutive integers, so every residue `0 .. n-1` appears exactly
  `q` times. Every value is therefore equally likely: no modulo bias.
- The chance a word is accepted is `(2^64 - r) / 2^64`. Because `r < n`, it is above `1 - n / 2^64`. For
  `n <= 312` that is above `1 - 2^-55`, so the loop almost never repeats.
- A plain `x mod n` without the rejection would give the first `r` values one extra chance each. For `n = 52`
  the bias is about `2^-58`, tiny but not zero. The rejection removes it exactly rather than hoping it is
  small. The statistics suite includes a known-bad shuffle that takes one random byte modulo the range, to
  show the tests catch a real modulo bias.
- For `n = 1` the value is always 0 and nothing is read.

## 2. Fisher-Yates reaches every ordering exactly once

The shuffle runs `i` from `n-1` down to 1 and swaps position `i` with a uniform position `j` in `[0, i]`.

- There are `n * (n-1) * ... * 2 = n!` possible sequences of choices `(j_{n-1}, ..., j_1)`.
- Each sequence produces a different ordering, and every ordering is produced by one sequence. (Once `j_i`
  is chosen the card at position `i` is fixed for good, so the sequence can be read back from the ordering.)
- With uniform `j` at each step, every sequence has probability `1/n!`, so every ordering has probability
  exactly `1/n!`.

The naive version, swapping each position with a position drawn from the whole deck, has `n^n` equally
likely sequences. For `n >= 3`, `n^n` is not a multiple of `n!`, so some orderings must come up more often
than others. The statistics suite flags that shuffle too.

## 3. What this does and does not prove

- Given an ideal source of uniform bits, the proofs above are exact: each ordering has probability `1/n!`.
- A real source is not ideal. `crypto/rand` is the operating system generator and is treated as
  indistinguishable from uniform. If it fails the shuffle stops with `ErrEntropy`. The proofs say nothing
  about a broken or backdoored operating system generator.
- A statistical test can find gross bias in a sample. It cannot prove there is none. The suite is evidence
  alongside the proof, not instead of it.

## 4. The cut card

`NewShoe` draws the cut position as the first entry of a uniform ordering of the allowed window. The first
entry of a uniform ordering of `m` values is uniform on those `m` values, so the cut is uniform on the
window and comes from the same `Shuffler` as the shuffle.

## 5. Commit and reveal

The bytes come from `HMAC-SHA256(serverSeed, message || counter)`. With a secret 256-bit seed the stream is
indistinguishable from random bytes, and the same sampler and Fisher-Yates run on it, so sections 1 and 2
apply to it.

Reach: one seed, player seed, nonce and call index give one deck, so the number of decks one seed can
produce is at most `2^256`. A 52-card deck needs about `2^225.6` orderings, so each ordering is hit by about
`2^30` seeds and the leftover unevenness is far below anything measurable. A six-deck shoe has about `2^2140`
orderings, so commit and reveal cannot reach them all. A host that needs every shoe ordering to be possible
should not use commit and reveal for the shoe; see `gli19-reach.md` for how ModeGLI19 handles reach.

## Not covered

These notes do not cover the operating system generator, the compiler, the host, or a lab's own tests. See
[the threat model](threat-model.md).
