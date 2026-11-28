# go-card-shuffle 🃏

> 🧭 Unbiased card shuffler for any card type, with shoes and verifiable commit-and-reveal. Go standard library only.

Status: under construction. The API lands through the [v0.1.0 milestone](https://github.com/Bugs5382/go-card-shuffle/milestone/1). Nothing is tagged yet.

## ✨ What it will do

- 🎲 **Real randomness only.** The production API draws from `crypto/rand`. A failed entropy read is an error, never a fallback.
- ⚖️ **Unbiased.** Fisher-Yates (Durstenfeld) with every index drawn by rejection sampling, so there is no modulo bias.
- 🃏 **Any card type.** A generic shuffle over any slice: a 52 card deck, Pinochle, Euchre, tarot or a custom deck.
- 👞 **Shoes.** A shoe of N decks with a cut card drawn the same way. Burn rules belong to the game.
- 🔏 **Provable fairness (optional).** Commit to a seed with SHA-256 before the hand, reveal it after, and check the deck with a standalone verifier.
- 📊 **Evidence.** A statistics suite that must flag a known-bad shuffle, plus property, fuzz and known-answer tests.
- 🔀 **One switch for the mode.** `shuffle.New(mode)`, `shuffle.ModeFromString` and `shuffle.NewFromEnv` (`GO_CARD_SHUFFLE_MODE`). Mode `standard` is built first; mode `gli19` is reserved and returns `ErrNotImplemented`.

## ⚠️ Honest limits

No package can be a certified random number generator. Real-money play is regulated: the generator must be tested and certified by an accredited lab and by the gaming regulator for the place it runs. This package is a quality target, not a claim of certification. Get a written external review before any real-money use.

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
