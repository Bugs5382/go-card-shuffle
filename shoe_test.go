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
	"testing"
)

func deck52() []int {
	d := make([]int, 52)
	for i := range d {
		d[i] = i
	}
	return d
}

func seeded(n int) Shuffler { return NewUnsafeSeeded([]byte(fmt.Sprintf("shoe-%d", n))) }

func TestShoeHoldsEveryDeckExactly(t *testing.T) {
	for _, decks := range []int{1, 2, 6, 8} {
		sh, err := NewShoe(seeded(decks), deck52(), decks)
		if err != nil {
			t.Fatal(err)
		}
		if sh.Remaining() != 52*decks {
			t.Fatalf("decks=%d: remaining %d", decks, sh.Remaining())
		}
		count := map[int]int{}
		for sh.Remaining() > 0 {
			c, err := sh.Draw()
			if err != nil {
				t.Fatal(err)
			}
			count[c]++
		}
		for c := 0; c < 52; c++ {
			if count[c] != decks {
				t.Fatalf("decks=%d: card %d appears %d times", decks, c, count[c])
			}
		}
	}
}

func TestShoeDrawEmpty(t *testing.T) {
	sh, _ := NewShoe(seeded(1), []int{1, 2}, 1)
	_, _ = sh.Draw()
	_, _ = sh.Draw()
	if _, err := sh.Draw(); !errors.Is(err, ErrShoeEmpty) {
		t.Fatalf("got %v, want ErrShoeEmpty", err)
	}
}

func TestShoeCutCardDefaultRange(t *testing.T) {
	for i := 0; i < 200; i++ {
		sh, err := NewShoe(seeded(i), deck52(), 6)
		if err != nil {
			t.Fatal(err)
		}
		if c := sh.Cut(); c < 1 || c > 52*6-1 {
			t.Fatalf("cut %d outside 1..%d", c, 52*6-1)
		}
	}
}

func TestShoeCutCardPenetration(t *testing.T) {
	// the cut card sits between 60 and 80 percent of the way through the shoe
	for i := 0; i < 200; i++ {
		sh, err := NewShoe(seeded(i), deck52(), 6, WithCutRange(0.6, 0.8))
		if err != nil {
			t.Fatal(err)
		}
		total := 52 * 6
		if c := sh.Cut(); c < total*6/10 || c > total*8/10 {
			t.Fatalf("cut %d outside the 60-80 percent window", c)
		}
	}
}

func TestShoeCutReached(t *testing.T) {
	sh, _ := NewShoe(seeded(7), deck52(), 2)
	cut := sh.Cut()
	for i := 0; i < cut-1; i++ {
		_, _ = sh.Draw()
	}
	if sh.CutReached() {
		t.Fatal("cut reached too early")
	}
	_, _ = sh.Draw()
	if !sh.CutReached() {
		t.Fatal("cut should be reached after drawing cut cards")
	}
	if _, err := sh.Draw(); err != nil {
		t.Fatalf("the shoe keeps dealing past the cut card (the game decides): %v", err)
	}
}

func TestShoeCutIsUniform(t *testing.T) {
	// 8 positions, 8000 shoes: each count is about 1000; fixed bound 6 sigma
	const n = 8000
	counts := make([]int, 8)
	for i := 0; i < n; i++ {
		sh, _ := NewShoe(seeded(i), []int{0, 1, 2, 3, 4, 5, 6, 7, 8}, 1)
		counts[sh.Cut()-1]++
	}
	for pos, c := range counts {
		if c < 800 || c > 1200 {
			t.Fatalf("cut position %d drawn %d of %d times", pos+1, c, n)
		}
	}
}

func TestShoeRecordsNameTheMode(t *testing.T) {
	sh, _ := NewShoe(seeded(1), deck52(), 2)
	recs := sh.Records()
	if len(recs) != 2 {
		t.Fatalf("want a shuffle record and a cut record, got %d", len(recs))
	}
	for _, r := range recs {
		if r.Mode != ModeStandard || r.ID == "" {
			t.Fatalf("bad record %+v", r)
		}
	}
	if recs[0].Cards != 104 {
		t.Fatalf("shuffle record covers %d cards", recs[0].Cards)
	}
	if recs[0].ID == recs[1].ID {
		t.Fatal("records must have distinct ids")
	}
}

