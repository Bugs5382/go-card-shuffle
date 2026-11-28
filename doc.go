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
// A Mode picks the guarantees, and every Record names the mode that produced
// it. Mode Standard is the only mode built so far; mode GLI19 is reserved and
// returns ErrNotImplemented. The mode is one value, so a host flips it by
// changing one setting: New(mode), ModeFromString("standard") or NewFromEnv,
// which reads GO_CARD_SHUFFLE_MODE. An unknown value is an error, never a
// default.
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
