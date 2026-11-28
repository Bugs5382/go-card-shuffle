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

// Commit and reveal: an optional layer on Mode 1 that lets a player check
// afterwards that the deck was fixed before they acted.
//
// # Specification (version 1)
//
// The host draws a 32 byte server seed from the entropy source and publishes
// the commitment before the hand:
//
//	commitment = lowercase hex of SHA-256(serverSeed)
//
// The player may then supply a player seed (any bytes, may be empty) and the
// host a nonce (an unsigned 64 bit counter). One shuffle is defined by the
// server seed, the player seed, the nonce, a call index (0 for the first
// shuffle of the round, 1 for the second, and so on) and the card count n.
//
// The random bytes are the concatenation of 32 byte blocks. Block k, for
// k = 0, 1, 2, ..., is:
//
//	HMAC-SHA256(key = serverSeed, message = prefix || k)
//	prefix = "go-card-shuffle/hmac-stream/v1"      (30 ASCII bytes)
//	      || uint32 big endian: length of the player seed
//	      || player seed
//	      || uint64 big endian: nonce
//	      || uint32 big endian: call index
//	      || uint64 big endian: n
//	k      = uint64 big endian
//
// The deck is Fisher-Yates (Durstenfeld) over 0..n-1, with i running from n-1
// down to 1 and j drawn in [0, i] by rejection sampling over 64 bit words
// taken from the byte stream, each word read as eight bytes, big endian. Bytes
// of one block that a word does not use carry over to the next word. A word x
// is rejected when it is below 2^64 mod (i+1), otherwise j = x mod (i+1). The
// cards at i and j are swapped. This is the same code Mode 1 uses with
// crypto/rand, so the shuffle itself is the one the statistical suite tests.
//
// Reveal publishes the server seed. Anyone recomputes the commitment and the
// deck with VerifyReveal, or with the command in examples/verify.
//
// The package refuses to use a seed after it is revealed and requires nonces
// to increase, but it cannot store the commitment, publish the reveal or keep
// the audit record: those stay with the host service (see the threat model).

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"sync"
)

// Errors returned by the commit and reveal layer.
var (
	// ErrRevealed means the seed was already revealed and may not be used.
	ErrRevealed = errors.New("shuffle: seed already revealed")
	// ErrNonceReuse means a nonce was not larger than the last one used.
	ErrNonceReuse = errors.New("shuffle: nonce must increase")
	// ErrBadSeed means a server seed does not have 32 bytes.
	ErrBadSeed = errors.New("shuffle: server seed must be 32 bytes")
	// ErrCommitmentMismatch means the seed does not match the commitment.
	ErrCommitmentMismatch = errors.New("shuffle: seed does not match the commitment")
	// ErrPermutationMismatch means the claimed deck is not the recomputed one.
	ErrPermutationMismatch = errors.New("shuffle: deck does not match the revealed seed")
)

const (
	seedSize  = 32
	streamTag = "go-card-shuffle/hmac-stream/v1"
)

// CommitmentOf returns the commitment for a server seed: the lowercase hex
// SHA-256 of the seed.
func CommitmentOf(serverSeed []byte) string {
	sum := sha256.Sum256(serverSeed)
	return hex.EncodeToString(sum[:])
}

// Commit holds one server seed. Use a seed for one stretch of play, publish
// Commitment first, and call Reveal when the stretch ends. Never reuse a seed.
// A Commit is safe for concurrent use.
type Commit struct {
	mu         sync.Mutex
	seed       [seedSize]byte
	commitment string
	revealed   bool
	used       bool
	lastNonce  uint64
}

// NewCommit draws a fresh server seed from src. A nil src means crypto/rand.
// If the entropy source fails the error wraps ErrEntropy.
func NewCommit(src Source) (*Commit, error) {
	if src == nil {
		src = cryptoSource{}
	}
	c := &Commit{}
	if _, err := io.ReadFull(src, c.seed[:]); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrEntropy, err)
	}
	c.commitment = CommitmentOf(c.seed[:])
	return c, nil
}

// Commitment is the value to publish before the hand.
func (c *Commit) Commitment() string { return c.commitment }

// Reveal returns the server seed for publication and closes the Commit: it
// can no longer start rounds or shuffle. A second call returns ErrRevealed.
func (c *Commit) Reveal() ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revealed {
		return nil, ErrRevealed
	}
	c.revealed = true
	return slices.Clone(c.seed[:]), nil
}

