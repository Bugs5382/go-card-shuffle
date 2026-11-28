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
	"io"
	"sync"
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
	entropy io.Reader
}

// newGLI19 builds the shuffler on entropy, which is crypto/rand in
// production. It is called only by New and by tests.
func newGLI19(entropy io.Reader) (*gli19, error) {
	d, err := newHMACDRBG(entropy)
	if err != nil {
		return nil, err
	}
	return &gli19{drbg: d, entropy: entropy}, nil
}

func (g *gli19) Mode() Mode { return ModeGLI19 }

// Permutation reseeds the generator from fresh entropy and then runs
// Fisher-Yates (Durstenfeld) over the identity ordering. On any error (for
// example ErrEntropy) it returns no ordering.
func (g *gli19) Permutation(n int) ([]int, Record, error) {
	rec := Record{
		Mode:      ModeGLI19,
		Algorithm: "fisher-yates-durstenfeld/rejection-sampling/hmac-drbg-sha256",
		Source:    "crypto/rand+hmac-drbg-sha256",
		Version:   Version,
		Cards:     n,
	}
	if n < 0 {
		return nil, rec, errors.New("shuffle: negative card count")
	}
	g.mu.Lock()
	defer g.mu.Unlock()

	// Reseed before every shuffle; a failed read stops the shuffle.
	if err := g.drbg.Reseed(nil); err != nil {
		return nil, rec, err
	}
	draw := &gli19Draw{drbg: g.drbg, entropy: g.entropy}
	defer draw.wipe()

	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(draw, uint64(i)+1)
		if err != nil {
			return nil, rec, err
		}
		perm[i], perm[j] = perm[j], perm[i]
	}
	return perm, rec, nil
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
