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
	"crypto/rand"
	"errors"
	"slices"
	"sync"
	"testing"
)

// countingEntropy wraps crypto/rand and records the size of every read.
type countingEntropy struct {
	mu    sync.Mutex
	sizes []int
	// failAt makes the read with this index (0 based) fail; -1 never fails.
	failAt int
}

func (c *countingEntropy) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	i := len(c.sizes)
	c.sizes = append(c.sizes, len(p))
	if i == c.failAt {
		return 0, errors.New("entropy gone")
	}
	return rand.Read(p)
}

func newTestGLI19(t *testing.T) *gli19 {
	t.Helper()
	g, err := newGLI19(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGLI19ImplementsShuffler(t *testing.T) {
	var s Shuffler = newTestGLI19(t)
	if s.Mode() != ModeGLI19 {
		t.Fatalf("mode %v", s.Mode())
	}
}

func TestGLI19PermutationProperty(t *testing.T) {
	g := newTestGLI19(t)
	for _, n := range []int{0, 1, 2, 3, 52, 78, 312} {
		perm, rec, err := g.Permutation(n)
		if err != nil {
			t.Fatal(err)
		}
		if len(perm) != n || rec.Cards != n || rec.Mode != ModeGLI19 || rec.Deterministic {
			t.Fatalf("n=%d: bad result len=%d rec=%+v", n, len(perm), rec)
		}
		seen := make([]bool, n)
		for _, p := range perm {
			if p < 0 || p >= n || seen[p] {
				t.Fatalf("n=%d: not a permutation: %v", n, perm)
			}
			seen[p] = true
		}
	}
	if _, _, err := g.Permutation(-1); err == nil {
		t.Fatal("negative count accepted")
	}
}

func TestGLI19ShuffleGeneric(t *testing.T) {
	g := newTestGLI19(t)
	cards := []string{"a", "b", "c", "d", "e", "f"}
	orig := slices.Clone(cards)
	if _, err := Shuffle[string](g, cards); err != nil {
		t.Fatal(err)
	}
	a, b := slices.Clone(cards), slices.Clone(orig)
	slices.Sort(a)
	slices.Sort(b)
	if !slices.Equal(a, b) {
		t.Fatalf("cards lost or duplicated: %v", cards)
	}
}

// Every shuffle starts with a reseed from fresh entropy (a 48 byte read),
// then the record id (16 bytes).
func TestGLI19ReseedsBeforeEveryShuffle(t *testing.T) {
	src := &countingEntropy{failAt: -1}
	g, err := newGLI19(src)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 5 {
		before := len(src.sizes)
		if _, _, err := g.Permutation(1); err != nil {
			t.Fatal(err)
		}
		if got := src.sizes[before:]; len(got) != 2 || got[0] != drbgReseedEntropy || got[1] != 16 {
			t.Fatalf("shuffle %d: want a %d byte reseed then a 16 byte id, got %v", i, drbgReseedEntropy, got)
		}
	}
}

// Fresh entropy is also mixed in per chunk of generator output.
func TestGLI19MixesFreshEntropyPerChunk(t *testing.T) {
	src := &countingEntropy{failAt: -1}
	g, err := newGLI19(src)
	if err != nil {
		t.Fatal(err)
	}
	before := len(src.sizes)
	if _, _, err := g.Permutation(312); err != nil {
		t.Fatal(err)
	}
	reads := src.sizes[before:]
	if reads[0] != drbgReseedEntropy {
		t.Fatalf("first read %d", reads[0])
	}
	if len(reads) < 10 {
		t.Fatalf("only %d entropy reads for a 312 card shoe", len(reads))
	}
	if reads[1] != 16 {
		t.Fatalf("record id read %d", reads[1])
	}
	for _, r := range reads[2:] {
		if r != gli19Refresh {
			t.Fatalf("refresh read of %d bytes", r)
		}
	}
}

func TestGLI19EntropyFailureGivesNoOutput(t *testing.T) {
	// failAt counts reads: 0 is the start-up sample, 1 is instantiate, 2 is
	// the reseed, 3 is the first refresh inside the shuffle.
	for _, at := range []int{2, 3, 5} {
		src := &countingEntropy{failAt: at}
		g, err := newGLI19(src)
		if err != nil {
			t.Fatal(err)
		}
		perm, _, err := g.Permutation(100)
		if !errors.Is(err, ErrEntropy) || perm != nil {
			t.Fatalf("failAt %d: perm=%v err=%v", at, perm, err)
		}
	}
	for _, at := range []int{0, 1} {
		src := &countingEntropy{failAt: at}
		if _, err := newGLI19(src); !errors.Is(err, ErrEntropy) {
			t.Fatalf("failAt %d at start: %v", at, err)
		}
	}
}

func TestGLI19FreshShuffleEveryTime(t *testing.T) {
	g := newTestGLI19(t)
	seen := map[string]bool{}
	for range 2000 {
		perm, _, err := g.Permutation(52)
		if err != nil {
			t.Fatal(err)
		}
		k := string(rune(0)) + func() string {
			b := make([]byte, len(perm))
			for i, p := range perm {
				b[i] = byte(p)
			}
			return string(b)
		}()
		if seen[k] {
			t.Fatal("a 52 card ordering repeated")
		}
		seen[k] = true
	}
}

// Reach: every one of the 120 orderings of 5 cards shows up, each close to
// its expected count. Expected 500 per ordering at 60,000 shuffles, standard
// deviation about 22; the bound is 6 deviations.
func TestGLI19ReachSmallDeck(t *testing.T) {
	g := newTestGLI19(t)
	counts := map[[5]int]int{}
	const shuffles = 60000
	for range shuffles {
		perm, _, err := g.Permutation(5)
		if err != nil {
			t.Fatal(err)
		}
		counts[[5]int(perm)]++
	}
	if len(counts) != 120 {
		t.Fatalf("only %d of 120 orderings seen", len(counts))
	}
	for k, c := range counts {
		if c < 360 || c > 640 {
			t.Fatalf("ordering %v seen %d times, expected about 500", k, c)
		}
	}
}

// Card by position over a 6 card deck: each cell expected 10,000 of 60,000.
func TestGLI19UniformPositions(t *testing.T) {
	g := newTestGLI19(t)
	var grid [6][6]int
	for range 60000 {
		perm, _, _ := g.Permutation(6)
		for pos, card := range perm {
			grid[card][pos]++
		}
	}
	for c := range grid {
		for p := range grid[c] {
			if v := grid[c][p]; v < 9400 || v > 10600 { // about 6.5 deviations
				t.Fatalf("card %d at position %d: %d times", c, p, v)
			}
		}
	}
}

func TestGLI19DrawBufferWiped(t *testing.T) {
	d, err := newHMACDRBG(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	dr := &gli19Draw{drbg: d, entropy: rand.Reader}
	p := make([]byte, 8)
	if _, err := dr.Read(p); err != nil {
		t.Fatal(err)
	}
	if allZero(dr.buf[:]) {
		t.Fatal("buffer empty after a read")
	}
	dr.wipe()
	if !allZero(dr.buf[:]) || dr.filled {
		t.Fatal("buffer not wiped")
	}
}

func allZero(b []byte) bool {
	for _, x := range b {
		if x != 0 {
			return false
		}
	}
	return true
}

func TestGLI19Concurrent(t *testing.T) {
	g := newTestGLI19(t)
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				if _, _, err := g.Permutation(52); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

// Mode 2 is not switched on by this change.
func TestNewGLI19StillNotImplemented(t *testing.T) {
	if _, err := New(ModeGLI19); !errors.Is(err, ErrNotImplemented) {
		t.Fatalf("got %v", err)
	}
}
