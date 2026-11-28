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
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"
)

// This file is the ModeGLI19 shuffle path.
//
// What it does, in the terms of GLI-19 Chapter 3 (the standard names no
// algorithm; the DRBG is a choice of this package, see drbg.go):
//
//   - Strong generator: HMAC_DRBG with SHA-256 (SP 800-90A).
//   - Fresh outside entropy: the generator is reseeded from crypto/rand
//     before every shuffle, and fresh entropy is also mixed in as additional
//     input for every gli19ChunkSize bytes drawn inside a shuffle.
//   - Unbiased scaling: every index is drawn by rejection sampling (uniform
//     in sampler.go); no modulo on a raw word.
//   - Unbiased shuffle: Fisher-Yates (Durstenfeld) over the whole deck.
//   - Independence: nothing from an earlier shuffle is kept or reused, and
//     the only dependency between draws is the without-replacement structure
//     of the shuffle itself.
//   - Fresh shuffle every call: the package never reshuffles by itself, never
//     returns a card to the deck and keeps no stored values; the random bytes
//     of one shuffle are wiped when it ends. Anything a host stores about a
//     deck order must be encrypted by the host.
//   - Reach: see docs/gli19-reach.md.

// gli19ChunkSize is how many generator bytes are drawn between two mixes of
// fresh entropy. Each chunk is 1024 bits and brings 256 bits of fresh
// entropy, which is 16 bits per 64-bit draw, enough for any index range up to
// 65,536 (the largest shoe this package is meant for is far smaller).
const (
	gli19ChunkSize = 128
	gli19Refresh   = 32
)

// gli19 is the ModeGLI19 Shuffler. It is unexported: New builds it once the
// mode is switched on, so no caller can inject a generator or an entropy
// source.
type gli19 struct {
	mu      sync.Mutex
	drbg    *hmacDRBG
	entropy io.Reader     // the entropy source seen through the health tests
	health  *healthSource // the same source's health state
	failed  error         // latched self test failure

	// self test schedule (beyond GLI-19)
	now      func() time.Time
	interval time.Duration
	every    int
	nextAt   time.Time
	sinceRun int
	lastTest time.Time // when the last self test run finished
}

// Self test schedule, labelled beyond GLI-19: tests run at start, then every
// hour or every 10,000 shuffles, whichever comes first.
const (
	gli19SelfTestInterval = time.Hour
	gli19SelfTestShuffles = 10000
)

// newGLI19 builds the shuffler on entropy, which is crypto/rand in
// production. It is called only by New and by tests.
//
// The start-up self tests run first. If one fails, the error is a
// *SelfTestError and no shuffler is returned.
func newGLI19(entropy io.Reader) (*gli19, error) {
	hs := &healthSource{src: entropy}
	g := &gli19{
		entropy:  hs,
		health:   hs,
		now:      time.Now,
		interval: gli19SelfTestInterval,
		every:    gli19SelfTestShuffles,
	}
	if err := g.runSelfTests(); err != nil {
		slog.Error("gli19 start-up self test failed", "error", err)
		return nil, err
	}
	d, err := newHMACDRBG(g.entropy)
	if err != nil {
		return nil, g.classify(err)
	}
	g.drbg = d
	slog.Debug("gli19 shuffler started", "self_test_interval", g.interval, "self_test_shuffles", g.every)
	return g, nil
}

// runSelfTests runs every self test and sets the next due time. The clock
// read is for the schedule only; it is never part of seeding.
func (g *gli19) runSelfTests() error {
	err := drbgKAT(selfTestVectors)
	if err == nil {
		if verr := Verify(); verr != nil {
			err = &SelfTestError{Test: "shuffle-kat", Err: verr}
		}
	}
	if err == nil {
		err = healthSample(g.entropy)
	}
	g.nextAt = g.now().Add(g.interval)
	g.sinceRun = 0
	if err == nil {
		g.lastTest = g.now().UTC()
		slog.Debug("gli19 self tests passed")
	}
	return err
}

// classify returns the latched health failure when the entropy health tests
// caused err, and err itself otherwise. Wrapping with %v elsewhere drops the
// type, so the health state is the source of truth.
func (g *gli19) classify(err error) error {
	if f := g.health.failure(); f != nil {
		return f
	}
	return err
}

