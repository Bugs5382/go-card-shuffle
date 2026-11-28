# Entropy description: GLI19 mode

## Source

The only entropy source is the Go standard library `crypto/rand`, which reads the operating system's
generator (getrandom on Linux, the system call equivalents elsewhere). The package does not add its own
source, accept a seed, or read the clock for anything random. There is no fallback: a failed read stops the
call with `ErrEntropy` and returns no ordering.

## Uses

| Use | Bytes | When |
|---|---|---|
| Instantiate (entropy, nonce, personalization) | 64 | Once, when the shuffler is built |
| Reseed | 48 | Before every shuffle |
| Record id | 16 | Every shuffle |
| Additional input | 32 | For every 128 bytes of generator output inside a shuffle |

Entropy buffers are zeroed after use.

## Health tests (beyond GLI-19)

Every byte from the source passes a repetition count test (6 equal bytes in a row fails) and an adaptive
proportion test (a window of 512 bytes, 20 or more copies of its first byte fails), in the style of NIST
SP 800-90B section 4.4. The source is assumed to give 8 bits of entropy per byte; the false alarm rate is 2^-40
per test, so a healthy source does not stop a busy service. The cutoffs are recomputed in a test. A failure
latches and stops the shuffler.

## What the host must do

- Run one shuffler instance per process; never clone a virtual machine or snapshot while a state is live.
- Provide a sound operating system entropy source (a virtual machine needs a working virtual RNG device).
- Treat `SelfTestError` and `ErrEntropy` as "disable the game" and keep the event.
