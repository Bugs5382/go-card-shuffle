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
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// faultSource is crypto/rand until read number stuckFrom, then all zeros.
type faultSource struct {
	reads     atomic.Int64
	stuckFrom int64
}

func (f *faultSource) Read(p []byte) (int, error) {
	if f.reads.Add(1)-1 >= f.stuckFrom {
		clear(p)
		return len(p), nil
	}
	return rand.Read(p)
}

func wantSelfTest(t *testing.T, err error, test string) {
	t.Helper()
	var st *SelfTestError
	if !errors.Is(err, ErrSelfTest) || !errors.As(err, &st) || st.Test != test {
		t.Fatalf("want self test failure %q, got %v", test, err)
	}
}

// binomialTail returns P(X >= k) for X ~ Binomial(n, p).
func binomialTail(n, k int, p float64) float64 {
	lg := func(x int) float64 { v, _ := math.Lgamma(float64(x) + 1); return v }
	sum := 0.0
	for i := k; i <= n; i++ {
		sum += math.Exp(lg(n) - lg(i) - lg(n-i) + float64(i)*math.Log(p) + float64(n-i)*math.Log(1-p))
	}
	return sum
}

func TestHealthCutoffs(t *testing.T) {
	alpha := math.Pow(2, -40)
	// The count includes the window's first byte, so it is 1 + Binomial(W-1).
	if got := binomialTail(healthAPTWindow-1, healthAPTCutoff-1, 1.0/256); got > alpha {
		t.Fatalf("cutoff %d too low: tail %g > 2^-40", healthAPTCutoff, got)
	}
	if got := binomialTail(healthAPTWindow-1, healthAPTCutoff-2, 1.0/256); got <= alpha {
		t.Fatalf("cutoff %d not the smallest: tail %g", healthAPTCutoff, got)
	}
	// Repetition: 1 + ceil(40/8) equal bytes in a row.
	if healthRCTCutoff != 1+5 {
		t.Fatalf("repetition cutoff %d", healthRCTCutoff)
	}
}

func TestHealthRepetitionCount(t *testing.T) {
	ok := &healthSource{src: bytes.NewReader(append(bytes.Repeat([]byte{7}, healthRCTCutoff-1), 8, 9))}
	if _, err := ok.Read(make([]byte, 7)); err != nil {
		t.Fatalf("%d equal bytes failed: %v", healthRCTCutoff-1, err)
	}
	bad := &healthSource{src: bytes.NewReader(bytes.Repeat([]byte{7}, healthRCTCutoff))}
	p := bytes.Repeat([]byte{0xff}, healthRCTCutoff)
	_, err := bad.Read(p)
	wantSelfTest(t, err, "entropy-health")
	if !bytes.Equal(p, make([]byte, len(p))) {
		t.Fatal("failed read left bytes in the caller buffer")
	}
	// The failure is latched.
	if _, err := bad.Read(make([]byte, 1)); err == nil {
		t.Fatal("latched source gave bytes")
	}
}

func TestHealthAdaptiveProportion(t *testing.T) {
	// A window with the first byte repeated cutoff-1 times in all passes,
	// at the cutoff fails. Fillers are all different so the repetition test
	// stays quiet.
	mk := func(count int) []byte {
		w := make([]byte, healthAPTWindow)
		w[0] = 0
		for i := 1; i < len(w); i++ {
			w[i] = byte(1 + i%250)
		}
		for i := 1; i < count; i++ {
			w[i*20] = 0 // spread out: no runs
		}
		return w
	}
	pass := &healthSource{src: bytes.NewReader(mk(healthAPTCutoff - 1))}
	if _, err := pass.Read(make([]byte, healthAPTWindow)); err != nil {
		t.Fatalf("count %d failed: %v", healthAPTCutoff-1, err)
	}
	fail := &healthSource{src: bytes.NewReader(mk(healthAPTCutoff))}
	_, err := fail.Read(make([]byte, healthAPTWindow))
	wantSelfTest(t, err, "entropy-health")
}

func TestHealthPassesRealEntropy(t *testing.T) {
	h := &healthSource{src: rand.Reader}
	buf := make([]byte, 1<<16)
	for range 64 { // 4 MiB
		if _, err := h.Read(buf); err != nil {
			t.Fatalf("healthy source failed: %v", err)
		}
	}
}

func TestSelfTestVectorsMatchPublishedFile(t *testing.T) {
	raw, err := os.ReadFile("testdata/hmac_drbg_sha256_kat.txt")
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range selfTestVectors {
		for _, field := range []string{v.entropy, v.nonce, v.pers, v.add1, v.add2, v.want} {
			if !strings.Contains(string(raw), field) {
				t.Fatalf("vector %d: %.16s... is not in the NIST vector file", i, field)
			}
		}
	}
	if err := drbgKAT(selfTestVectors); err != nil {
		t.Fatal(err)
	}
}

