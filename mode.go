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
	"errors"
	"fmt"
	"os"
	"strings"
)

// EnvMode is the environment variable NewFromEnv reads.
const EnvMode = "GO_CARD_SHUFFLE_MODE"

// Mode selects the guarantees a Shuffler gives. The mode is always explicit:
// there is no default, and the zero value is invalid.
type Mode int

const (
	// ModeStandard draws from crypto/rand and shuffles with Fisher-Yates and
	// rejection sampling.
	ModeStandard Mode = iota + 1
	// ModeGLI19 is built to GLI-19 Chapter 3 (random number generators):
	// an HMAC-DRBG reseeded from crypto/rand before every shuffle,
	// unbiased scaling, self tests that stop the shuffler on failure, and a
	// record per shuffle. It is built TO the standard and is NOT certified.
	// See docs/modes.md.
	ModeGLI19
)

// Errors returned by this package.
var (
	// ErrUnknownMode means a mode value or name is not one of the known modes.
	ErrUnknownMode = errors.New("shuffle: unknown mode")
	// ErrNotImplemented means the mode is reserved and has no implementation.
	// No mode returns it today; it is kept so callers that test for it keep
	// compiling.
	ErrNotImplemented = errors.New("shuffle: mode not implemented")
	// ErrEntropy means the random source failed. The shuffle stops and the
	// cards are left as they were; there is no fallback source.
	ErrEntropy = errors.New("shuffle: entropy source failed")
)

// String returns the lower case name of the mode, or "unknown".
func (m Mode) String() string {
	switch m {
	case ModeStandard:
		return "standard"
	case ModeGLI19:
		return "gli19"
	default:
		return "unknown"
	}
}

// ModeFromString parses "standard" or "gli19" (case and surrounding space
// are ignored). Anything else, including the empty string, is ErrUnknownMode.
func ModeFromString(s string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "standard":
		return ModeStandard, nil
	case "gli19":
		return ModeGLI19, nil
	default:
		return 0, fmt.Errorf("%w: %q", ErrUnknownMode, s)
	}
}

// New returns a Shuffler for the mode. An invalid mode returns ErrUnknownMode.
// ModeGLI19 runs its start-up self tests first and returns a *SelfTestError
// (matching ErrSelfTest) if one fails.
func New(m Mode) (Shuffler, error) {
	switch m {
	case ModeStandard:
		return &standard{src: cryptoSource{}, name: "crypto/rand"}, nil
	case ModeGLI19:
		g, err := newGLI19(rand.Reader)
		if err != nil {
			return nil, err
		}
		return g, nil
	default:
		return nil, fmt.Errorf("%w: %d", ErrUnknownMode, int(m))
	}
}

// NewFromEnv reads the mode from GO_CARD_SHUFFLE_MODE, so a host can switch
// mode by changing one setting. An unset, empty or unknown value is an error,
// never a silent default.
func NewFromEnv() (Shuffler, error) {
	m, err := ModeFromString(os.Getenv(EnvMode))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", EnvMode, err)
	}
	return New(m)
}
