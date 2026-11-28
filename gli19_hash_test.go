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
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func readDisk(name string) ([]byte, error) { return os.ReadFile(name) }

// TestGLI19AlgorithmHashPinsCriticalFiles fails when a critical file changes
// without the constant (and GLI19Version) being updated on purpose.
func TestGLI19AlgorithmHashPinsCriticalFiles(t *testing.T) {
	got, err := gli19Hash(readDisk)
	if err != nil {
		t.Fatal(err)
	}
	if got != GLI19AlgorithmHash {
		t.Fatalf("critical files changed: set GLI19AlgorithmHash to %q and bump GLI19Version if the algorithm changed", got)
	}
}

func TestGLI19EmbeddedSourceMatchesDisk(t *testing.T) {
	a, err := gli19Hash(readDisk)
	if err != nil {
		t.Fatal(err)
	}
	b, err := gli19Hash(gli19Source.ReadFile)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatal("embedded source differs from the files on disk")
	}
}

func TestVerifyGLI19Passes(t *testing.T) {
	if err := VerifyGLI19(); err != nil {
		t.Fatal(err)
	}
}

// One changed byte in any critical file changes the hash.
func TestGLI19HashChangesWithAnyByte(t *testing.T) {
	base, _ := gli19Hash(readDisk)
	for _, name := range gli19HashFiles {
		got, err := gli19Hash(func(n string) ([]byte, error) {
			b, err := readDisk(n)
			if err == nil && n == name {
				b = append([]byte(nil), b...)
				b[len(b)/2] ^= 1
			}
			return b, err
		})
		if err != nil {
			t.Fatal(err)
		}
		if got == base {
			t.Fatalf("hash unchanged after editing %s", name)
		}
	}
}

func TestGLI19HashMissingFile(t *testing.T) {
	if _, err := gli19Hash(func(string) ([]byte, error) { return nil, os.ErrNotExist }); err == nil {
		t.Fatal("missing file accepted")
	}
}

func TestVerifyGLI19DetectsMismatch(t *testing.T) {
	// Verify against a hash list with one file left out.
	saved := gli19HashFiles
	defer func() { gli19HashFiles = saved }()
	gli19HashFiles = saved[:len(saved)-1]
	if err := VerifyGLI19(); !errors.Is(err, ErrHashMismatch) {
		t.Fatalf("got %v", err)
	}
}

func TestVerifyGLI19DetectsBrokenKnownAnswer(t *testing.T) {
	tamperVectors(t)
	wantSelfTest(t, VerifyGLI19(), "drbg-kat")
}

func TestCutHashLineOnlyCutsTheValue(t *testing.T) {
	in := []byte("a\nconst AlgorithmHash = \"abc\"\nb")
	if got := string(cutHashLine(in)); got != "a\nconst AlgorithmHash = \"\"\nb" {
		t.Fatalf("got %q", got)
	}
	for _, odd := range []string{"no constant here", "const AlgorithmHash = \"unterminated"} {
		if string(cutHashLine([]byte(odd))) != odd {
			t.Fatalf("odd input changed: %q", odd)
		}
	}
}

func TestGLI19RecordFields(t *testing.T) {
	g := newTestGLI19(t)
	seen := map[string]bool{}
	for range 500 {
		_, rec, err := g.Permutation(52)
		if err != nil {
			t.Fatal(err)
		}
		if len(rec.ID) != 32 || seen[rec.ID] {
			t.Fatalf("bad or repeated id %q", rec.ID)
		}
		seen[rec.ID] = true
		if time.Since(rec.Time) > time.Minute || rec.Time.Location() != time.UTC {
			t.Fatalf("bad time %v", rec.Time)
		}
		if rec.Mode != ModeGLI19 || rec.Version != GLI19Version || rec.AlgorithmHash != GLI19AlgorithmHash ||
			rec.SelfTest != "passed" || rec.SelfTestTime.IsZero() || rec.Deterministic ||
			!strings.Contains(rec.Notice, "not certified") {
			t.Fatalf("bad record %+v", rec)
		}
	}
}

// The record never carries raw generator output: its id is fresh entropy.
func TestGLI19RecordIDDoesNotComeFromTheGenerator(t *testing.T) {
	src := &countingEntropy{failAt: -1}
	g, err := newGLI19(src)
	if err != nil {
		t.Fatal(err)
	}
	before := len(src.sizes)
	if _, _, err := g.Permutation(1); err != nil {
		t.Fatal(err)
	}
	got := src.sizes[before:]
	if len(got) != 2 || got[0] != drbgReseedEntropy || got[1] != 16 {
		t.Fatalf("entropy reads %v, want reseed then 16 byte id", got)
	}
}

func TestGLI19RecordIDFailure(t *testing.T) {
	// reads: 0 sample, 1 instantiate, 2 reseed, 3 record id.
	g, err := newGLI19(&countingEntropy{failAt: 3})
	if err != nil {
		t.Fatal(err)
	}
	if perm, _, err := g.Permutation(5); perm != nil || !errors.Is(err, ErrEntropy) {
		t.Fatalf("perm=%v err=%v", perm, err)
	}
}

// Golden file test of the external record format.
func TestRecordJSONGolden(t *testing.T) {
	ts := time.Date(2030, 2, 3, 4, 5, 6, 789, time.UTC)
	rec := Record{
		ID: "00112233445566778899aabbccddeeff", Time: ts, Mode: ModeGLI19,
		Algorithm: "alg", Version: "1", AlgorithmHash: "abcd", Source: "src",
		Cards: 52, SelfTest: "passed", SelfTestTime: ts, Notice: "n",
	}
	got, err := rec.JSON()
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/record_gli19.golden.json")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(want)) != string(got) {
		t.Fatalf("record format changed:\n got %s\nwant %s", got, want)
	}
	var back map[string]any
	if err := json.Unmarshal(got, &back); err != nil {
		t.Fatal(err)
	}
	// Mode 1 records leave the Mode 2 fields out.
	s, _ := New(ModeStandard)
	_, r1, _ := s.Permutation(3)
	b1, _ := r1.JSON()
	if strings.Contains(string(b1), "self_test") || !strings.Contains(string(b1), `"mode":"standard"`) {
		t.Fatalf("mode 1 record: %s", b1)
	}
}

// The seeded test API must not exist in a release build: no non-test file may
// define it.
func TestReleaseBuildHasNoTestAPI(t *testing.T) {
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		n := f.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		b, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "func NewUnsafe") {
			t.Errorf("%s defines a seeded test constructor outside a _test.go file", n)
		}
	}
}
