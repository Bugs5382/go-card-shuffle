# Test report template: GLI19 mode

Fill in one copy per build and host. Attach the raw output of `task stats` and `go test -race ./...`.

| Field | Value |
|---|---|
| Package version / git commit | |
| `GLI19Version` | |
| `GLI19AlgorithmHash` (and the value `VerifyGLI19()` computed) | |
| Go version and `go build` flags | |
| Host (operating system, kernel, virtualisation) | |
| Date and tester | |

## 1. Known-answer tests

| Test | Command | Result |
|---|---|---|
| HMAC-DRBG on NIST vectors | `go test -run TestHMACDRBGKnownAnswer .` | |
| Self tests | `go test -run 'TestScheduled|TestFault' .` | |
| `VerifyGLI19()` | `go test -run TestVerifyGLI19 .` | |

## 2. Statistical battery

Command: `task stats` (1,000,000 shuffles of 52 cards and 1,000,000 of 5 cards). Gate: p-value of at least
1e-6 per test. Also record the 99 percent combined verdict (0.01 divided by 7).

| Test (GLI-19 3.2.2) | p-value | Gate | 99 percent combined |
|---|---|---|---|
| Total distribution (chi-square) | | | |
| Overlaps | | | |
| Coupon collector | | | |
| Runs | | | |
| Interplay correlation | | | |
| Serial correlation | | | |
| Duplicates | | | |
| Known-bad shuffles flagged (3 of 3) | | | |

## 3. Notes and deviations

Sample sizes used if different from the above, and why.

## 4. Limits

Built to GLI-19 Chapter 3; not certified. This report describes one build on one host.
