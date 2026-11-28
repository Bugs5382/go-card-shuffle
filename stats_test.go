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

// The statistical suite. Every check is a fixed-bound test on a fixed number of
// shuffles: a statistic is turned into a z score and the check fails when the
// score passes zBound (a one in several million false alarm for a correct
// shuffle). The same battery runs on a known-bad shuffle, which it must flag,
// so a suite that cannot detect bias fails too.
//
// The helpers are plain functions on a permGen, so any mode can be run through
// the same battery.

import (
	"fmt"
	"math"
	"testing"
)

const (
	statShuffles = 20000 // shuffles per check, as the brief asks for 20,000+
	zBound       = 5.0   // fail beyond five standard deviations
	smallDeck    = 5     // the small deck used for the repeated-order check
	smallShuffle = 12000 // 120 orders, about 100 of each
)

// permGen returns one ordering of n cards.
type permGen func(n int) []int

// chiZ turns a chi-square statistic with df degrees of freedom into a z score
// with the Wilson-Hilferty cube root approximation.
func chiZ(stat, df float64) float64 {
	return (math.Cbrt(stat/df) - (1 - 2/(9*df))) / math.Sqrt(2/(9*df))
}

// chiStat is the chi-square statistic of observed counts against expected
// probabilities over n draws in total.
func chiStat(obs []float64, prob []float64, n float64) float64 {
	var x float64
	for i, o := range obs {
		e := n * prob[i]
		x += (o - e) * (o - e) / e
	}
	return x
}

func uniformProbs(k int) []float64 {
	p := make([]float64, k)
	for i := range p {
		p[i] = 1 / float64(k)
	}
	return p
}

func collect(g permGen, n, count int) [][]int {
	out := make([][]int, count)
	for i := range out {
		out[i] = g(n)
	}
	return out
}

// check is one named statistic and whether it passed.
type check struct {
	name string
	z    float64
	ok   bool
}

func verdict(name string, z float64) check {
	return check{name: name, z: z, ok: math.Abs(z) < zBound}
}

// positionGrid is the 52 x 52 card by position chi-square. Each row and column
// of the table sums to a constant, which scales the statistic by (n-1)/n
// before it has (n-1)^2 degrees of freedom.
func positionGrid(perms [][]int) check {
	const n = 52
	obs := make([]float64, n*n)
	for _, p := range perms {
		for pos, card := range p {
			obs[card*n+pos]++
		}
	}
	x := chiStat(obs, uniformProbs(n*n), float64(len(perms)*n)) * (n - 1) / n
	return verdict("card x position 52x52", chiZ(x, (n-1)*(n-1)))
}

// edgePosition is the chi-square of which card sits at one position.
func edgePosition(name string, perms [][]int, pos int) check {
	const n = 52
	obs := make([]float64, n)
	for _, p := range perms {
		obs[p[pos]]++
	}
	return verdict(name, chiZ(chiStat(obs, uniformProbs(n), float64(len(perms))), n-1))
}

// adjacentPairs tests the suit pair and the rank pair of cards that sit side by
// side at positions (0,1), (2,3), ... The card number is suit*13 + rank.
func adjacentPairs(perms [][]int) []check {
	const n = 52
	suits := make([]float64, 16)
	ranks := make([]float64, 169)
	var pairs float64
	for _, p := range perms {
		for i := 0; i+1 < n; i += 2 {
			a, b := p[i], p[i+1]
			suits[(a/13)*4+b/13]++
			ranks[(a%13)*13+b%13]++
			pairs++
		}
	}
	sp := make([]float64, 16)
	for i := range sp {
		if i/4 == i%4 {
			sp[i] = 156.0 / 2652
		} else {
			sp[i] = 169.0 / 2652
		}
	}
	rp := make([]float64, 169)
	for i := range rp {
		if i/13 == i%13 {
			rp[i] = 12.0 / 2652
		} else {
			rp[i] = 16.0 / 2652
		}
	}
	return []check{
		verdict("adjacent suit pairs", chiZ(chiStat(suits, sp, pairs), 15)),
		verdict("adjacent rank pairs", chiZ(chiStat(ranks, rp, pairs), 168)),
	}
}

// serialCorrelation is the lag k serial correlation of the card values down
// the deck, averaged over all shuffles and compared with its expected value
// -(n-k)/(n(n-1)) using the spread seen across the shuffles.
func serialCorrelation(perms [][]int, lag int) check {
	const n = 52
	mean := float64(n-1) / 2
	var sum, sumSq float64
	for _, p := range perms {
		var num, den float64
		for i := 0; i < n; i++ {
			d := float64(p[i]) - mean
			den += d * d
			if i+lag < n {
				num += d * (float64(p[i+lag]) - mean)
			}
		}
		r := num / den
		sum += r
		sumSq += r * r
	}
	c := float64(len(perms))
	m := sum / c
	sd := math.Sqrt((sumSq - c*m*m) / (c - 1))
	want := -float64(n-lag) / float64(n*(n-1))
	return verdict(fmt.Sprintf("serial correlation lag %d", lag), (m-want)/(sd/math.Sqrt(c)))
}

