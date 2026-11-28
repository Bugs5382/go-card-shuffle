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
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"sync/atomic"
)

// This file is the generator behind ModeGLI19: an HMAC_DRBG with SHA-256 as
// defined in NIST SP 800-90A Rev. 1, section 10.1.2, written on the standard
// library only.
//
// The GLI-19 chapter on random number generators asks for a cryptographically
// strong generator, a state that is refreshed from outside entropy, and a
// start state that is never the same twice. It names no algorithm. Choosing a
// standardised DRBG, and testing it against the published NIST vectors, goes
// beyond GLI-19 and is labelled so in the docs.
//
// Reseed policy: ModeGLI19 reseeds from fresh operating system entropy
// (crypto/rand) before every shuffle. A request that would pass the reseed
// interval of 2^48 is refused until a reseed happens. If the entropy read
// fails, the generator returns ErrEntropy, produces no output and keeps its
// old state; there is no fallback source.

const (
	// drbgSecurityStrength is the strength in bytes (256 bits) of HMAC_DRBG
	// with SHA-256.
	drbgSecurityStrength = 32
	// drbgReseedEntropy is the number of fresh entropy bytes drawn at every
	// reseed. SP 800-90A needs at least the security strength; the extra
	// half block is margin.
	drbgReseedEntropy = 48
	// drbgNonceLen is the instantiate nonce: half the security strength.
	drbgNonceLen = 16
	// drbgReseedInterval is the largest number of generate calls between
	// reseeds (Table 2 of SP 800-90A).
	drbgReseedInterval = 1 << 48
	// drbgMaxRequest is the most bytes one generate call may return (2^19
	// bits).
	drbgMaxRequest = 1 << 16
)

// ErrReseedRequired means the generator reached its reseed interval. The
// caller must reseed before asking for more output.
var ErrReseedRequired = errors.New("shuffle: drbg reseed required")

// instanceCounter makes every generator in this process carry a different
// personalization string, even if two instances somehow drew equal entropy.
var instanceCounter atomic.Uint64

// hmacDRBG is the generator state. It is unexported and has no accessor for
// the key or the value, so nothing outside this package can read or set it.
type hmacDRBG struct {
	mu      sync.Mutex
	k, v    [sha256.Size]byte
	counter uint64
	entropy io.Reader // fresh entropy at instantiate and reseed
}

// newHMACDRBG instantiates a generator from entropy, which is crypto/rand in
// production. The nonce and a personalization string (a process wide counter
// and fresh random bytes) are drawn from the same source.
func newHMACDRBG(entropy io.Reader) (*hmacDRBG, error) {
	buf := make([]byte, drbgSecurityStrength+drbgNonceLen+16)
	defer wipe(buf)
	if _, err := io.ReadFull(entropy, buf); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	pers := make([]byte, 8+16)
	defer wipe(pers)
	binary.BigEndian.PutUint64(pers, instanceCounter.Add(1))
	copy(pers[8:], buf[drbgSecurityStrength+drbgNonceLen:])
	d := &hmacDRBG{entropy: entropy}
	d.instantiate(buf[:drbgSecurityStrength], buf[drbgSecurityStrength:drbgSecurityStrength+drbgNonceLen], pers)
	return d, nil
}

// instantiate is HMAC_DRBG_Instantiate_algorithm (10.1.2.3): K is all zero
// bytes, V is all 0x01 bytes, then one update with entropy, nonce and
// personalization string.
func (d *hmacDRBG) instantiate(entropy, nonce, pers []byte) {
	d.k = [sha256.Size]byte{}
	for i := range d.v {
		d.v[i] = 0x01
	}
	d.update(entropy, nonce, pers)
	d.counter = 1
}

// update is HMAC_DRBG_Update (10.1.2.2). With no provided data only the
// first round runs, as the standard says.
func (d *hmacDRBG) update(provided ...[]byte) {
	total := 0
	for _, p := range provided {
		total += len(p)
	}
	d.round(0x00, provided)
	if total == 0 {
		return
	}
	d.round(0x01, provided)
}

func (d *hmacDRBG) round(tag byte, provided [][]byte) {
	m := hmac.New(sha256.New, d.k[:])
	m.Write(d.v[:])
	m.Write([]byte{tag})
	for _, p := range provided {
		m.Write(p)
	}
	m.Sum(d.k[:0])
	m = hmac.New(sha256.New, d.k[:])
	m.Write(d.v[:])
	m.Sum(d.v[:0])
}

// reseedWith is HMAC_DRBG_Reseed_algorithm (10.1.2.4).
func (d *hmacDRBG) reseedWith(entropy, additional []byte) {
	d.update(entropy, additional)
	d.counter = 1
}

// Reseed mixes fresh entropy into the state. The state changes only if the
// entropy read succeeds; otherwise the error wraps ErrEntropy and the old
// state is kept.
func (d *hmacDRBG) Reseed(additional []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.reseedLocked(additional)
}

func (d *hmacDRBG) reseedLocked(additional []byte) error {
	buf := make([]byte, drbgReseedEntropy)
	defer wipe(buf)
	if _, err := io.ReadFull(d.entropy, buf); err != nil {
		return fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	d.reseedWith(buf, additional)
	return nil
}

// generateLocked is HMAC_DRBG_Generate_algorithm (10.1.2.5). With additional
// input the update runs before the output and again after it.
func (d *hmacDRBG) generateLocked(out, additional []byte) error {
	if len(out) > drbgMaxRequest {
		return fmt.Errorf("shuffle: drbg request of %d bytes exceeds %d", len(out), drbgMaxRequest)
	}
	if d.counter > drbgReseedInterval {
		return ErrReseedRequired
	}
	if len(additional) > 0 {
		d.update(additional)
	}
	for n := 0; n < len(out); {
		m := hmac.New(sha256.New, d.k[:])
		m.Write(d.v[:])
		m.Sum(d.v[:0])
		n += copy(out[n:], d.v[:])
	}
	d.update(additional)
	d.counter++
	return nil
}

// Generate fills out (at most 64 KiB) and updates the state. additional may
// be nil.
func (d *hmacDRBG) Generate(out, additional []byte) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.generateLocked(out, additional)
}

// Read fills p, one generate call per 64 KiB, so the generator is a Source.
// It returns ErrReseedRequired at the reseed interval; it never reseeds
// silently.
func (d *hmacDRBG) Read(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	n := 0
	for n < len(p) {
		end := min(n+drbgMaxRequest, len(p))
		if err := d.generateLocked(p[n:end], nil); err != nil {
			wipe(p[:n])
			return 0, err
		}
		n = end
	}
	return n, nil
}

// wipe overwrites secret material before it is dropped.
func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