func TestShoeReshuffleIsFresh(t *testing.T) {
	sh, _ := NewShoe(NewUnsafeSeeded([]byte("a")), deck52(), 1)
	var first []int
	for sh.Remaining() > 0 {
		c, _ := sh.Draw()
		first = append(first, c)
	}
	if err := sh.Reshuffle(); err != nil {
		t.Fatal(err)
	}
	if sh.Remaining() != 52 || sh.CutReached() {
		t.Fatalf("reshuffle must restore all cards: remaining %d", sh.Remaining())
	}
	if len(sh.Records()) != 2 {
		t.Fatalf("records after reshuffle: %d, want only the latest pair", len(sh.Records()))
	}
	var second []int
	for sh.Remaining() > 0 {
		c, _ := sh.Draw()
		second = append(second, c)
	}
	same := true
	for i := range first {
		if first[i] != second[i] {
			same = false
		}
	}
	if same {
		t.Fatal("a reshuffle must not repeat the previous order")
	}
}

func TestShoeInvalid(t *testing.T) {
	cases := []struct {
		name  string
		decks int
		deck  []int
		opts  []ShoeOption
	}{
		{"zero decks", 0, deck52(), nil},
		{"negative decks", -1, deck52(), nil},
		{"empty deck", 1, nil, nil},
		{"one card total", 1, []int{1}, nil},
		{"range inverted", 1, deck52(), []ShoeOption{WithCutRange(0.8, 0.6)}},
		{"range below zero", 1, deck52(), []ShoeOption{WithCutRange(-0.1, 0.5)}},
		{"range above one", 1, deck52(), []ShoeOption{WithCutRange(0.5, 1.5)}},
		{"range excludes every position", 1, []int{1, 2}, []ShoeOption{WithCutRange(0.01, 0.02)}},
	}
	for _, c := range cases {
		if _, err := NewShoe(seeded(1), c.deck, c.decks, c.opts...); !errors.Is(err, ErrInvalidShoe) {
			t.Errorf("%s: got %v, want ErrInvalidShoe", c.name, err)
		}
	}
}

type failAfter struct{ n int }

func (f *failAfter) Read(p []byte) (int, error) {
	if f.n <= 0 {
		return 0, errors.New("entropy gone")
	}
	f.n -= len(p)
	for i := range p {
		p[i] = 0xff
	}
	return len(p), nil
}

func TestShoeEntropyFailureStops(t *testing.T) {
	if _, err := NewShoe(NewUnsafeFromReader(&failAfter{}), deck52(), 1); !errors.Is(err, ErrEntropy) {
		t.Fatalf("shuffle failure: got %v", err)
	}
	// enough entropy for the shuffle but not for the cut card
	sh, err := NewShoe(NewUnsafeFromReader(&failAfter{n: 8 * 51}), deck52(), 1)
	if err == nil {
		t.Fatal("the cut card draw must fail when entropy runs out")
	}
	if !errors.Is(err, ErrEntropy) || sh != nil {
		t.Fatalf("cut failure: got %v, shoe %v", err, sh)
	}
}

func TestShoeReshuffleFailureKeepsShoe(t *testing.T) {
	src := &failAfter{n: 1 << 20}
	sh, err := NewShoe(NewUnsafeFromReader(src), deck52(), 1)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = sh.Draw()
	src.n = 0
	if err := sh.Reshuffle(); !errors.Is(err, ErrEntropy) {
		t.Fatalf("got %v", err)
	}
	if sh.Remaining() != 51 {
		t.Fatalf("a failed reshuffle must leave the shoe as it was, remaining %d", sh.Remaining())
	}
}

func TestShoeDoesNotAliasDeck(t *testing.T) {
	d := deck52()
	sh, _ := NewShoe(seeded(1), d, 1)
	for i := range d {
		d[i] = -1
	}
	for sh.Remaining() > 0 {
		if c, _ := sh.Draw(); c < 0 {
			t.Fatal("shoe shares memory with the caller's deck")
		}
	}
}

func TestShoeTwoCardsCutIsOne(t *testing.T) {
	sh, err := NewShoe(seeded(1), []int{1, 2}, 1)
	if err != nil || sh.Cut() != 1 {
		t.Fatalf("cut %v err %v", sh.Cut(), err)
	}
}
