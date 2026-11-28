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

// GLI19Version names the ModeGLI19 algorithm revision. Bump it on purpose
// whenever the critical files change, together with GLI19AlgorithmHash. It is
// written to every ModeGLI19 Record.
const GLI19Version = "1"

// GLI19AlgorithmHash is the SHA-256 over the critical source files of
// ModeGLI19 (see gli19_hash.go for the list and the method). A lab or host
// can pin it. Any change to those files changes the hash and fails the tests
// until this constant and GLI19Version are updated on purpose.
const GLI19AlgorithmHash = "1577c9affbccd48866ea015d31f2eba07cd30050a09df89eebb85c0f875ce9e8"

// GLI19Notice is written to every ModeGLI19 Record.
const GLI19Notice = "Built to GLI-19 Chapter 3; not certified. Certification is a lab and regulator process on a specific build and host. The package is generic and makes no gambling claim."
