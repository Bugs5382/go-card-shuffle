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
	"crypto/sha256"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
)

// The statistical battery for ModeGLI19.
//
// GLI-19 names seven tests for the final outcome of a shuffle: total
// distribution (chi-square), overlaps, coupon collector, runs, interplay
// correlation, serial correlation and duplicates. It gives no sample size for
// software and leaves the combination to the lab (99 percent combined
// confidence). This file is the package's own version of those seven tests,
// run on final deck orders from the real ModeGLI19 shuffler.
//
// Sample sizes
//
//	reduced (go test):  20,000 shuffles of 52 cards, 20,000 of 5 cards
//	full (task stats):  1,000,000 shuffles of 52 cards, 1,000,000 of 5 cards
//	                    (set GO_CARD_SHUFFLE_STATS=full)
//
// Pass rule: every test yields one p-value, and a test passes when p is at
// least batAlpha = 1e-6. That is deliberately far stricter than a 99 percent
// combined criterion would need (which is about 0.01 / 7 per test): a build
// must not fail by chance, and a real fault (the known-bad shuffles below)
// gives p-values near zero at either size. The report also prints the 99
// percent combined verdict (Bonferroni, 0.01 / number of tests) for a lab.

const (
	batAlpha = 1e-6
	batN     = 52 // the deck for the main tests
	batSmall = 5  // the deck for the duplicate frequency test
)

func batSizes() (big, small int, full bool) {
	if os.Getenv("GO_CARD_SHUFFLE_STATS") == "full" {
		return 1_000_000, 1_000_000, true
	}
	return 20_000, 20_000, false
}

// batResult is one test's outcome.
type batResult struct {
	Name   string
	P      float64
	Detail string
}

// pass is false for a NaN p-value, which counts as a failure.
func (r batResult) pass() bool { return r.P >= batAlpha }

// ---- statistics helpers ----

// chiSquareTail returns P(X >= x) for X ~ chi-square with df degrees of
// freedom, as the regularised upper incomplete gamma function Q(df/2, x/2).
func chiSquareTail(df, x float64) float64 {
	if x <= 0 {
		return 1
	}
	return gammaQ(df/2, x/2)
}

func gammaQ(a, x float64) float64 {
	if x < a+1 {
		return 1 - gammaPSeries(a, x)
	}
	return gammaQContinued(a, x)
}

func gammaPSeries(a, x float64) float64 {
	lg, _ := math.Lgamma(a)
	sum := 1 / a
	term := sum
	for n := 1; n < 100000; n++ {
		term *= x / (a + float64(n))
		sum += term
		if math.Abs(term) < math.Abs(sum)*1e-16 {
			break
		}
	}
	return sum * math.Exp(-x+a*math.Log(x)-lg)
}

func gammaQContinued(a, x float64) float64 {
	lg, _ := math.Lgamma(a)
	const tiny = 1e-300
	b := x + 1 - a
	c := 1 / tiny
	d := 1 / b
	h := d
	for i := 1; i < 100000; i++ {
		an := -float64(i) * (float64(i) - a)
		b += 2
		d = an*d + b
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = b + an/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < 1e-16 {
			break
		}
	}
	return math.Exp(-x+a*math.Log(x)-lg) * h
}

// normalTwoSided returns P(|Z| >= |z|) for a standard normal Z.
func normalTwoSided(z float64) float64 { return math.Erfc(math.Abs(z) / math.Sqrt2) }

// chiSquareBins returns the statistic and p-value for observed counts against
// expected counts, df = len-1.
func chiSquareBins(obs []int, exp []float64) (float64, float64) {
	stat := 0.0
	for i := range obs {
		d := float64(obs[i]) - exp[i]
		stat += d * d / exp[i]
	}
	return stat, chiSquareTail(float64(len(obs)-1), stat)
}

// ---- reference distributions ----

// eulerianProbs returns P(a random n-card order has d descents), d = 0..n-1.
func eulerianProbs(n int) []float64 {
	p := []float64{1}
	for m := 2; m <= n; m++ {
		q := make([]float64, m)
		for k := range q {
			v := 0.0
			if k < len(p) {
				v += float64(k+1) * p[k]
			}
			if k-1 >= 0 && k-1 < len(p) {
				v += float64(m-k) * p[k-1]
			}
			q[k] = v / float64(m)
		}
		p = q
	}
	return p
}

// couponPMF returns P(T = t) for t = 0..tmax, where T is the number of draws
// to see all n values, each draw uniform over n.
func couponPMF(n, tmax int) []float64 {
	pmf := make([]float64, tmax+1)
	state := make([]float64, n+1) // state[k]: k distinct seen, not done
	state[0] = 1
	for t := 1; t <= tmax; t++ {
		next := make([]float64, n+1)
		for k := 0; k < n; k++ {
			if state[k] == 0 {
				continue
			}
			stay := float64(k) / float64(n)
			next[k] += state[k] * stay
			if k+1 == n {
				pmf[t] += state[k] * (1 - stay)
			} else {
				next[k+1] += state[k] * (1 - stay)
			}
		}
		state = next
	}
	return pmf
}