// Round starts a round with a player seed (may be empty) and a nonce. The
// nonce must be larger than every nonce used before on this Commit; the first
// one may be zero. The Round is a Shuffler: each Permutation call is numbered
// from zero and the verifier takes that number.
func (c *Commit) Round(playerSeed []byte, nonce uint64) (*Round, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.revealed {
		return nil, ErrRevealed
	}
	if c.used && nonce <= c.lastNonce {
		return nil, ErrNonceReuse
	}
	c.used, c.lastNonce = true, nonce
	return &Round{c: c, player: slices.Clone(playerSeed), nonce: nonce}, nil
}

// Round is one player seed and nonce under a Commit. It implements Shuffler
// in ModeStandard, so it works with Shuffle and NewShoe. It is safe for
// concurrent use.
type Round struct {
	c      *Commit
	player []byte
	nonce  uint64
	mu     sync.Mutex
	calls  uint32
}

// Mode names ModeStandard: commit and reveal is a layer on Mode 1.
func (r *Round) Mode() Mode { return ModeStandard }

// Permutation returns the next ordering of n cards for this round. Its call
// index is the number of earlier calls on the Round.
func (r *Round) Permutation(n int) ([]int, Record, error) {
	r.c.mu.Lock()
	revealed := r.c.revealed
	r.c.mu.Unlock()
	if revealed {
		return nil, Record{}, ErrRevealed
	}
	r.mu.Lock()
	call := r.calls
	r.calls++
	r.mu.Unlock()
	return permutationFrom(r.c.seed[:], r.player, r.nonce, call, n, "commit-reveal/hmac-sha256")
}

// RecomputePermutation returns the deck for the given revealed inputs. It uses
// nothing but the inputs, so a third party gets the same answer.
func RecomputePermutation(serverSeed, playerSeed []byte, nonce uint64, call uint32, n int) ([]int, error) {
	if len(serverSeed) != seedSize {
		return nil, ErrBadSeed
	}
	p, _, err := permutationFrom(serverSeed, playerSeed, nonce, call, n, "verifier")
	return p, err
}

// VerifyReveal checks a revealed server seed against the published commitment
// and checks that claimed is the deck those inputs produce. It returns nil
// when both hold, otherwise an error that wraps ErrBadSeed,
// ErrCommitmentMismatch or ErrPermutationMismatch.
func VerifyReveal(commitment string, serverSeed, playerSeed []byte, nonce uint64, call uint32, claimed []int) error {
	if len(serverSeed) != seedSize {
		return ErrBadSeed
	}
	want, err := hex.DecodeString(commitment)
	sum := sha256.Sum256(serverSeed)
	if err != nil || subtle.ConstantTimeCompare(want, sum[:]) != 1 {
		return ErrCommitmentMismatch
	}
	// The seed length and the card count are valid here, so this cannot fail.
	got, _ := RecomputePermutation(serverSeed, playerSeed, nonce, call, len(claimed))
	if !slices.Equal(got, claimed) {
		return ErrPermutationMismatch
	}
	return nil
}

func permutationFrom(seed, player []byte, nonce uint64, call uint32, n int, source string) ([]int, Record, error) {
	if n < 0 {
		return nil, Record{}, errors.New("shuffle: negative card count")
	}
	if uint64(len(player)) > math.MaxUint32 {
		return nil, Record{}, errors.New("shuffle: player seed too long")
	}
	s := &standard{src: newHMACStream(seed, player, nonce, call, uint64(n)), name: source}
	p, rec, err := s.Permutation(n)
	rec.Algorithm += "/hmac-sha256-stream"
	return p, rec, err
}

// hmacStream is the byte stream of the specification.
type hmacStream struct {
	key    []byte
	prefix []byte
	ctr    uint64
	buf    []byte
}

func newHMACStream(seed, player []byte, nonce uint64, call uint32, n uint64) *hmacStream {
	p := make([]byte, 0, len(streamTag)+4+len(player)+8+4+8)
	p = append(p, streamTag...)
	// A player seed over 4 GiB is rejected by permutationFrom, so this fits.
	p = binary.BigEndian.AppendUint32(p, uint32(len(player))) // #nosec G115 -- length checked to fit 32 bits
	p = append(p, player...)
	p = binary.BigEndian.AppendUint64(p, nonce)
	p = binary.BigEndian.AppendUint32(p, call)
	p = binary.BigEndian.AppendUint64(p, n)
	return &hmacStream{key: slices.Clone(seed), prefix: p}
}

func (h *hmacStream) Read(p []byte) (int, error) {
	for n := 0; n < len(p); {
		if len(h.buf) == 0 {
			m := hmac.New(sha256.New, h.key)
			m.Write(h.prefix)
			m.Write(binary.BigEndian.AppendUint64(nil, h.ctr))
			h.ctr++
			h.buf = m.Sum(nil)
		}
		k := copy(p[n:], h.buf)
		h.buf = h.buf[k:]
		n += k
	}
	return len(p), nil
}
