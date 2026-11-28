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
	"encoding/hex"
	"os"
	"testing"
	"time"
)

func TestVerifyPasses(t *testing.T) {
	if err := Verify(); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyDetectsAChangedAlgorithm(t *testing.T) {
	saved := knownOrder
	defer func() { knownOrder = saved }()
	knownOrder = []int{0, 1, 2, 3, 4, 5, 6, 7}
	if Verify() == nil {
		t.Fatal("a wrong known answer must fail the self test")
	}
}

func TestVerifyEntropyShortfall(t *testing.T) {
	saved := knownStream
	defer func() { knownStream = saved }()
	knownStream = knownStream[:3]
	if Verify() == nil {
		t.Fatal("a short stream must fail the self test")
	}
}

// TestAlgorithmHashPinsCore fails when core.go changes without the constant.
func TestAlgorithmHashPinsCore(t *testing.T) {
	b, err := os.ReadFile("core.go")
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(hashable(b))
	if got := hex.EncodeToString(sum[:]); got != AlgorithmHash {
		t.Fatalf("core.go changed: set AlgorithmHash to %q and bump Version if the algorithm changed", got)
	}
}

// hashable cuts the AlgorithmHash line itself, which cannot contain its own hash.
func hashable(b []byte) []byte {
	const key = "const AlgorithmHash = \""
	s := string(b)
	i := indexOf(s, key)
	j := i + len(key)
	k := j + indexOf(s[j:], "\"")
	return []byte(s[:j] + s[k:])
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func TestRecordHasUniqueIDAndTime(t *testing.T) {
	s, err := New(ModeStandard)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i := 0; i < 100; i++ {
		_, rec, err := s.Permutation(5)
		if err != nil {
			t.Fatal(err)
		}
		if len(rec.ID) != 32 || seen[rec.ID] {
			t.Fatalf("bad or repeated ID %q", rec.ID)
		}
		seen[rec.ID] = true
		if time.Since(rec.Time) > time.Minute || rec.Time.Location() != time.UTC {
			t.Fatalf("bad time %v", rec.Time)
		}
		if rec.AlgorithmHash != AlgorithmHash || rec.Version != Version {
			t.Fatal("record must carry the pinned hash and version")
		}
	}
}