// ---- the accumulator: one pass over the shuffles ----

type batAcc struct {
	n, shuffles int

	grid  [batN][batN]int // card by position
	pairs [batN][batN]int // card a directly followed by card b
	desc  []int           // histogram of descents

	// coupon collector on position 0
	seen     [batN]bool
	nSeen    int
	draws    int
	collects []int

	// interplay (within a deck) and serial (between consecutive decks)
	inZ, serZ []float64
	prev      []int

	// duplicates
	hashes map[[16]byte]int
	dups   int
}

func newBatAcc() *batAcc {
	return &batAcc{n: batN, desc: make([]int, batN), hashes: map[[16]byte]int{}}
}

func spearmanZ(a, b []int) float64 {
	n := len(a)
	mu := float64(n-1) / 2
	var num, den float64
	for i := range a {
		x, y := float64(a[i])-mu, float64(b[i])-mu
		num += x * y
		den += x * x
	}
	return num / den * math.Sqrt(float64(n-1))
}

func (a *batAcc) add(perm []int) {
	a.shuffles++
	for pos, card := range perm {
		a.grid[card][pos]++
	}
	d := 0
	for i := 0; i+1 < len(perm); i++ {
		a.pairs[perm[i]][perm[i+1]]++
		if perm[i+1] < perm[i] {
			d++
		}
	}
	a.desc[d]++

	first := perm[0]
	a.draws++
	if !a.seen[first] {
		a.seen[first] = true
		a.nSeen++
		if a.nSeen == batN {
			a.collects = append(a.collects, a.draws)
			a.seen = [batN]bool{}
			a.nSeen, a.draws = 0, 0
		}
	}

	identity := make([]int, len(perm))
	for i := range identity {
		identity[i] = i
	}
	a.inZ = append(a.inZ, spearmanZ(identity, perm))
	if a.prev != nil {
		a.serZ = append(a.serZ, spearmanZ(a.prev, perm))
	}
	a.prev = append(a.prev[:0], perm...)

	h := sha256.New()
	for _, c := range perm {
		h.Write([]byte{byte(c)})
	}
	var key [16]byte
	copy(key[:], h.Sum(nil))
	a.hashes[key]++
	if a.hashes[key] > 1 {
		a.dups++
	}
}

// ---- the seven tests ----

func (a *batAcc) totalDistribution() batResult {
	s := float64(a.shuffles)
	e := s / batN
	stat := 0.0
	for c := range a.grid {
		for p := range a.grid[c] {
			d := float64(a.grid[c][p]) - e
			stat += d * d / e
		}
	}
	// Each row and column of the grid is fixed, so the statistic follows
	// n/(n-1) times a chi-square with (n-1)^2 degrees of freedom.
	scaled := stat * float64(batN-1) / batN
	df := float64((batN - 1) * (batN - 1))
	return batResult{"total distribution (chi-square)", chiSquareTail(df, scaled),
		fmt.Sprintf("card x position grid, chi2=%.1f df=%.0f", scaled, df)}
}

func (a *batAcc) overlaps() batResult {
	s := float64(a.shuffles)
	e := s / batN
	sd := math.Sqrt(s * (1.0 / batN) * (1 - 1.0/batN))
	zmax := 0.0
	for x := range a.pairs {
		for y := range a.pairs[x] {
			if x == y {
				continue
			}
			if z := math.Abs(float64(a.pairs[x][y])-e) / sd; z > zmax {
				zmax = z
			}
		}
	}
	cells := float64(batN * (batN - 1))
	return batResult{"overlaps (adjacent pairs)", math.Min(1, cells*normalTwoSided(zmax)),
		fmt.Sprintf("largest |z| over %.0f pairs = %.2f (Bonferroni)", cells, zmax)}
}

func (a *batAcc) couponCollector() batResult {
	m := len(a.collects)
	if m < 20 {
		return batResult{"coupon collector (first card)", 0,
			fmt.Sprintf("only %d complete collections, expected about %d", m, a.shuffles/236)}
	}
	const tmax = 4000
	pmf := couponPMF(batN, tmax)
	bins := max(3, m/20)
	// Equal-probability bins from the exact distribution.
	edges := make([]int, 0, bins)
	cum, next := 0.0, 1.0/float64(bins)
	for t, p := range pmf {
		cum += p
		if cum >= next && len(edges) < bins-1 {
			edges = append(edges, t)
			next += 1.0 / float64(bins)
		}
	}
	obs := make([]int, bins)
	exp := make([]float64, bins)
	lo := 0
	for i := 0; i < bins; i++ {
		hi := tmax
		if i < len(edges) {
			hi = edges[i]
		}
		for t := lo; t <= hi && t <= tmax; t++ {
			exp[i] += pmf[t] * float64(m)
		}
		lo = hi + 1
	}
	for _, t := range a.collects {
		i := sort.SearchInts(edges, t)
		obs[i]++
	}
	// Probability beyond tmax is below 1e-15; fold into the last bin.
	stat, p := chiSquareBins(obs, exp)
	return batResult{"coupon collector (first card)", p,
		fmt.Sprintf("%d collections in %d bins, chi2=%.1f", m, bins, stat)}
}

