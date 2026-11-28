package main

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

// Command verify recomputes a deck from a revealed server seed and checks it
// against the commitment published before the hand. It uses only the public
// API, so it shows what any third party can do.
//
//	go run ./examples/verify \
//	  -commitment <hex> -seed <hex> -player "text" -nonce 1 -call 0 \
//	  -deck 3,0,2,1,...
//
// It prints OK and exits 0 when the seed matches the commitment and the deck
// is the one the seed produces, and exits 1 with the reason otherwise.

import (
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	shuffle "github.com/Bugs5382/go-card-shuffle"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	commitment := fs.String("commitment", "", "published commitment, hex")
	seedHex := fs.String("seed", "", "revealed server seed, hex (32 bytes)")
	player := fs.String("player", "", "player seed as text (may be empty)")
	playerHex := fs.String("player-hex", "", "player seed as hex, instead of -player")
	nonce := fs.Uint64("nonce", 0, "nonce")
	call := fs.Uint64("call", 0, "call index within the round (0 for the first shuffle)")
	deck := fs.String("deck", "", "dealt order as comma separated card numbers, 0-based")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	seed, err := hex.DecodeString(*seedHex)
	if err != nil {
		return fail("seed is not hex: %v", err)
	}
	playerSeed := []byte(*player)
	if *playerHex != "" {
		if playerSeed, err = hex.DecodeString(*playerHex); err != nil {
			return fail("player-hex is not hex: %v", err)
		}
	}
	if *call > uint64(^uint32(0)) {
		return fail("call index is too large")
	}
	var cards []int
	if *deck != "" {
		for _, f := range strings.Split(*deck, ",") {
			v, err := strconv.Atoi(strings.TrimSpace(f))
			if err != nil {
				return fail("deck entry %q is not a number", f)
			}
			cards = append(cards, v)
		}
	}
	if err := shuffle.VerifyReveal(*commitment, seed, playerSeed, *nonce, uint32(*call), cards); err != nil {
		return fail("%v", err)
	}
	fmt.Println("OK")
	return 0
}

func fail(format string, a ...any) int {
	fmt.Fprintf(os.Stderr, "FAIL: "+format+"\n", a...)
	return 1
}
