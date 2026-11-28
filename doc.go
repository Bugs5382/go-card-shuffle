// Package shuffle shuffles any list of cards with an unbiased, crypto/rand
// driven Fisher-Yates (Durstenfeld) shuffle.
//
// # Small interfaces
//
// A card game depends on two small interfaces and never on a concrete type:
//
//   - Shuffler returns a random ordering of n indexes and names its Mode.
//   - Source is the entropy a Shuffler draws from (crypto/rand in production,
//     a fake in tests).
//
// Shoe builds on a Shuffler: N decks shuffled together and a cut card drawn
// the same unbiased way. Burn and reshuffle rules stay with the game.
//
// A Mode picks the guarantees, and every Record names the mode that produced
// it. Mode Standard is the light mode. Mode GLI19 is built to GLI-19 Chapter 3
// (an HMAC-DRBG reseeded from crypto/rand before every shuffle, self tests that
// stop the shuffler, a record per shuffle) and is NOT certified; see
// docs/modes.md. The mode is one value, so a host flips it by
// changing one setting: New(mode), ModeFromString("standard") or NewFromEnv,
// which reads GO_CARD_SHUFFLE_MODE. An unknown value is an error, never a
// default.
//
// # For a lab or host
//
// The critical path is one file, core.go. AlgorithmHash is its SHA-256 and a
// test fails when the file and the constant disagree, so a reviewer can pin
// the hash. Verify runs a known-answer self test that a host calls at start
// up. Each shuffle returns a Record with a unique ID, the time, the mode, the
// algorithm Version and the hash. The seeded shuffler used by this package's
// tests lives in a _test.go file, so it is not in any release build.
//
// Reproducible build: the module has no dependencies, so
// "go build -trimpath ./..." with the Go version in go.mod gives the same
// bytes on every machine.
//
// The package is not a certified random number generator.
package shuffle

/*
Apache License 2.0

Copyright 2026 Shane

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/
