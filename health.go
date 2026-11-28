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
	"io"
	"sync"
)

// Entropy health tests, in the style of NIST SP 800-90B section 4.4: a
// repetition count test and an adaptive proportion test run over every byte
// the entropy source hands out. GLI-19 has no such clause for software
// generators (only for hardware ones); these tests are BEYOND GLI-19 and are
// labelled so in the docs.
//
// The source is claimed to give 8 bits of min-entropy per byte (it is the
// operating system's conditioned output). The false alarm rate is set to
// 2^-40 per test instead of 2^-20, so a healthy source does not stop a busy
// service: at 2^-20 a source could trip the repetition test about once in six
// thousand large shuffles. The tests are meant to catch a stuck or collapsed
// source, which they do at either setting.
const (
	// healthRCTCutoff is 1 + ceil(40 / 8): that many equal bytes in a row
	// is a failure.
	healthRCTCutoff = 6
	// healthAPTWindow is the window of 512 bytes the proportion test looks
	// at.
	healthAPTWindow = 512
	// healthAPTCutoff is the smallest count of the window's first byte (the
	// first byte included) whose chance, for 8 bits of entropy per byte, is
	// at most 2^-40. test: TestHealthCutoffs recomputes it.
	healthAPTCutoff = 20
)

// healthSource wraps an entropy reader and checks every byte that passes. A
// failure is latched: the source stays failed, hands out no more bytes, and
// the host must build a new shuffler.
type healthSource struct {
	mu  sync.Mutex
	src io.Reader
	err error

	// repetition count
	last byte
	run  int

	// adaptive proportion
	ref   byte
	count int
	seen  int
}

func (h *healthSource) Read(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.err != nil {
		return 0, h.err
	}
	n, err := h.src.Read(p)
	for i := range p[:n] {
		if f := h.feed(p[i]); f != nil {
			h.err = f
			wipe(p[:n])
			return 0, f
		}
	}
	return n, err
}

// failure returns the latched failure, if any.
func (h *healthSource) failure() error {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.err
}

// feed runs one byte through both tests.
func (h *healthSource) feed(b byte) error {
	// Repetition count test.
	if h.run > 0 && b == h.last {
		h.run++
		if h.run >= healthRCTCutoff {
			return &SelfTestError{Test: "entropy-health", Err: errRepetition}
		}
	} else {
		h.last, h.run = b, 1
	}
	// Adaptive proportion test.
	if h.seen == 0 {
		h.ref, h.count, h.seen = b, 1, 1
		return nil
	}
	if b == h.ref {
		h.count++
		if h.count >= healthAPTCutoff {
			return &SelfTestError{Test: "entropy-health", Err: errProportion}
		}
	}
	h.seen++
	if h.seen == healthAPTWindow {
		h.seen = 0
	}
	return nil
}
