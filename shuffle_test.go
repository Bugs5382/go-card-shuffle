package shuffle_test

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
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	shuffle "github.com/Bugs5382/go-card-shuffle"
)

func newStandard(t *testing.T) shuffle.Shuffler {
	t.Helper()
	s, err := shuffle.New(shuffle.ModeStandard)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func deck(n int) []int {
	d := make([]int, n)
	for i := range d {
		d[i] = i
	}
	return d
}

func TestShuffleIsAPermutation(t *testing.T) {
	s := newStandard(t)
	for _, n := range []int{0, 1, 2, 3, 7, 52, 104, 312} {
		d := deck(n)
		rec, err := shuffle.Shuffle(s, d)
		if err != nil {
			t.Fatal(err)
		}
		if len(d) != n || rec.Cards != n {
			t.Fatalf("n=%d: length %d, record %d", n, len(d), rec.Cards)
		}
		sorted := slices.Clone(d)
		slices.Sort(sorted)
		if !slices.Equal(sorted, deck(n)) {
			t.Fatalf("n=%d: a card was lost or duplicated", n)
		}
	}
}

func TestShuffleAnyCardType(t *testing.T) {
	type card struct {
		Suit string
		Rank int
	}
	cards := []card{{"a", 1}, {"b", 2}, {"c", 3}, {"d", 4}}
	if _, err := shuffle.Shuffle(newStandard(t), cards); err != nil {
		t.Fatal(err)
	}
	if len(cards) != 4 {
		t.Fatal("length changed")
	}
}

func TestShuffleActuallyMoves(t *testing.T) {
	s := newStandard(t)
	d := deck(52)
	if _, err := shuffle.Shuffle(s, d); err != nil {
		t.Fatal(err)
	}
	if slices.Equal(d, deck(52)) {
		t.Fatal("a 52 card shuffle left the deck in order (odds 1 in 8e67)")
	}
}

func TestRecordNamesTheMode(t *testing.T) {
	rec, err := shuffle.Shuffle(newStandard(t), deck(5))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Mode != shuffle.ModeStandard || rec.Source != "crypto/rand" ||
		rec.Algorithm != "fisher-yates-durstenfeld/rejection-sampling" || rec.Version == "" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.Deterministic {
		t.Fatal("production shuffler must not be marked deterministic")
	}
}

func TestPermutationRejectsNegative(t *testing.T) {
	if _, _, err := newStandard(t).Permutation(-1); err == nil {
		t.Fatal("negative n must fail")
	}
}

// fakeSource shows that any game can plug its own Source and Shuffler in.
type fakeSource struct{ calls int }

func (f *fakeSource) Read(p []byte) (int, error) {
	f.calls++
	for i := range p {
		p[i] = 0xff
	}
	return len(p), nil
}

func TestFakeSourceAndInterface(t *testing.T) {
	f := &fakeSource{}
	s := shuffle.NewUnsafeFromReader(f)
	d := deck(5)
	if _, err := shuffle.Shuffle(s, d); err != nil {
		t.Fatal(err)
	}
	if f.calls == 0 {
		t.Fatal("the fake source was never read")
	}
}

func TestEntropyFailureLeavesDeckUntouchedAndNeverFallsBack(t *testing.T) {
	s := shuffle.NewUnsafeFromReader(errReader{})
	d := deck(52)
	_, err := shuffle.Shuffle(s, d)
	if !errors.Is(err, shuffle.ErrEntropy) {
		t.Fatalf("got %v, want ErrEntropy", err)
	}
	if !slices.Equal(d, deck(52)) {
		t.Fatal("deck changed although the shuffle failed")
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestUnsafeSeededIsDeterministicAndMarked(t *testing.T) {
	a := shuffle.NewUnsafeSeeded([]byte("seed"))
	b := shuffle.NewUnsafeSeeded([]byte("seed"))
	c := shuffle.NewUnsafeSeeded([]byte("other"))
	da, db, dc := deck(52), deck(52), deck(52)
	ra, err := shuffle.Shuffle(a, da)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := shuffle.Shuffle(b, db); err != nil {
		t.Fatal(err)
	}
	if _, err := shuffle.Shuffle(c, dc); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(da, db) {
		t.Fatal("same seed must give the same deck")
	}
	if slices.Equal(da, dc) {
		t.Fatal("different seeds should differ")
	}
	if !ra.Deterministic || !strings.Contains(ra.Source, "UNSAFE") {
		t.Fatalf("record must say it is not production randomness: %+v", ra)
	}
}

// TestProductionCodeDoesNotImportMathRand fails if any non-test source file
// in the module imports math/rand or math/rand/v2.
func TestProductionCodeDoesNotImportMathRand(t *testing.T) {
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() && (info.Name() == ".git" || info.Name() == "testdata") {
			return filepath.SkipDir
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, imp := range f.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if p == "math/rand" || p == "math/rand/v2" {
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