func (a *batAcc) runs() batResult {
	probs := eulerianProbs(batN)
	s := float64(a.shuffles)
	var obs []int
	var exp []float64
	co, ce := 0, 0.0
	for d := range probs {
		co += a.desc[d]
		ce += probs[d] * s
		if ce >= 10 {
			obs, exp = append(obs, co), append(exp, ce)
			co, ce = 0, 0
		}
	}
	if ce > 0 {
		obs[len(obs)-1] += co
		exp[len(exp)-1] += ce
	}
	stat, p := chiSquareBins(obs, exp)
	return batResult{"runs (ascending runs per deck)", p,
		fmt.Sprintf("%d bins, chi2=%.1f", len(obs), stat)}
}

// meanVarP tests that z values look like a standard normal sample: the mean
// and the mean square, each with its own normal approximation, combined by
// the smaller p-value times two.
func meanVarP(z []float64) (float64, string) {
	n := float64(len(z))
	var sum, sq float64
	for _, v := range z {
		sum += v
		sq += v * v
	}
	zMean := sum / math.Sqrt(n)
	zVar := (sq - n) / math.Sqrt(2*n)
	p := math.Min(1, 2*math.Min(normalTwoSided(zMean), normalTwoSided(zVar)))
	return p, fmt.Sprintf("mean z=%.2f, variance z=%.2f over %d values", zMean, zVar, len(z))
}

func (a *batAcc) interplay() batResult {
	p, d := meanVarP(a.inZ)
	return batResult{"interplay (rank correlation inside a deck)", p, d}
}

func (a *batAcc) serial() batResult {
	p, d := meanVarP(a.serZ)
	return batResult{"serial correlation (deck t against t+1)", p, d}
}

func (a *batAcc) duplicates(small []int) batResult {
	// (a) No 52-card deck may repeat (chance is about 2^-200).
	// (b) Whole-deck frequencies of a 5-card deck match the 120 orderings.
	if a.dups > 0 {
		return batResult{"duplicates", 0, fmt.Sprintf("%d repeated %d-card decks", a.dups, batN)}
	}
	total := 0
	for _, c := range small {
		total += c
	}
	exp := make([]float64, len(small))
	for i := range exp {
		exp[i] = float64(total) / float64(len(small))
	}
	stat, p := chiSquareBins(small, exp)
	return batResult{"duplicates (whole decks)", p,
		fmt.Sprintf("no repeated %d-card deck; %d-card orderings chi2=%.1f df=%d", batN, batSmall, stat, len(small)-1)}
}

func (a *batAcc) results(small []int) []batResult {
	return []batResult{
		a.totalDistribution(), a.overlaps(), a.couponCollector(), a.runs(),
		a.interplay(), a.serial(), a.duplicates(small),
	}
}

// ---- running it ----

// batRun feeds the accumulator from a shuffle function and also counts the
// orderings of small decks.
func batRun(shuffle func(n int) ([]int, error), big, small int) ([]batResult, error) {
	acc := newBatAcc()
	for range big {
		p, err := shuffle(batN)
		if err != nil {
			return nil, err
		}
		acc.add(p)
	}
	index := map[[batSmall]int]int{}
	counts := make([]int, 120)
	next := 0
	for range small {
		p, err := shuffle(batSmall)
		if err != nil {
			return nil, err
		}
		k := [batSmall]int(p)
		i, ok := index[k]
		if !ok {
			i = next
			index[k] = i
			next++
		}
		counts[i]++
	}
	return acc.results(counts), nil
}

func batReport(t *testing.T, title string, res []batResult, big, small int) bool {
	t.Helper()
	ok := true
	combined := 0.01 / float64(len(res))
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s: %d shuffles of %d cards, %d of %d cards\n", title, big, batN, small, batSmall)
	fmt.Fprintf(&b, "%-46s %-12s %-6s %-6s\n", "test", "p-value", "gate", "99%")
	for _, r := range res {
		gate, c99 := "pass", "pass"
		if !r.pass() {
			gate, ok = "FAIL", false
		}
		if !(r.P >= combined) {
			c99 = "FAIL"
		}
		fmt.Fprintf(&b, "%-46s %-12.4g %-6s %-6s %s\n", r.Name, r.P, gate, c99, r.Detail)
	}
	t.Log(b.String())
	return ok
}

