# Contributing

## Pull requests

1. Create a topic branch from the latest `origin/develop`. Push only the topic branch and open a draft PR to `develop`. Keep changes focused, include regression coverage where relevant and describe what you reviewed and what remains untested.
2. Address review findings and wait for the GitHub Actions check `Linux / Go` to pass on the latest revision before merging. GitHub automatically deletes merged topic branches in this repository.
3. With the owner's approval, maintainers promote `develop` to `main` in a separate PR. Send fixes through a topic branch and a PR to `develop` first. Recheck CI on the updated promotion PR.

The [branch ruleset](https://github.com/mopemope/fretty.go/rules/29858486) requires a PR and `Linux / Go` for both `develop` and `main`. It blocks direct pushes, force pushes and deletion with no bypasses. Reviewer approval is optional. GitHub does not require the PR branch to be up to date with the base.

Check the destination branch’s CI after each merge. Both protected branches stay in place.

## Testing and bug reports

Use synthetic data and the Null backend. Run `make check` for offline work or `make check-audio` for Linux+cgo (includes offline tests and race checks). Neither requires playback. See [benchmarks and fixtures](docs/bench.md).

For a bug, give the source tag or commit, build target, Go and OS versions, audio backend, requested block size, steps, expected behavior and actual behavior. Redact device names and IDs, absolute paths and keys. Never attach recordings, models or private configuration.

Code is [Apache-2.0](LICENSE). External test inputs, models and IRs retain their own terms. Provide provenance and permission information before proposing any fixture. Keep third-party assets out of the tree.
