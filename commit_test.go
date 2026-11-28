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
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"sync"
	"testing"
)

type vector struct {
	Seed        string `json:"seed"`
	Commitment  string `json:"commitment"`
	Player      string `json:"player"`
	Nonce       uint64 `json:"nonce"`
	Call        uint32 `json:"call"`
	N           int    `json:"n"`
	Permutation []int  `json:"permutation"`
}

func loadVectors(t *testing.T) []vector {
	t.Helper()
	b, err := os.ReadFile("testdata/commit_reveal_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vs []vector
	if err := json.Unmarshal(b, &vs); err != nil {
		t.Fatal(err)
	}
	return vs
}

func mustHex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The vectors were produced by an independent implementation of the written
// specification (Python hmac and hashlib), not by this package.
func TestKnownAnswerVectors(t *testing.T) {
	vs := loadVectors(t)
	if len(vs) < 8 {
		t.Fatalf("only %d vectors", len(vs))
	}
	for i, v := range vs {
		seed, player := mustHex(t, v.Seed), mustHex(t, v.Player)
		if got := CommitmentOf(seed); got != v.Commitment {
			t.Errorf("vector %d: commitment %s, want %s", i, got, v.Commitment)
		}
		got, err := RecomputePermutation(seed, player, v.Nonce, v.Call, v.N)
		if err != nil {
			t.Fatalf("vector %d: %v", i, err)
		}
		if !slices.Equal(got, v.Permutation) {
			t.Errorf("vector %d: permutation differs from the known answer", i)
		}
		if err := VerifyReveal(v.Commitment, seed, player, v.Nonce, v.Call, v.Permutation); err != nil {
			t.Errorf("vector %d: %v", i, err)
		}
	}
}

func fixedSource(seed byte) Source {
	return bytes.NewReader(bytes.Repeat([]byte{seed}, 32))
}

func TestCommitRevealRoundTrip(t *testing.T) {
	c, err := NewCommit(nil)
	if err != nil {
		t.Fatal(err)
	}
	commitment := c.Commitment()
	if len(commitment) != 64 {
		t.Fatalf("commitment %q", commitment)
	}
	r, err := c.Round([]byte("player"), 1)
	if err != nil {
		t.Fatal(err)
	}
	if r.Mode() != ModeStandard {
		t.Fatal("a round runs in ModeStandard")
	}
	cards := make([]int, 52)
	for i := range cards {
		cards[i] = i
	}
	rec, err := Shuffle(r, cards)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Mode != ModeStandard || rec.ID == "" || rec.Cards != 52 || rec.Source != "commit-reveal/hmac-sha256" {
		t.Fatalf("record %+v", rec)
	}
	seed, err := c.Reveal()
	if err != nil {
		t.Fatal(err)
	}
	// the cards are the permutation of 0..51, so the shuffled slice is the claim
	if err := VerifyReveal(commitment, seed, []byte("player"), 1, 0, cards); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyRevealRejectsTampering(t *testing.T) {
	v := loadVectors(t)[1]
	seed, player := mustHex(t, v.Seed), mustHex(t, v.Player)
	other := append([]byte(nil), seed...)
	other[0] ^= 1
	swapped := slices.Clone(v.Permutation)
	swapped[0], swapped[1] = swapped[1], swapped[0]
	cases := []struct {
		name string
		err  error
		got  error
	}{
		{"wrong seed", ErrCommitmentMismatch, VerifyReveal(v.Commitment, other, player, v.Nonce, v.Call, v.Permutation)},
		{"short seed", ErrBadSeed, VerifyReveal(v.Commitment, seed[:5], player, v.Nonce, v.Call, v.Permutation)},
		{"bad commitment text", ErrCommitmentMismatch, VerifyReveal("zz", seed, player, v.Nonce, v.Call, v.Permutation)},
		{"two cards swapped", ErrPermutationMismatch, VerifyReveal(v.Commitment, seed, player, v.Nonce, v.Call, swapped)},
		{"wrong player seed", ErrPermutationMismatch, VerifyReveal(v.Commitment, seed, []byte("mallory"), v.Nonce, v.Call, v.Permutation)},
		{"wrong nonce", ErrPermutationMismatch, VerifyReveal(v.Commitment, seed, player, v.Nonce+1, v.Call, v.Permutation)},
		{"wrong call", ErrPermutationMismatch, VerifyReveal(v.Commitment, seed, player, v.Nonce, v.Call+1, v.Permutation)},
		{"wrong length", ErrPermutationMismatch, VerifyReveal(v.Commitment, seed, player, v.Nonce, v.Call, v.Permutation[:51])},
	}
	for _, c := range cases {
		if !errors.Is(c.got, c.err) {
			t.Errorf("%s: got %v, want %v", c.name, c.got, c.err)
		}
	}
}

func TestRecomputeRejectsBadInput(t *testing.T) {
	if _, err := RecomputePermutation(make([]byte, 31), nil, 0, 0, 5); !errors.Is(err, ErrBadSeed) {
		t.Fatalf("got %v", err)
	}
	if _, err := RecomputePermutation(make([]byte, 32), nil, 0, 0, -1); err == nil {
		t.Fatal("negative card count must fail")
	}
}

func TestNonceMustIncrease(t *testing.T) {
	c, _ := NewCommit(fixedSource(1))
	if _, err := c.Round(nil, 5); err != nil {
		t.Fatal(err)
	}
	for _, n := range []uint64{5, 4, 0} {
		if _, err := c.Round(nil, n); !errors.Is(err, ErrNonceReuse) {
			t.Fatalf("nonce %d: got %v", n, err)
		}
	}
	if _, err := c.Round(nil, 6); err != nil {
		t.Fatal(err)
	}
}

func TestFirstNonceMayBeZero(t *testing.T) {
	c, _ := NewCommit(fixedSource(1))
	if _, err := c.Round(nil, 0); err != nil {
		t.Fatal(err)
	}
}

func TestRevealClosesTheSeed(t *testing.T) {
	c, _ := NewCommit(fixedSource(1))
	r, _ := c.Round(nil, 1)
	if _, err := c.Reveal(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Reveal(); !errors.Is(err, ErrRevealed) {
		t.Fatalf("second reveal: %v", err)
	}
	if _, err := c.Round(nil, 2); !errors.Is(err, ErrRevealed) {
		t.Fatalf("round after reveal: %v", err)
	}
	if _, _, err := r.Permutation(52); !errors.Is(err, ErrRevealed) {
		t.Fatalf("shuffle after reveal: %v", err)
	}
}

// A shoe asks its Shuffler twice (all cards, then the cut card). The second
// call must differ from the first, and the verifier takes the call index.
func TestEachCallUsesItsOwnIndex(t *testing.T) {
	c, _ := NewCommit(fixedSource(9))
	r, _ := c.Round([]byte("p"), 3)
	a, _, _ := r.Permutation(52)
	b, _, _ := r.Permutation(52)
	if slices.Equal(a, b) {
		t.Fatal("two calls of one round returned the same order")
	}
	seed, _ := c.Reveal()
	for call, want := range [][]int{a, b} {
		if err := VerifyReveal(c.Commitment(), seed, []byte("p"), 3, uint32(call), want); err != nil {
			t.Fatalf("call %d: %v", call, err)
		}
	}
}

func TestRoundWorksWithAShoe(t *testing.T) {
	c, _ := NewCommit(nil)
	r, _ := c.Round(nil, 1)
	deck := make([]int, 52)
	for i := range deck {
		deck[i] = i
	}
	sh, err := NewShoe(r, deck, 2)
	if err != nil {
		t.Fatal(err)
	}
	if sh.Remaining() != 104 {
		t.Fatalf("remaining %d", sh.Remaining())
	}
}

func TestSameInputsSameDeck(t *testing.T) {
	mk := func() []int {
		c, _ := NewCommit(fixedSource(4))
		r, _ := c.Round([]byte("p"), 1)
		p, _, _ := r.Permutation(52)
		return p
	}
	if !slices.Equal(mk(), mk()) {
		t.Fatal("same seed, player seed and nonce must give the same deck")
	}
}

func TestNewCommitEntropyFailure(t *testing.T) {
	if _, err := NewCommit(bytes.NewReader([]byte{1, 2, 3})); !errors.Is(err, ErrEntropy) {
		t.Fatalf("got %v", err)
	}
}

func TestRoundRaceSafe(t *testing.T) {
	c, _ := NewCommit(nil)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for n := uint64(1); n <= 50; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := c.Round(nil, n); err == nil {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok == 0 || ok > 50 {
		t.Fatalf("accepted %d rounds", ok)
	}
	r, _ := c.Round(nil, 1000)
	var wg2 sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg2.Add(1)
		go func() { defer wg2.Done(); _, _, _ = r.Permutation(52) }()
	}
	wg2.Wait()
	_, _ = c.Reveal()
}

func FuzzVerifyReveal(f *testing.F) {
	f.Add([]byte("seed-seed-seed-seed-seed-seed-ab"), []byte("p"), uint64(1), uint32(0), uint8(52))
	f.Fuzz(func(t *testing.T, seed, player []byte, nonce uint64, call uint32, n uint8) {
		if len(seed) != 32 {
			if _, err := RecomputePermutation(seed, player, nonce, call, int(n)); !errors.Is(err, ErrBadSeed) {
				t.Fatalf("seed length %d: %v", len(seed), err)
			}
			return
		}
		p, err := RecomputePermutation(seed, player, nonce, call, int(n))
		if err != nil {
			t.Fatal(err)
		}
		seen := make([]bool, n)
		for _, v := range p {
			if v < 0 || v >= int(n) || seen[v] {
				t.Fatalf("not a permutation: %v", p)
			}
			seen[v] = true
		}
		if len(p) != int(n) {
			t.Fatalf("length %d, want %d", len(p), n)
		}
		commit := CommitmentOf(seed)
		if err := VerifyReveal(commit, seed, player, nonce, call, p); err != nil {
			t.Fatalf("own output must verify: %v", err)
		}
		flipped := append([]byte(nil), seed...)
		flipped[0] ^= 0x80
		if VerifyReveal(commit, flipped, player, nonce, call, p) == nil {
			t.Fatal("a changed seed must not verify")
		}
	})
}
