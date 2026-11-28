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
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

// Self tests for ModeGLI19. GLI-19 has no self test clause for software
// generators: everything in this file is BEYOND GLI-19, added so that a
// broken generator or a dead entropy source stops the shuffler instead of
// dealing cards. The tests run when a shuffler is built, again every
// gli19SelfTestInterval or gli19SelfTestShuffles (whichever comes first),
// and on demand through SelfTest. A failure latches: ModeGLI19 refuses to
// shuffle (typed SelfTestError, nothing dealt) until the host builds a new
// shuffler.

var (
	// ErrSelfTest matches every SelfTestError with errors.Is.
	ErrSelfTest = errors.New("shuffle: self test failed")

	errRepetition = errors.New("repetition count test failed: a byte repeated too often in a row")
	errProportion = errors.New("adaptive proportion test failed: a byte value was too frequent in a window")
)

// SelfTestError says which self test failed. Test is one of "drbg-kat",
// "shuffle-kat" or "entropy-health".
type SelfTestError struct {
	Test string
	Err  error
}

func (e *SelfTestError) Error() string {
	return fmt.Sprintf("shuffle: self test %q failed: %v", e.Test, e.Err)
}

func (e *SelfTestError) Unwrap() error { return e.Err }

// Is makes errors.Is(err, ErrSelfTest) true.
func (e *SelfTestError) Is(target error) bool { return target == ErrSelfTest }

// HealthChecker is implemented by the ModeGLI19 Shuffler (check with a type
// assertion). A host maps a non-nil result to "game disabled".
type HealthChecker interface {
	// Healthy returns the latched failure, or nil. It runs no test.
	Healthy() error
	// SelfTest runs the self tests now. A failure latches.
	SelfTest() error
}

// drbgVector is one NIST CAVP HMAC_DRBG (SHA-256) known answer, the same
// shape as testdata/hmac_drbg_sha256_kat.txt.
type drbgVector struct {
	reseed        bool
	entropy       string
	nonce         string
	pers          string
	reseedEntropy string
	reseedAdd     string
	add1, add2    string
	want          string
}

var selfTestVectors = []drbgVector{
	{
		reseed:  false,
		entropy: "5d3286bc53a258a53ba781e2c4dcd79a790e43bbe0e89fb3eed39086be34174b", nonce: "c5422294b7318952ace7055ab7570abf", pers: "2dba094d008e150d51c4135bb2f03dcde9cbf3468a12908a1b025c120c985b9d",
		reseedEntropy: "", reseedAdd: "",
		add1: "793a7ef8f6f0482beac542bb785c10f8b7b406a4de92667ab168ecc2cf7573c6", add2: "2238cdb4e23d629fe0c2a83dd8d5144ce1a6229ef41dabe2a99ff722e510b530",
		want: "d04678198ae7e1aeb435b45291458ffde0891560748b43330eaf866b5a6385e74c6fa5a5a44bdb284d436e98d244018d6acedcdfa2e9f499d8089e4db86ae89a6ab2d19cb705e2f048f97fb597f04106a1fa6a1416ad3d859118e079a0c319eb95686f4cbcce3b5101c7a0b010ef029c4ef6d06cdfac97efb9773891688c37cf",
	},
	{
		reseed:  true,
		entropy: "cdb0d9117cc6dbc9ef9dcb06a97579841d72dc18b2d46a1cb61e314012bdf416", nonce: "d0c0d01d156016d0eb6b7e9c7c3c8da8", pers: "6f0fb9eab3f9ea7ab0a719bfa879bf0aaed683307fda0c6d73ce018b6e34faaa",
		reseedEntropy: "8ec6f7d5a8e2e88f43986f70b86e050d07c84b931bcf18e601c5a3eee3064c82", reseedAdd: "1ab4ca9014fa98a55938316de8ba5a68c629b0741bdd058c4d70c91cda5099b3",
		add1: "16e2d0721b58d839a122852abd3bf2c942a31c84d82fca74211871880d7162ff", add2: "53686f042a7b087d5d2eca0d2a96de131f275ed7151189f7ca52deaa78b79fb2",
		want: "dda04a2ca7b8147af1548f5d086591ca4fd951a345ce52b3cd49d47e84aa31a183e31fbc42a1ff1d95afec7143c8008c97bc2a9c091df0a763848391f68cb4a366ad89857ac725a53b303ddea767be8dc5f605b1b95f6d24c9f06be65a973a089320b3cc42569dcfd4b92b62a993785b0301b3fc452445656fce22664827b88f",
	},
}

// drbgKAT instantiates the generator on each vector and compares its output.
func drbgKAT(vectors []drbgVector) error {
	dec := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			panic("shuffle: bad self test vector: " + err.Error())
		}
		return b
	}
	for i, v := range vectors {
		d := &hmacDRBG{}
		d.instantiate(dec(v.entropy), dec(v.nonce), dec(v.pers))
		if v.reseed {
			d.reseedWith(dec(v.reseedEntropy), dec(v.reseedAdd))
		}
		want := dec(v.want)
		got := make([]byte, len(want))
		if err := d.Generate(got, dec(v.add1)); err != nil {
			return &SelfTestError{Test: "drbg-kat", Err: err}
		}
		if err := d.Generate(got, dec(v.add2)); err != nil {
			return &SelfTestError{Test: "drbg-kat", Err: err}
		}
		if !bytes.Equal(got, want) {
			return &SelfTestError{Test: "drbg-kat", Err: fmt.Errorf("vector %d: output differs from the known answer", i)}
		}
	}
	return nil
}

// healthSampleBytes is the sample drawn from the entropy source by a self
// test: two proportion windows.
const healthSampleBytes = 2 * healthAPTWindow

// healthSample draws a sample through the health tests.
func healthSample(src io.Reader) error {
	buf := make([]byte, healthSampleBytes)
	defer wipe(buf)
	if _, err := io.ReadFull(src, buf); err != nil {
		var st *SelfTestError
		if errors.As(err, &st) {
			return st
		}
		return fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	return nil
}
