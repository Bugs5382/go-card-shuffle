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

import (
	"slices"
	"time"
)

// Source is the entropy a Shuffler draws from. crypto/rand is the production
// source; tests plug in a fake. It has the same shape as io.Reader.
type Source interface {
	Read(p []byte) (n int, err error)
}

// Shuffler produces uniformly random orderings. Any card game depends on this
// small interface and never on a concrete type, so a new mode plugs in
// without touching callers. Create one with New or NewFromEnv.
type Shuffler interface {
	// Mode names the mode, which is also written to every Record.
	Mode() Mode
	// Permutation returns a random ordering of the indexes 0..n-1. On error
	// (for example ErrEntropy) it returns no ordering.
	Permutation(n int) ([]int, Record, error)
}

// Record describes one shuffle. A host keeps it as part of its audit trail.
type Record struct {
	ID            string    // unique per shuffle: 128 random bits, hex
	Time          time.Time // when the shuffle ran, UTC
	Mode          Mode      // the mode that produced the shuffle
	Algorithm     string    // the shuffle and sampling method
	Version       string    // algorithm revision, see Version
	AlgorithmHash string    // see AlgorithmHash
	Source        string    // the entropy source
	Cards         int       // number of cards shuffled
	Deterministic bool      // true only in tests; never for New

	// The next three are set by ModeGLI19 and empty in ModeStandard.
	SelfTest     string    // result of the last self test run: "passed"
	SelfTestTime time.Time // when that run finished, UTC
	Notice       string    // the honest limits, see GLI19Notice
}

// Shuffle puts cards in a uniformly random order using the Shuffler.
//
// The cards slice is changed only when the whole shuffle succeeds. If the
// entropy source fails the error wraps ErrEntropy, the cards are left as they
// were and nothing falls back to another source.
func Shuffle[T any](s Shuffler, cards []T) (Record, error) {
	perm, rec, err := s.Permutation(len(cards))
	if err != nil {
		return rec, err
	}
	work := slices.Clone(cards)
	for i, p := range perm {
		work[i] = cards[p]
	}
	copy(cards, work)
	return rec, nil
}