// Fault injection: a stuck entropy source at start stops the shuffler.
func TestFaultStuckSourceAtStart(t *testing.T) {
	g, err := newGLI19(&faultSource{stuckFrom: 0})
	wantSelfTest(t, err, "entropy-health")
	if g != nil {
		t.Fatal("a shuffler was built on a stuck source")
	}
}

// Fault injection: the source dies after start, in the middle of a shuffle.
// The shuffler deals nothing, then keeps refusing even if the source comes
// back.
func TestFaultStuckSourceMidShuffleLatches(t *testing.T) {
	// reads: 0 sample, 1 instantiate, 2 reseed, 3+ refreshes.
	src := &faultSource{stuckFrom: 4}
	g, err := newGLI19(src)
	if err != nil {
		t.Fatal(err)
	}
	perm, _, err := g.Permutation(312)
	wantSelfTest(t, err, "entropy-health")
	if perm != nil {
		t.Fatal("ordering returned after a failed self test")
	}
	src.stuckFrom = math.MaxInt64 // the source "recovers"
	if perm, _, err := g.Permutation(52); perm != nil || !errors.Is(err, ErrSelfTest) {
		t.Fatalf("shuffler recovered by itself: %v %v", perm, err)
	}
	var h HealthChecker = g
	wantSelfTest(t, h.Healthy(), "entropy-health")
	wantSelfTest(t, h.SelfTest(), "entropy-health")
}

func TestFaultStuckAtReseed(t *testing.T) {
	g, err := newGLI19(&faultSource{stuckFrom: 2})
	if err != nil {
		t.Fatal(err)
	}
	perm, _, err := g.Permutation(10)
	wantSelfTest(t, err, "entropy-health")
	if perm != nil {
		t.Fatal("ordering returned")
	}
}

func tamperVectors(t *testing.T) {
	t.Helper()
	orig := selfTestVectors
	bad := append([]drbgVector(nil), orig...)
	bad[0].want = strings.Repeat("0", len(bad[0].want))
	selfTestVectors = bad
	t.Cleanup(func() { selfTestVectors = orig })
}

func TestScheduledSelfTestByTime(t *testing.T) {
	g := newTestGLI19(t)
	clock := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
	g.now = func() time.Time { return clock }
	g.nextAt = clock.Add(g.interval)
	tamperVectors(t)
	// Not due yet: the tampered vector is not looked at.
	if _, _, err := g.Permutation(10); err != nil {
		t.Fatalf("ran a test before it was due: %v", err)
	}
	clock = clock.Add(g.interval)
	perm, _, err := g.Permutation(10)
	wantSelfTest(t, err, "drbg-kat")
	if perm != nil {
		t.Fatal("ordering returned after a failed scheduled test")
	}
	wantSelfTest(t, g.Healthy(), "drbg-kat")
}

func TestScheduledSelfTestByCount(t *testing.T) {
	g := newTestGLI19(t)
	g.every = 3
	tamperVectors(t)
	for i := 1; i <= 3; i++ {
		if _, _, err := g.Permutation(10); err != nil {
			t.Fatalf("shuffle %d: %v", i, err)
		}
	}
	_, _, err := g.Permutation(10)
	wantSelfTest(t, err, "drbg-kat")
}

func TestScheduledSelfTestPassesAndResets(t *testing.T) {
	g := newTestGLI19(t)
	g.every = 2
	for range 10 {
		if _, _, err := g.Permutation(10); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.SelfTest(); err != nil {
		t.Fatal(err)
	}
	if err := g.Healthy(); err != nil {
		t.Fatal(err)
	}
}

func TestSelfTestOnDemandFailureLatches(t *testing.T) {
	g := newTestGLI19(t)
	tamperVectors(t)
	wantSelfTest(t, g.SelfTest(), "drbg-kat")
	if _, _, err := g.Permutation(5); !errors.Is(err, ErrSelfTest) {
		t.Fatalf("got %v", err)
	}
}

type captureHandler struct{ buf *bytes.Buffer }

func (c captureHandler) Enabled(_ context.Context, _ slog.Level) bool { return true }
func (c captureHandler) Handle(_ context.Context, r slog.Record) error {
	c.buf.WriteString(r.Level.String() + " " + r.Message + "\n")
	return nil
}
func (c captureHandler) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c captureHandler) WithGroup(string) slog.Handler      { return c }

func TestFailureEmitsEvent(t *testing.T) {
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(captureHandler{&buf}))
	t.Cleanup(func() { slog.SetDefault(old) })
	_, _ = newGLI19(&faultSource{stuckFrom: 0})
	if !strings.Contains(buf.String(), "ERROR gli19 start-up self test failed") {
		t.Fatalf("no error event: %q", buf.String())
	}
}
