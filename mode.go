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
	"errors"
	"fmt"
	"os"
	"strings"
)

// EnvMode is the environment variable NewFromEnv reads.
const EnvMode = "GO_CARD_SHUFFLE_MODE"

// Version names the shuffle algorithm revision. It is bumped whenever the
// way a shuffle is computed changes, and it is written to every Record.
const Version = "1"

// Mode selects the guarantees a Shuffler gives. The mode is always explicit:
// there is no default, and the zero value is invalid.
type Mode int

const (
	// ModeStandard draws from crypto/rand and shuffles with Fisher-Yates and
	// rejection sampling.
	ModeStandard Mode = iota + 1
	// ModeGLI19 is reserved for a mode built to a published gaming-lab
	// standard. It is not built yet: New returns ErrNotImplemented.
	ModeGLI19
)

// Errors returned by this package.
var (
	// ErrUnknownMode means a mode value or name is not one of the known modes.
	ErrUnknownMode = errors.New("shuffle: unknown mode")
	// ErrNotImplemented means the mode is reserved and has no implementation.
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

// New returns a Shuffler for the mode. ModeGLI19 returns ErrNotImplemented
// and an invalid mode returns ErrUnknownMode.
func New(m Mode) (Shuffler, error) {
	switch m {
	case ModeStandard:
		return &standard{src: cryptoSource{}, name: "crypto/rand"}, nil
	case ModeGLI19:
		return nil, fmt.Errorf("%w: %s", ErrNotImplemented, m)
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
