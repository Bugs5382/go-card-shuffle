// Package shuffle shuffles any list of cards with an unbiased, crypto/rand
// driven Fisher-Yates (Durstenfeld) shuffle.
//
// The caller picks a mode once, with New, ModeFromString or NewFromEnv. Mode
// Standard is the only mode built so far; mode GLI19 is reserved and returns
// ErrNotImplemented. The package is not a certified random number generator.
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
