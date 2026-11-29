# go-card-shuffle 🃏

> 🧭 Unbiased card shuffler for any card type, with shoes and verifiable commit-and-reveal. Go standard library only.

Status: pre-release. The API is built through the [v1.0.0 milestone](https://github.com/Bugs5382/go-card-shuffle/milestone/1). Nothing is tagged or published yet.

## ✨ What it does

- 🎲 **Real randomness only.** The production API draws from `crypto/rand`. A failed entropy read is an error, never a fallback. There is no seed in the production API.
- ⚖️ **Unbiased.** Fisher-Yates (Durstenfeld) with every index drawn by rejection sampling, so there is no modulo bias. See the [proof notes](docs/proof-notes.md).
- 🃏 **Any card type.** A generic shuffle over any slice: a 52 card deck, Pinochle, Euchre, tarot or a custom deck.
- 👞 **Shoes.** A shoe of N decks with a cut card drawn the same unbiased way. Burn rules belong to the game.
- 🔏 **Provable fairness (optional).** Commit to a seed with SHA-256 before the hand, reveal it after, and check the deck with a standalone verifier.
- 📊 **Evidence.** A statistics suite that must flag known-bad shuffles, plus property, fuzz and known-answer tests.
- 🔀 **One switch for the mode.** `shuffle.New(mode)`, `shuffle.ModeFromString` and `shuffle.NewFromEnv` (`GO_CARD_SHUFFLE_MODE`).

## 🚀 Usage

Shuffle any slice:

```go
s, err := shuffle.New(shuffle.ModeStandard)
if err != nil {
	return err // for example shuffle.ErrEntropy: stop dealing
}
cards := []string{"ace", "king", "queen", "jack"}
rec, err := shuffle.Shuffle(s, cards) // rec is the audit Record: id, time, mode, version, hash
```

Pick the mode from configuration; an unknown value is an error, never a default:

```go
s, err := shuffle.NewFromEnv() // reads GO_CARD_SHUFFLE_MODE: "standard" or "gli19"
```

Deal from a shoe of six decks with the cut card between 60 and 80 percent:

```go
shoe, err := shuffle.NewShoe(s, deck, 6, shuffle.WithCutRange(0.6, 0.8))
card, err := shoe.Draw()
if shoe.CutReached() { /* the game decides: finish the round, then reshuffle */ }
```

Commit before the hand, reveal after, and let anyone check the deck:

```go
c, _ := shuffle.NewCommit(nil)           // nil means crypto/rand
publish(c.Commitment())                  // before bets are placed
round, _ := c.Round([]byte(playerSeed), 1)
perm, _, _ := round.Permutation(len(cards)) // dealt order: card i is cards[perm[i]]
seed, _ := c.Reveal()                    // after the hand
err := shuffle.VerifyReveal(commitment, seed, []byte(playerSeed), 1, 0, perm)
```

The command in [`examples/verify`](examples/verify) does the same check from the command line. The byte
level specification is in the package comment of `commit.go`.

Start up checks: call `shuffle.Verify()` (Mode 1) and refuse to deal if it fails. `AlgorithmHash` is the
SHA-256 of `core.go`, so a lab or host can pin the exact code.

## 🔀 Modes

| Guarantee | Standard | GLI19 |
|---|---|---|
| Randomness | `crypto/rand` | HMAC-DRBG reseeded from `crypto/rand` before every shuffle |
| Entropy failure | Error, no fallback | Same |
| Unbiased shuffle | Rejection sampling, Fisher-Yates | Same |
| Self tests | `Verify()` on request | Start-up and scheduled tests that stop the shuffler |
| Record per shuffle | Id, time, mode, version, hash | Same, plus self test status |
| Cost | Light | Higher |

The full table is in [docs/modes.md](docs/modes.md). Documents for a lab are in [docs/lab](docs/lab).

## 📚 Documents

- [Proof notes](docs/proof-notes.md): why the sampler and the shuffle are unbiased, and where that stops.
- [Threat model](docs/threat-model.md): insider tampering, RNG failure, seed prediction, bias, replay, timing, and what the host service must still do.
- [Modes](docs/modes.md) and [lab documents](docs/lab): what each mode guarantees, plus the algorithm and entropy descriptions and the source map.

## ⚠️ Honest limits

No package can be a certified random number generator. Real-money play is regulated: the generator must be tested and certified by an accredited lab and by the gaming regulator for the place it runs. This package is a quality target, not a claim of certification. Get a written external review before any real-money use.

Mode GLI19 is built to GLI-19 Chapter 3. It is not certified. Certification is a lab and regulator process on a specific build and a specific host system. This package is generic and makes no gambling claim.

## 📦 Install

```bash
go get github.com/Bugs5382/go-card-shuffle
```

## 🛠 Develop

```bash
task build    # go build ./...
task test     # go test ./...
task lint     # gofmt check + golangci-lint + yamllint
task license  # check Apache-2.0 headers (golic)
```

Commits need a `Signed-off-by` line (`git commit -s`).

## ⚖️ License

Apache-2.0, Copyright 2026 Shane. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
