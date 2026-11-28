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
	"fmt"

	shuffle "github.com/Bugs5382/go-card-shuffle"
)

// Any card type works, and the mode is one value.
func ExampleShuffle() {
	mode, err := shuffle.ModeFromString("standard")
	if err != nil {
		fmt.Println(err)
		return
	}
	s, err := shuffle.New(mode)
	if err != nil {
		fmt.Println(err)
		return
	}
	cards := []string{"ace", "king", "queen", "jack"}
	rec, err := shuffle.Shuffle(s, cards)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(len(cards), rec.Mode, rec.Source)
	// Output: 4 standard crypto/rand
}

// A reserved mode is an error until it is built, never a silent fallback.
func ExampleNew_reserved() {
	_, err := shuffle.New(shuffle.ModeGLI19)
	fmt.Println(err)
	// Output: shuffle: mode not implemented: gli19
}

// Tests replay a shuffle with the clearly named unsafe seeded shuffler.
func ExampleNewUnsafeSeeded() {
	a, _ := shuffle.Shuffle(shuffle.NewUnsafeSeeded([]byte("s")), []int{1, 2, 3})
	fmt.Println(a.Deterministic, a.Source)
	// Output: true UNSAFE-seeded
}

// A shoe of six decks with a cut card between 60 and 80 percent of the way
// through. What the game does at the cut card is the game's rule.
func ExampleNewShoe() {
	s, err := shuffle.New(shuffle.ModeStandard)
	if err != nil {
		fmt.Println(err)
		return
	}
	deck := make([]int, 52)
	for i := range deck {
		deck[i] = i
	}
	shoe, err := shuffle.NewShoe(s, deck, 6, shuffle.WithCutRange(0.6, 0.8))
	if err != nil {
		fmt.Println(err)
		return
	}
	for !shoe.CutReached() {
		if _, err := shoe.Draw(); err != nil {
			fmt.Println(err)
			return
		}
	}
	fmt.Println("cut card reached, cards left:", shoe.Remaining() > 0)
	// Output: cut card reached, cards left: true
}