// fail latches a self test failure.
func (g *gli19) fail(err error) error {
	g.failed = err
	slog.Error("gli19 disabled by a failed self test", "error", err)
	return err
}

// Healthy returns the latched failure, or nil.
func (g *gli19) Healthy() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.failed != nil {
		return g.failed
	}
	return g.health.failure()
}

// SelfTest runs the self tests now. A failure latches and disables the
// shuffler.
func (g *gli19) SelfTest() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.failed != nil {
		return g.failed
	}
	if err := g.runSelfTests(); err != nil {
		return g.fail(err)
	}
	return nil
}

func (g *gli19) Mode() Mode { return ModeGLI19 }

// Permutation reseeds the generator from fresh entropy and then runs
// Fisher-Yates (Durstenfeld) over the identity ordering. On any error (for
// example ErrEntropy) it returns no ordering.
func (g *gli19) Permutation(n int) ([]int, Record, error) {
	rec := Record{
		Mode:          ModeGLI19,
		Algorithm:     "fisher-yates-durstenfeld/rejection-sampling/hmac-drbg-sha256",
		Source:        "crypto/rand+hmac-drbg-sha256",
		Version:       GLI19Version,
		AlgorithmHash: GLI19AlgorithmHash,
		Cards:         n,
		Notice:        GLI19Notice,
	}
	if n < 0 {
		return nil, rec, errors.New("shuffle: negative card count")
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.failed != nil {
		return nil, rec, g.failed
	}
	// Scheduled self tests (beyond GLI-19).
	g.sinceRun++
	if g.sinceRun > g.every || !g.now().Before(g.nextAt) {
		slog.Debug("gli19 scheduled self tests due")
		if err := g.runSelfTests(); err != nil {
			return nil, rec, g.fail(err)
		}
		g.sinceRun = 1
	}

	// Reseed before every shuffle; a failed read stops the shuffle.
	if err := g.drbg.Reseed(nil); err != nil {
		return nil, rec, g.failOrErr(err)
	}
	draw := &gli19Draw{drbg: g.drbg, entropy: g.entropy}
	defer draw.wipe()

	// The record id is fresh entropy of its own: raw generator output is
	// never written to a record.
	id := make([]byte, 16)
	if _, err := io.ReadFull(g.entropy, id); err != nil {
		return nil, rec, g.failOrErr(fmt.Errorf("%w: %v", ErrEntropy, err))
	}
	rec.ID = hex.EncodeToString(id)
	rec.Time = g.now().UTC()
	rec.SelfTest = "passed"
	rec.SelfTestTime = g.lastTest

	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(draw, uint64(i)+1)
		if err != nil {
			return nil, rec, g.failOrErr(err)
		}
		perm[i], perm[j] = perm[j], perm[i]
	}
	return perm, rec, nil
}

// failOrErr latches a health failure hidden inside err and returns it;
// other errors pass through unchanged.
func (g *gli19) failOrErr(err error) error {
	if f := g.health.failure(); f != nil {
		return g.fail(f)
	}
	slog.Warn("gli19 shuffle failed", "error", err)
	return err
}

// gli19Draw hands out generator bytes for one shuffle. Every refill mixes
// fresh entropy in as additional input. Its buffer is wiped when the shuffle
// ends.
type gli19Draw struct {
	drbg    *hmacDRBG
	entropy io.Reader
	buf     [gli19ChunkSize]byte
	pos     int
	filled  bool
}

func (d *gli19Draw) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		if !d.filled || d.pos == len(d.buf) {
			if err := d.refill(); err != nil {
				return n, err
			}
		}
		k := copy(p[n:], d.buf[d.pos:])
		d.pos += k
		n += k
	}
	return len(p), nil
}

func (d *gli19Draw) refill() error {
	var add [gli19Refresh]byte
	defer wipe(add[:])
	if _, err := io.ReadFull(d.entropy, add[:]); err != nil {
		return fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	if err := d.drbg.Generate(d.buf[:], add[:]); err != nil {
		return err
	}
	d.pos = 0
	d.filled = true
	return nil
}

func (d *gli19Draw) wipe() {
	wipe(d.buf[:])
	d.pos, d.filled = 0, false
}
