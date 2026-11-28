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

import (
	"fmt"
	"strings"
	"testing"

	shuffle "github.com/Bugs5382/go-card-shuffle"
)

func deckArg(p []int) string {
	s := make([]string, len(p))
	for i, v := range p {
		s[i] = fmt.Sprint(v)
	}
	return strings.Join(s, ",")
}

func TestVerifyCommand(t *testing.T) {
	seed := make([]byte, 32)
	for i := range seed {
		seed[i] = byte(i)
	}
	deck, err := shuffle.RecomputePermutation(seed, []byte("alice"), 7, 0, 52)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{
		"-commitment", shuffle.CommitmentOf(seed),
		"-seed", fmt.Sprintf("%x", seed),
		"-player", "alice", "-nonce", "7", "-call", "0",
		"-deck", deckArg(deck),
	}
	if code := run(args); code != 0 {
		t.Fatalf("a correct reveal exited %d", code)
	}
	tampered := append([]string(nil), args...)
	tampered[len(tampered)-1] = deckArg(append([]int{deck[1], deck[0]}, deck[2:]...))
	if code := run(tampered); code != 1 {
		t.Fatalf("a tampered deck exited %d", code)
	}
	for name, a := range map[string][]string{
		"bad flag":       {"-nope"},
		"seed not hex":   {"-seed", "zz"},
		"deck not num":   {"-seed", fmt.Sprintf("%x", seed), "-deck", "1,x"},
		"player not hex": {"-seed", fmt.Sprintf("%x", seed), "-player-hex", "q"},
		"call too big":   {"-seed", fmt.Sprintf("%x", seed), "-call", "99999999999"},
	} {
		if code := run(a); code == 0 {
			t.Errorf("%s: exited 0", name)
		}
	}
	if code := run([]string{"-seed", fmt.Sprintf("%x", seed), "-commitment", shuffle.CommitmentOf(seed), "-player-hex", "616c696365", "-nonce", "7", "-deck", deckArg(deck)}); code != 0 {
		t.Fatalf("player-hex form exited %d", code)
	}
}
