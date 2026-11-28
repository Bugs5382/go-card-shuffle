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
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

// scripted returns the given 64-bit words as an entropy stream, then EOF.
func scripted(words ...uint64) io.Reader {
	var b bytes.Buffer
	for _, w := range words {
		_ = binary.Write(&b, binary.BigEndian, w)
	}
	return &b
}

func TestUniformRejectsBiasedZone(t *testing.T) {
	// For n = 3, 2^64 mod 3 = 1, so only the value 0 is rejected.
	got, err := uniform(scripted(0, 7), 3)
	if err != nil {
		t.Fatal(err)
	}
	if got != 7%3 {
		t.Fatalf("got %d, want the second draw reduced: %d", got, 7%3)
	}
}

func TestUniformAcceptsEdge(t *testing.T) {
	got, err := uniform(scripted(1), 3)
	if err != nil || got != 1 {
		t.Fatalf("got %d, %v", got, err)
	}
}

func TestUniformOneNeedsNoEntropy(t *testing.T) {
	got, err := uniform(scripted(), 1)
	if err != nil || got != 0 {
		t.Fatalf("got %d, %v", got, err)
	}
}

func TestUniformZeroIsAnError(t *testing.T) {
	if _, err := uniform(scripted(1), 0); err == nil {
		t.Fatal("n = 0 must be an error")
	}
}

func TestUniformEntropyFailure(t *testing.T) {
	_, err := uniform(scripted(), 52)
	if !errors.Is(err, ErrEntropy) {
		t.Fatalf("got %v, want ErrEntropy", err)
	}
	_, err = uniform(failing{}, 52)
	if !errors.Is(err, ErrEntropy) {
		t.Fatalf("got %v, want ErrEntropy", err)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, errors.New("device gone") }

func TestUniformCoversRange(t *testing.T) {
	seen := make(map[uint64]bool)
	for i := 0; i < 2000; i++ {
		v, err := uniform(cryptoSource{}, 6)
		if err != nil {
			t.Fatal(err)
		}
		if v >= 6 {
			t.Fatalf("out of range: %d", v)
		}
		seen[v] = true
	}
	if len(seen) != 6 {
		t.Fatalf("saw %d of 6 values", len(seen))
	}
}

func FuzzUniform(f *testing.F) {
	f.Add(uint64(52), []byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16})
	f.Add(uint64(1), []byte{})
	f.Add(uint64(1<<63+1), bytes.Repeat([]byte{0xff}, 64))
	f.Fuzz(func(t *testing.T, n uint64, stream []byte) {
		got, err := uniform(bytes.NewReader(stream), n)
		if n == 0 {
			if err == nil {
				t.Fatal("n = 0 must fail")
			}
			return
		}
		if err != nil {
			return // stream ran dry: a clean error, never a panic or a value
		}
		if got >= n {
			t.Fatalf("uniform(%d) = %d", n, got)
		}
	})
}