// permFromShuffler adapts a Shuffler.
func permFromShuffler(s Shuffler) func(int) ([]int, error) {
	return func(n int) ([]int, error) {
		p, _, err := s.Permutation(n)
		return p, err
	}
}

// ---- known-bad shuffles: the battery must flag them ----

// batNaiveSwap swaps every position with a random position in the whole deck, a
// classic biased shuffle.
func batNaiveSwap(n int) ([]int, error) {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := 0; i < n; i++ {
		j, err := uniform(cryptoSource{}, uint64(n))
		if err != nil {
			return nil, err
		}
		p[i], p[j] = p[j], p[i]
	}
	return p, nil
}

// sattolo is Fisher-Yates with the range one short: it only makes cyclic
// orders, so no card ever stays where it started.
func sattolo(n int) ([]int, error) {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(cryptoSource{}, uint64(i))
		if err != nil {
			return nil, err
		}
		p[i], p[j] = p[j], p[i]
	}
	return p, nil
}

// stuckEvery repeats the previous deck every 50th shuffle, a duplicate and
// serial fault.
func stuckEvery() func(int) ([]int, error) {
	var last []int
	count := 0
	return func(n int) ([]int, error) {
		count++
		if count%50 == 0 && len(last) == n {
			return append([]int(nil), last...), nil
		}
		p, err := fisherYates(n)
		last = p
		return p, err
	}
}

// fisherYates is a correct Fisher-Yates, the base of stuckEvery.
func fisherYates(n int) ([]int, error) {
	p := make([]int, n)
	for i := range p {
		p[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(cryptoSource{}, uint64(i)+1)
		if err != nil {
			return nil, err
		}
		p[i], p[j] = p[j], p[i]
	}
	return p, nil
}

// ---- the tests ----

func TestBatteryGLI19(t *testing.T) {
	big, small, full := batSizes()
	g, err := newGLI19(cryptoSource{})
	if err != nil {
		t.Fatal(err)
	}
	res, err := batRun(permFromShuffler(g), big, small)
	if err != nil {
		t.Fatal(err)
	}
	title := "ModeGLI19 (reduced size)"
	if full {
		title = "ModeGLI19 (full size)"
	}
	if !batReport(t, title, res, big, small) {
		t.Fatal("the battery flagged ModeGLI19")
	}
}

func TestBatteryGLI19FlagsKnownBad(t *testing.T) {
	big, small, _ := batSizes()
	for name, f := range map[string]func(int) ([]int, error){
		"naive swap":            batNaiveSwap,
		"sattolo (cyclic only)": sattolo,
		"repeats every 50th":    stuckEvery(),
	} {
		res, err := batRun(f, big, small)
		if err != nil {
			t.Fatal(err)
		}
		if batReport(t, "known bad: "+name, res, big, small) {
			t.Errorf("%s was not flagged", name)
		}
	}
}

func TestBatteryGLI19Helpers(t *testing.T) {
	// Published chi-square critical values: P(X >= x) = 0.05 and 0.01.
	for _, c := range []struct {
		df, x, p float64
	}{
		{1, 3.841459, 0.05}, {10, 18.307038, 0.05}, {100, 124.342113, 0.05},
		{10, 23.209251, 0.01}, {2601, 2601, 0.5},
	} {
		got := chiSquareTail(c.df, c.x)
		tol := 1e-4
		if c.df == 2601 {
			tol = 0.03 // the median of chi-square sits a little below its mean
		}
		if math.Abs(got-c.p) > tol {
			t.Errorf("chi-square tail df=%v x=%v: got %v want %v", c.df, c.x, got, c.p)
		}
	}
	if p := normalTwoSided(1.959964); math.Abs(p-0.05) > 1e-5 {
		t.Errorf("normal tail %v", p)
	}
	// Reference distributions sum to one.
	sum := 0.0
	for _, p := range eulerianProbs(batN) {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("eulerian sums to %v", sum)
	}
	sum = 0
	for _, p := range couponPMF(batN, 4000) {
		sum += p
	}
	if math.Abs(sum-1) > 1e-9 {
		t.Errorf("coupon pmf sums to %v", sum)
	}
	// Mean of the coupon time is n * H(n).
	mean := 0.0
	for t2, p := range couponPMF(batN, 4000) {
		mean += float64(t2) * p
	}
	h := 0.0
	for k := 1; k <= batN; k++ {
		h += 1 / float64(k)
	}
	if math.Abs(mean-float64(batN)*h) > 1e-3 {
		t.Errorf("coupon mean %v want %v", mean, float64(batN)*h)
	}
}
