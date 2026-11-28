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
	"fmt"
	"math"
	"slices"
)

// ErrShoeEmpty is returned by Draw when no cards are left.
var ErrShoeEmpty = errors.New("shuffle: shoe is empty")

// ErrInvalidShoe is returned by NewShoe for a shoe that cannot be built: no
// decks, no cards, or a cut range that holds no position.
var ErrInvalidShoe = errors.New("shuffle: invalid shoe")

// ShoeOption changes how a Shoe places its cut card.
type ShoeOption func(*shoeConfig)

type shoeConfig struct {
	lo, hi float64 // the cut lies between lo and hi of the shoe
}

// WithCutRange keeps the cut card between lo and hi, as fractions of the
// whole shoe (0.6 and 0.8 mean the cut falls after 60 to 80 percent of the
// cards). The position is still drawn uniformly, now over that window. The
// default is the whole shoe: after the first card up to before the last.
func WithCutRange(lo, hi float64) ShoeOption {
	return func(c *shoeConfig) { c.lo, c.hi = lo, hi }
}

// Shoe is a stack of one or more decks, shuffled together, with a cut card.
//
// The shoe only deals and reports where the cut card is. What happens at the
// cut card (finish the round, burn cards, reshuffle) is the game's rule, so
// Draw keeps dealing after the cut. A Shoe is not safe for concurrent use.
type Shoe[T any] struct {
	s       Shuffler
	deck    []T // one deck, kept for Reshuffle
	decks   int
	lo, hi  int // the allowed cut positions
	cards   []T
	next    int
	cut     int
	records []Record
}

// NewShoe builds a shoe of decks copies of deck and shuffles all of them
// together with s, so every ordering of the whole shoe is equally likely. The
// cut card position is then drawn from the same Shuffler, the same unbiased
// way. The deck slice is copied.
//
// If the entropy source fails the error wraps ErrEntropy and no shoe is
// returned. Nothing falls back to another source.
func NewShoe[T any](s Shuffler, deck []T, decks int, opts ...ShoeOption) (*Shoe[T], error) {
	cfg := shoeConfig{lo: 0, hi: 1}
	for _, o := range opts {
		o(&cfg)
	}
	sh := &Shoe[T]{s: s, deck: slices.Clone(deck), decks: decks}
	lo, hi, err := window(len(sh.deck), decks, cfg)
	if err != nil {
		return nil, err
	}
	sh.lo, sh.hi = lo, hi
	if err := sh.Reshuffle(); err != nil {
		return nil, err
	}
	return sh, nil
}

// window returns the lowest and highest allowed cut position.
func window(cards, decks int, f shoeConfig) (lo, hi int, err error) {
	if decks < 1 || cards == 0 {
		return 0, 0, fmt.Errorf("%w: need at least one deck with at least one card", ErrInvalidShoe)
	}
	total := decks * cards
	if total < 2 {
		return 0, 0, fmt.Errorf("%w: need at least two cards for a cut card", ErrInvalidShoe)
	}
	if math.IsNaN(f.lo) || math.IsNaN(f.hi) || f.lo < 0 || f.hi > 1 || f.lo > f.hi {
		return 0, 0, fmt.Errorf("%w: cut range must satisfy 0 <= lo <= hi <= 1", ErrInvalidShoe)
	}
	lo = max(1, int(math.Ceil(f.lo*float64(total))))
	hi = min(total-1, int(math.Floor(f.hi*float64(total))))
	if lo > hi {
		return 0, 0, fmt.Errorf("%w: cut range holds no position", ErrInvalidShoe)
	}
	return lo, hi, nil
}

// Reshuffle discards the current state and shuffles all decks afresh, with a
// new cut card. On error the shoe is left exactly as it was.
func (sh *Shoe[T]) Reshuffle() error {
	cards := make([]T, 0, sh.decks*len(sh.deck))
	for range sh.decks {
		cards = append(cards, sh.deck...)
	}
	shuffleRec, err := Shuffle(sh.s, cards)
	if err != nil {
		return err
	}
	// The cut offset is the first entry of a uniform permutation of the window,
	// so it is uniform over the window and uses the same Shuffler and mode.
	perm, cutRec, err := sh.s.Permutation(sh.hi - sh.lo + 1)
	if err != nil {
		return err
	}
	sh.cards, sh.next, sh.cut = cards, 0, sh.lo+perm[0]
	sh.records = []Record{shuffleRec, cutRec}
	return nil
}

// Draw deals the next card. It returns ErrShoeEmpty when none are left.
func (sh *Shoe[T]) Draw() (T, error) {
	var zero T
	if sh.next >= len(sh.cards) {
		return zero, ErrShoeEmpty
	}
	c := sh.cards[sh.next]
	sh.next++
	return c, nil
}

// Remaining is the number of cards not yet dealt.
func (sh *Shoe[T]) Remaining() int { return len(sh.cards) - sh.next }

// Cut is the number of cards dealt before the cut card.
func (sh *Shoe[T]) Cut() int { return sh.cut }

// CutReached reports whether the cut card has been reached: the shoe has dealt
// at least Cut cards. The game decides what that means.
func (sh *Shoe[T]) CutReached() bool { return sh.next >= sh.cut }

// Records returns the audit records of the latest shuffle: the first covers the
// shuffle of all cards, the second the draw of the cut card.
func (sh *Shoe[T]) Records() []Record { return slices.Clone(sh.records) }
