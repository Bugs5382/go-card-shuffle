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

// This file is the whole critical path: the entropy read, the unbiased
// sampler and the shuffle. Keep it small. AlgorithmHash pins its bytes, and a
// test fails when the file and the constant disagree.

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"
)

// Version names the shuffle algorithm revision. It is bumped whenever the
// way a shuffle is computed changes, and it is written to every Record.
const Version = "1"

// AlgorithmHash is the SHA-256 of core.go. A lab or host can pin it: any
// change to the critical path changes the hash and fails the tests until the
// constant and Version are updated on purpose.
const AlgorithmHash = "c0e26873b8fc507328e5b1892c072cb2b935921a87e80b23045a957f1d748d59"

// cryptoSource reads from crypto/rand, the only source production code uses.
type cryptoSource struct{}

func (cryptoSource) Read(p []byte) (int, error) { return rand.Read(p) }

// uniform returns an unbiased value in [0, n) drawn from r.
//
// It reads 64-bit words and rejects any word below 2^64 mod n. The words that
// remain form a whole number of full runs of n values, so every residue is
// equally likely and there is no modulo bias. For n = 1 no entropy is read.
func uniform(r io.Reader, n uint64) (uint64, error) {
	if n == 0 {
		return 0, errors.New("shuffle: uniform range must be positive")
	}
	if n == 1 {
		return 0, nil
	}
	reject := -n % n // 2^64 mod n, in uint64 arithmetic
	var buf [8]byte
	for {
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return 0, fmt.Errorf("%w: %v", ErrEntropy, err)
		}
		x := binary.BigEndian.Uint64(buf[:])
		if x >= reject {
			return x % n, nil
		}
	}
}

// standard is the ModeStandard Shuffler.
type standard struct {
	src           Source
	name          string
	deterministic bool
}

func (s *standard) Mode() Mode { return ModeStandard }

// Permutation runs Fisher-Yates (Durstenfeld) over the identity ordering with
// every index drawn by rejection sampling.
func (s *standard) Permutation(n int) ([]int, Record, error) {
	rec := Record{
		Mode:          ModeStandard,
		Algorithm:     "fisher-yates-durstenfeld/rejection-sampling",
		Source:        s.name,
		Version:       Version,
		AlgorithmHash: AlgorithmHash,
		Cards:         n,
		Deterministic: s.deterministic,
	}
	if n < 0 {
		return nil, rec, errors.New("shuffle: negative card count")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return nil, rec, fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	rec.ID = hex.EncodeToString(id)
	rec.Time = time.Now().UTC()
	perm := make([]int, n)
	for i := range perm {
		perm[i] = i
	}
	for i := n - 1; i > 0; i-- {
		j, err := uniform(s.src, uint64(i)+1)
		if err != nil {
			return nil, rec, err
		}
		perm[i], perm[j] = perm[j], perm[i]
	}
	return perm, rec, nil
}

// knownStream and knownOrder are a known-answer vector for Verify.
var knownStream = []byte{
	0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0,
	0xfe, 0xdc, 0xba, 0x98, 0x76, 0x54, 0x32, 0x10,
	0x0f, 0x1e, 0x2d, 0x3c, 0x4b, 0x5a, 0x69, 0x78,
	0x89, 0xab, 0xcd, 0xef, 0x01, 0x23, 0x45, 0x67,
	0x13, 0x57, 0x9b, 0xdf, 0x24, 0x68, 0xac, 0xe0,
	0xa5, 0x5a, 0x3c, 0xc3, 0x0f, 0xf0, 0x99, 0x66,
	0x71, 0x82, 0x93, 0xa4, 0xb5, 0xc6, 0xd7, 0xe8,
	0xf1, 0xe2, 0xd3, 0xc4, 0xb5, 0xa6, 0x97, 0x88,
}

var knownOrder = []int{1, 6, 3, 4, 5, 7, 2, 0}

// Verify runs the algorithm on a fixed entropy stream and compares the result
// with a known answer. A host calls it at start up and refuses to deal when it
// fails. It does not test the entropy source; it tests the shuffle code.
func Verify() error {
	s := &standard{src: bytes.NewReader(knownStream), name: "known-answer"}
	got, _, err := s.Permutation(len(knownOrder))
	if err != nil {
		return fmt.Errorf("shuffle: self test: %w", err)
	}
	if !slices.Equal(got, knownOrder) {
		return fmt.Errorf("shuffle: self test: got %v, want %v", got, knownOrder)
	}
	return nil
}
