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
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
)

type katCase struct {
	kind   string
	fields [][2]string
}

func (c katCase) all(name string) [][]byte {
	var out [][]byte
	for _, f := range c.fields {
		if f[0] == name {
			b, err := hex.DecodeString(f[1])
			if err != nil {
				panic(err)
			}
			out = append(out, b)
		}
	}
	return out
}

func (c katCase) one(name string) []byte {
	if v := c.all(name); len(v) > 0 {
		return v[0]
	}
	return nil
}

func loadKAT(t *testing.T) []katCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/hmac_drbg_sha256_kat.txt")
	if err != nil {
		t.Fatal(err)
	}
	var cases []katCase
	var cur *katCase
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if k == "kind" {
			cases = append(cases, katCase{kind: v})
			cur = &cases[len(cases)-1]
			continue
		}
		cur.fields = append(cur.fields, [2]string{k, v})
	}
	return cases
}

// TestHMACDRBGKnownAnswer runs the public NIST CAVP vectors: instantiate,
// (reseed), generate and discard, generate and compare.
func TestHMACDRBGKnownAnswer(t *testing.T) {
	cases := loadKAT(t)
	if len(cases) < 20 {
		t.Fatalf("only %d vectors loaded", len(cases))
	}
	for i, c := range cases {
		d := &hmacDRBG{}
		d.instantiate(c.one("EntropyInput"), c.one("Nonce"), c.one("PersonalizationString"))
		if c.kind == "pr_false" {
			d.reseedWith(c.one("EntropyInputReseed"), c.one("AdditionalInputReseed"))
		}
		add := c.all("AdditionalInput")
		if len(add) != 2 {
			t.Fatalf("case %d: want two additional inputs, got %d", i, len(add))
		}
		want := c.one("ReturnedBits")
		got := make([]byte, len(want))
		if err := d.Generate(got, add[0]); err != nil {
			t.Fatal(err)
		}
		if err := d.Generate(got, add[1]); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("case %d (%s): got %x want %x", i, c.kind, got, want)
		}
	}
}

// fixedEntropy hands out the same bytes on every read.
type fixedEntropy struct{ b byte }

func (f fixedEntropy) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = f.b
	}
	return len(p), nil
}

type failingEntropy struct{ after int }

func (f *failingEntropy) Read(p []byte) (int, error) {
	if f.after > 0 {
		f.after--
		return rand.Read(p)
	}
	return 0, errors.New("entropy gone")
}

func TestHMACDRBGInstanceAlwaysDiffers(t *testing.T) {
	// Even with identical entropy the process counter in the personalization
	// string keeps two instances apart.
	a, err := newHMACDRBG(fixedEntropy{7})
	if err != nil {
		t.Fatal(err)
	}
	b, err := newHMACDRBG(fixedEntropy{7})
	if err != nil {
		t.Fatal(err)
	}
	x, y := make([]byte, 1000), make([]byte, 1000)
	if _, err := a.Read(x); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Read(y); err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(x, y) {
		t.Fatal("two instances produced the same output")
	}
}

func TestHMACDRBGInstantiateFailure(t *testing.T) {
	if _, err := newHMACDRBG(&failingEntropy{}); !errors.Is(err, ErrEntropy) {
		t.Fatalf("want ErrEntropy, got %v", err)
	}
}

func TestHMACDRBGReseedFailureKeepsStateAndErrors(t *testing.T) {
	src := &failingEntropy{after: 1}
	d, err := newHMACDRBG(src)
	if err != nil {
		t.Fatal(err)
	}
	before := struct{ k, v [32]byte }{d.k, d.v}
	err = d.Reseed(nil)
	if !errors.Is(err, ErrEntropy) {
		t.Fatalf("want ErrEntropy, got %v", err)
	}
	if before.k != d.k || before.v != d.v {
		t.Fatal("failed reseed changed the state")
	}
}

func TestHMACDRBGReseedChangesOutput(t *testing.T) {
	// Two generators from the same start state: one reseeds, one does not.
	mk := func() *hmacDRBG {
		d := &hmacDRBG{entropy: rand.Reader}
		d.instantiate(bytes.Repeat([]byte{1}, 32), bytes.Repeat([]byte{2}, 16), nil)
		return d
	}
	a, b := mk(), mk()
	if err := b.Reseed(nil); err != nil {
		t.Fatal(err)
	}
	x, y := make([]byte, 64), make([]byte, 64)
	_ = a.Generate(x, nil)
	_ = b.Generate(y, nil)
	if bytes.Equal(x, y) {
		t.Fatal("reseed did not change the output")
	}
}

func TestHMACDRBGLimits(t *testing.T) {
	d, err := newHMACDRBG(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Generate(make([]byte, drbgMaxRequest+1), nil); err == nil {
		t.Fatal("oversize request accepted")
	}
	if err := d.Generate(make([]byte, drbgMaxRequest), nil); err != nil {
		t.Fatalf("max size request refused: %v", err)
	}
	// Read splits a large request into several generate calls.
	big := make([]byte, 3*drbgMaxRequest+5)
	n := d.counter
	if _, err := d.Read(big); err != nil {
		t.Fatal(err)
	}
	if d.counter-n != 4 {
		t.Fatalf("want 4 generate calls, got %d", d.counter-n)
	}
	// The reseed interval is enforced, and a reseed clears it.
	d.counter = drbgReseedInterval + 1
	if err := d.Generate(make([]byte, 8), nil); !errors.Is(err, ErrReseedRequired) {
		t.Fatalf("want ErrReseedRequired, got %v", err)
	}
	p := bytes.Repeat([]byte{9}, 8)
	if n, err := d.Read(p); !errors.Is(err, ErrReseedRequired) || n != 0 {
		t.Fatalf("Read past the interval: n=%d err=%v", n, err)
	}
	if err := d.Reseed(nil); err != nil {
		t.Fatal(err)
	}
	if err := d.Generate(make([]byte, 8), nil); err != nil {
		t.Fatal(err)
	}
}

func TestHMACDRBGIsASource(t *testing.T) {
	d, err := newHMACDRBG(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var _ Source = d
	if _, err := uniform(io.Reader(d), 52); err != nil {
		t.Fatal(err)
	}
}

func TestHMACDRBGConcurrent(t *testing.T) {
	d, err := newHMACDRBG(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			buf := make([]byte, 100)
			for range 50 {
				if err := d.Reseed(nil); err != nil {
					t.Error(err)
					return
				}
				if _, err := d.Read(buf); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}
