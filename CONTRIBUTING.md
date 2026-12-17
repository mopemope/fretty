# Contributing

Start a topic branch from current `origin/develop` and open a draft PR against `develop`. Keep changes focused. Include regression coverage and describe what you reviewed and what remains untested.

Use synthetic data and the Null backend. Run `make check` for offline work or `make check-audio` for Linux+cgo (includes offline tests and race checks). Neither requires playback. See [benchmarks and fixtures](docs/bench.md).

For a bug, give the source tag or commit, build target, Go and OS versions, audio backend, requested block size, steps, expected behavior and actual behavior. Redact device names and IDs, absolute paths and keys. Never attach recordings, models or private configuration.

Code is [Apache-2.0](LICENSE). External test inputs, models and IRs retain their own terms. Provide provenance and permission information before proposing any fixture. Keep third-party assets out of the tree.
