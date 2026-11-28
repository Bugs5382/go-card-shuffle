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
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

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
