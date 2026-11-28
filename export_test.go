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
	"encoding/binary"
)

// NewUnsafeFromReader returns a ModeStandard Shuffler that draws from src
// instead of crypto/rand.
//
// FOR TESTS ONLY. Anyone who controls src controls the shuffle. Records from
// this Shuffler have Deterministic set and a Source starting with "UNSAFE".
// Production code must use New or NewFromEnv.
func NewUnsafeFromReader(src Source) Shuffler {
	return &standard{src: src, name: "UNSAFE-reader", deterministic: true}
}

// NewUnsafeSeeded returns a ModeStandard Shuffler whose output is fully
// determined by seed, so tests can replay a shuffle.
//
// FOR TESTS ONLY. The output is predictable from the seed and must never be
// used for real play. Records from this Shuffler have Deterministic set and a
// Source starting with "UNSAFE".
func NewUnsafeSeeded(seed []byte) Shuffler {
	return &standard{
		src:           &counterStream{seed: append([]byte(nil), seed...)},
		name:          "UNSAFE-seeded",
		deterministic: true,
	}
}

// counterStream is SHA-256 over seed and a block counter.
type counterStream struct {
	seed []byte
	ctr  uint64
	buf  []byte
}

func (c *counterStream) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		if len(c.buf) == 0 {
			var ctr [8]byte
			binary.BigEndian.PutUint64(ctr[:], c.ctr)
			c.ctr++
			sum := sha256.Sum256(append(append([]byte(nil), c.seed...), ctr[:]...))
			c.buf = sum[:]
		}
		k := copy(p[n:], c.buf)
		c.buf = c.buf[k:]
		n += k
	}
	return len(p), nil
}