// repeatedOrders counts the 52 card orders that came up twice (the chance that
// any does is below 10^-60) and checks that all 120 orders of a five card deck
// come up evenly.
func repeatedOrders(g permGen, perms [][]int) []check {
	seen := make(map[string]struct{}, len(perms))
	dups := 0
	for _, p := range perms {
		key := fmt.Sprint(p)
		if _, ok := seen[key]; ok {
			dups++
		}
		seen[key] = struct{}{}
	}
	repeat := check{name: "repeated 52 card orders", z: float64(dups), ok: dups == 0}

	index := map[string]int{}
	var all [][]int
	permute(nil, []int{0, 1, 2, 3, 4}, &all)
	for i, p := range all {
		index[fmt.Sprint(p)] = i
	}
	obs := make([]float64, len(all))
	for i := 0; i < smallShuffle; i++ {
		obs[index[fmt.Sprint(g(smallDeck))]]++
	}
	x := chiStat(obs, uniformProbs(len(all)), smallShuffle)
	return []check{repeat, verdict("all 120 orders of 5 cards", chiZ(x, 119))}
}

func permute(prefix, rest []int, out *[][]int) {
	if len(rest) == 0 {
		*out = append(*out, append([]int(nil), prefix...))
		return
	}
	for i := range rest {
		next := append(append([]int(nil), rest[:i]...), rest[i+1:]...)
		permute(append(prefix, rest[i]), next, out)
	}
}

// battery runs every check on shuffles from g and returns them all.
func battery(g permGen) []check {
	perms := collect(g, 52, statShuffles)
	checks := []check{
		positionGrid(perms),
		edgePosition("first position", perms, 0),
		edgePosition("last position", perms, 51),
	}
	checks = append(checks, adjacentPairs(perms)...)
	for _, lag := range []int{1, 2, 3} {
		checks = append(checks, serialCorrelation(perms, lag))
	}
	return append(checks, repeatedOrders(g, perms)...)
}

func failed(cs []check) (names []string) {
	for _, c := range cs {
		if !c.ok {
			names = append(names, fmt.Sprintf("%s (z=%.1f)", c.name, c.z))
		}
	}
	return names
}

// ---- generators -------------------------------------------------------

func shufflerGen(t testing.TB, s Shuffler) permGen {
	return func(n int) []int {
		p, _, err := s.Permutation(n)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
}

// naiveSwap is the classic wrong shuffle: swap every position with a position
// drawn from the whole deck. It looks random and is biased.
func naiveSwap(src Source) permGen {
	return func(n int) []int {
		p := identity(n)
		for i := range p {
			j, _ := uniform(src, uint64(n))
			p[i], p[j] = p[j], p[i]
		}
		return p
	}
}

// moduloByte is Fisher-Yates with the index drawn as one random byte taken
// modulo the range: the textbook modulo bias.
func moduloByte(src Source) permGen {
	return func(n int) []int {
		p := identity(n)
		var b [1]byte
		for i := n - 1; i > 0; i-- {
			_, _ = src.Read(b[:])
			j := int(b[0]) % (i + 1)
			p[i], p[j] = p[j], p[i]
		}
		return p
	}
}

// fewSwaps is an insufficient shuffle: a handful of random swaps.
func fewSwaps(src Source, swaps int) permGen {
	return func(n int) []int {
		p := identity(n)
		for k := 0; k < swaps; k++ {
			i, _ := uniform(src, uint64(n))
			j, _ := uniform(src, uint64(n))
			p[i], p[j] = p[j], p[i]
		}
		return p
	}
}

func identity(n int) []int {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	return p
}

func seededSrc(label string) Source { return &counterStream{seed: []byte(label)} }

// ---- tests ------------------------------------------------------------

func TestChiZKnownValues(t *testing.T) {
	// at the mean the score is near zero; far above the mean it is large
	if z := chiZ(2601, 2601); math.Abs(z) > 0.05 {
		t.Fatalf("z at the mean = %v", z)
	}
	if z := chiZ(2601*1.2, 2601); z < 5 {
		t.Fatalf("z at 120 percent of the mean = %v", z)
	}
	// 95th percentile of chi-square with 10 df is 18.307: z should be near 1.645
	if z := chiZ(18.307, 10); math.Abs(z-1.645) > 0.1 {
		t.Fatalf("z at the 95th percentile = %v", z)
	}
}

func TestBatterySeededStandard(t *testing.T) {
	g := shufflerGen(t, NewUnsafeSeeded([]byte("stats-standard")))
	if f := failed(battery(g)); len(f) > 0 {
		t.Fatalf("a correct shuffle was flagged: %v", f)
	}
}

func TestBatteryProductionSource(t *testing.T) {
	s, err := New(ModeStandard)
	if err != nil {
		t.Fatal(err)
	}
	if f := failed(battery(shufflerGen(t, s))); len(f) > 0 {
		t.Fatalf("the production shuffle was flagged: %v", f)
	}
}

// TestBatteryFlagsKnownBadShuffles is the must-fail check: each known bad
// shuffle has to be flagged, or the suite proves nothing.
func TestBatteryFlagsKnownBadShuffles(t *testing.T) {
	bad := map[string]permGen{
		"naive swap with the whole deck": naiveSwap(seededSrc("bad-naive")),
		"modulo bias on a random byte":   moduloByte(seededSrc("bad-modulo")),
		"only 30 random swaps":           fewSwaps(seededSrc("bad-few"), 30),
	}
	for name, g := range bad {
		if len(failed(battery(g))) == 0 {
			t.Errorf("known bad shuffle %q was not flagged", name)
		}
	}
}

// TestBatteryStableAcrossSeeds guards the bounds: several seeds, no false alarm.
func TestBatteryStableAcrossSeeds(t *testing.T) {
	for i := 0; i < 5; i++ {
		g := shufflerGen(t, NewUnsafeSeeded([]byte(fmt.Sprintf("stable-%d", i))))
		if f := failed(battery(g)); len(f) > 0 {
			t.Fatalf("seed %d: %v", i, f)
		}
	}
}
