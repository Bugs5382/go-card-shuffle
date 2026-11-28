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
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The critical source of ModeGLI19 is embedded in the build, so a running
// program can recompute the hash that GLI19AlgorithmHash pins. This checks
// the embedded copy of the source, not the machine code: to tie a binary to
// the source, build it reproducibly (see the lab pack) and compare.
//
// Files in the hash, in this order: core.go (the sampler and the shuffle
// code, with its own AlgorithmHash line cut out, as the Mode 1 test does),
// drbg.go, gli19.go, health.go, selftest.go and this file. The constants live
// in gli19_const.go, which is not hashed because it holds the hash.
//
//go:embed core.go drbg.go gli19.go health.go selftest.go gli19_hash.go
var gli19Source embed.FS

var gli19HashFiles = []string{"core.go", "drbg.go", "gli19.go", "health.go", "selftest.go", "gli19_hash.go"}

// ErrHashMismatch means the critical source does not match GLI19AlgorithmHash.
var ErrHashMismatch = errors.New("shuffle: critical source does not match the pinned algorithm hash")

// gli19Hash computes the hash over files read with read. Each file adds its
// name, a zero byte, its length in decimal, a zero byte and its bytes.
func gli19Hash(read func(name string) ([]byte, error)) (string, error) {
	h := sha256.New()
	for _, name := range gli19HashFiles {
		b, err := read(name)
		if err != nil {
			return "", err
		}
		if name == "core.go" {
			b = cutHashLine(b)
		}
		h.Write([]byte(name))
		h.Write([]byte{0})
		h.Write([]byte(strconv.Itoa(len(b))))
		h.Write([]byte{0})
		h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// cutHashLine removes the value of the AlgorithmHash constant, which cannot
// contain its own hash.
func cutHashLine(b []byte) []byte {
	const key = "const AlgorithmHash = \""
	s := string(b)
	i := strings.Index(s, key)
	if i < 0 {
		return b
	}
	j := i + len(key)
	k := strings.Index(s[j:], "\"")
	if k < 0 {
		return b
	}
	return []byte(s[:j] + s[j+k:])
}

// VerifyGLI19 checks that the embedded critical source matches
// GLI19AlgorithmHash and runs the known-answer self tests (the DRBG vectors
// and the shuffle vector). A host runs it at start up and at least every 24
// hours, and refuses ModeGLI19 when it fails. The hash check is the
// authenticity check GLI-19 asks for in its chapter on system software; the
// known-answer tests go beyond GLI-19.
func VerifyGLI19() error {
	got, err := gli19Hash(gli19Source.ReadFile)
	if err != nil {
		return fmt.Errorf("shuffle: verify: %w", err)
	}
	if got != GLI19AlgorithmHash {
		return fmt.Errorf("%w: have %s", ErrHashMismatch, got)
	}
	if err := drbgKAT(selfTestVectors); err != nil {
		return err
	}
	if err := Verify(); err != nil {
		return &SelfTestError{Test: "shuffle-kat", Err: err}
	}
	return nil
}
