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
	"errors"
	"slices"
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
	Mode          Mode   // the mode that produced the shuffle
	Algorithm     string // the shuffle and sampling method
	Source        string // the entropy source
	Version       string // algorithm revision, see Version
	Cards         int    // number of cards shuffled
	Deterministic bool   // true only for the test API; never for New
}

// standard is the ModeStandard Shuffler.
type standard struct {
	src           Source
	name          string
	deterministic bool
}

func (s *standard) Mode() Mode { return ModeStandard }

// Permutation runs Fisher-Yates (Durstenfeld) over the identity ordering with
// every index drawn by rejection sampling.
func (s *standard) Permutation(n int) ([]int, Record, error) {
	rec := Record{
		Mode:          ModeStandard,
		Algorithm:     "fisher-yates-durstenfeld/rejection-sampling",
		Source:        s.name,
		Version:       Version,
		Cards:         n,
		Deterministic: s.deterministic,
	}
	if n < 0 {
		return nil, rec, errors.New("shuffle: negative card count")
	}
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(s.src, uint64(i)+1)
		if err != nil {
			return nil, rec, err
		}
		perm[i], perm[j] = perm[j], perm[i]
	}
	return perm, rec, nil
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
