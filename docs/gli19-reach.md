# ModeGLI19: can every ordering happen?

GLI-19 Chapter 3 asks that every outcome stays possible, with its right chance, on every draw. This note
shows the arithmetic for the shuffle path in `gli19.go`. It is the package's own reading; a lab may read
the clause differently and decides.

## The numbers

A deck of `n` cards has `n!` orderings, which needs `log2(n!)` bits of choice.

| Cards | Orderings (bits) |
|---|---|
| 52 | about 225.6 |
| 78 (tarot) | about 382.2 |
| 104 (two decks) | about 551.5 |
| 312 (six decks) | about 2,140 |

The HMAC-DRBG state is a 256-bit key and a 256-bit value, so one reseed alone can lead to at most 2^512
different output streams. That is enough for one or two decks, but not for a six-deck shoe. So the
shuffle does not rely on one seed:

1. The generator is reseeded from fresh `crypto/rand` entropy (48 bytes) before every shuffle.
2. Inside a shuffle, 32 bytes of fresh `crypto/rand` entropy are mixed in as additional input for every
   128 bytes of generator output (1,024 bits). That is 256 fresh bits per 16 draws of 64 bits.

A Fisher-Yates draw of an index below `m` needs at most `log2(m)` bits of choice. The shuffle draws 64
bits per attempt and gets 16 fresh bits per draw, so the fresh entropy per draw stays at or above the
bits each draw can use for any `m` up to 65,536. Counting both sources, a 312-card shuffle takes in
about 48 + 32 x 20 bytes of fresh entropy, more than 5,000 bits, against the 2,140 bits it can use.

## What this does and does not prove

- It shows the generator state is not the limit on reachable orderings. It does not prove the entropy
  source itself is good: that is the operating system's job and the host's (see the entropy description
  in the lab pack).
- The rejection step discards some 64-bit words so that no value is more likely than another; discarded
  words are simply replaced by the next ones.
- Tests: `TestGLI19ReachSmallDeck` checks that all 120 orderings of 5 cards appear, each near its
  expected count. `TestGLI19MixesFreshEntropyPerChunk` checks the per-chunk entropy reads.
