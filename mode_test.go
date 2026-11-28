package shuffle_test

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
	"errors"
	"strings"
	"testing"

	shuffle "github.com/Bugs5382/go-card-shuffle"
)

func TestModeFromString(t *testing.T) {
	cases := []struct {
		in   string
		want shuffle.Mode
		err  error
	}{
		{"standard", shuffle.ModeStandard, nil},
		{"gli19", shuffle.ModeGLI19, nil},
		{"  Standard ", shuffle.ModeStandard, nil},
		{"GLI19", shuffle.ModeGLI19, nil},
		{"", 0, shuffle.ErrUnknownMode},
		{"fast", 0, shuffle.ErrUnknownMode},
		{"gli-19", 0, shuffle.ErrUnknownMode},
	}
	for _, c := range cases {
		got, err := shuffle.ModeFromString(c.in)
		if !errors.Is(err, c.err) {
			t.Fatalf("ModeFromString(%q) error = %v, want %v", c.in, err, c.err)
		}
		if err == nil && got != c.want {
			t.Fatalf("ModeFromString(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestModeString(t *testing.T) {
	if shuffle.ModeStandard.String() != "standard" || shuffle.ModeGLI19.String() != "gli19" {
		t.Fatal("mode names changed")
	}
	if shuffle.Mode(0).String() != "unknown" || shuffle.Mode(99).String() != "unknown" {
		t.Fatal("invalid modes must print as unknown")
	}
}

func TestNewModes(t *testing.T) {
	s, err := shuffle.New(shuffle.ModeStandard)
	if err != nil || s == nil || s.Mode() != shuffle.ModeStandard {
		t.Fatalf("New(standard) = %v, %v", s, err)
	}
	g, err := shuffle.New(shuffle.ModeGLI19)
	if err != nil || g == nil || g.Mode() != shuffle.ModeGLI19 {
		t.Fatalf("New(gli19) = %v, %v", g, err)
	}
	if _, ok := g.(shuffle.HealthChecker); !ok {
		t.Fatal("the gli19 shuffler must offer HealthChecker")
	}
	for _, m := range []shuffle.Mode{0, 99} {
		if s, err := shuffle.New(m); !errors.Is(err, shuffle.ErrUnknownMode) || s != nil {
			t.Fatalf("New(%d) = %v, %v; want ErrUnknownMode", m, s, err)
		}
	}
}

func TestNewFromEnv(t *testing.T) {
	t.Setenv(shuffle.EnvMode, "standard")
	s, err := shuffle.NewFromEnv()
	if err != nil || s.Mode() != shuffle.ModeStandard {
		t.Fatalf("standard: %v, %v", s, err)
	}

	t.Setenv(shuffle.EnvMode, "gli19")
	if g, err := shuffle.NewFromEnv(); err != nil || g.Mode() != shuffle.ModeGLI19 {
		t.Fatalf("gli19: %v, %v", g, err)
	}

	t.Setenv(shuffle.EnvMode, "banana")
	if _, err := shuffle.NewFromEnv(); !errors.Is(err, shuffle.ErrUnknownMode) {
		t.Fatalf("unknown: %v", err)
	}

	t.Setenv(shuffle.EnvMode, "")
	if _, err := shuffle.NewFromEnv(); !errors.Is(err, shuffle.ErrUnknownMode) {
		t.Fatalf("empty must be an error, never a default: %v", err)
	}
}

// ModeGLI19 through New: a real shuffle, a full record, a passing Verify.
func TestNewGLI19EndToEnd(t *testing.T) {
	s, err := shuffle.New(shuffle.ModeGLI19)
	if err != nil {
		t.Fatal(err)
	}
	cards := []int{1, 2, 3, 4, 5, 6, 7, 8}
	rec, err := shuffle.Shuffle(s, cards)
	if err != nil {
		t.Fatal(err)
	}
	if rec.Mode != shuffle.ModeGLI19 || rec.ID == "" || rec.AlgorithmHash != shuffle.GLI19AlgorithmHash ||
		rec.SelfTest != "passed" || rec.Notice != shuffle.GLI19Notice || rec.Deterministic {
		t.Fatalf("record %+v", rec)
	}
	if err := shuffle.VerifyGLI19(); err != nil {
		t.Fatal(err)
	}
	if err := s.(shuffle.HealthChecker).Healthy(); err != nil {
		t.Fatal(err)
	}
	b, err := rec.JSON()
	if err != nil || !strings.Contains(string(b), `"mode":"gli19"`) {
		t.Fatalf("json %s %v", b, err)
	}
}
