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
	"time"
)

// recordJSON is the stable external form of a Record. Field names and order
// do not change within a major version; new fields are only added at the end.
type recordJSON struct {
	ID            string `json:"id"`
	Time          string `json:"time"`
	Mode          string `json:"mode"`
	Algorithm     string `json:"algorithm"`
	Version       string `json:"version"`
	AlgorithmHash string `json:"algorithm_hash"`
	Source        string `json:"source"`
	Cards         int    `json:"cards"`
	Deterministic bool   `json:"deterministic"`
	SelfTest      string `json:"self_test,omitempty"`
	SelfTestTime  string `json:"self_test_time,omitempty"`
	Notice        string `json:"notice,omitempty"`
}

// JSON returns the record in its stable JSON form, times in UTC (RFC 3339
// with nanoseconds). A host stores it with its game record; the record names
// the mode, the algorithm version and hash, the time and the self test
// status of the shuffle.
func (r Record) JSON() ([]byte, error) {
	out := recordJSON{
		ID:            r.ID,
		Time:          stamp(r.Time),
		Mode:          r.Mode.String(),
		Algorithm:     r.Algorithm,
		Version:       r.Version,
		AlgorithmHash: r.AlgorithmHash,
		Source:        r.Source,
		Cards:         r.Cards,
		Deterministic: r.Deterministic,
		SelfTest:      r.SelfTest,
		SelfTestTime:  stamp(r.SelfTestTime),
		Notice:        r.Notice,
	}
	return json.Marshal(out)
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}
