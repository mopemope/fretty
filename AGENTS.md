# FretTTY

Build a local Linux NAM amp inspired by [Soundshed Guitar](https://guitar.soundshed.com/).

- Never open real audio without explicit playback permission for this run. Permission and connection checks never carry over. Require separate explicit approval for sudo, default output, routing or device changes.
- On the author's machine keep ZOOM AMS-22 guitar input (input_channel 0, left only) → mono → PC Realtek ALC289 stereo. Never route back to AMS-22. Keep identifiers outside Git. Never overwrite or commit config.local.json or config.nam.local.json.
- Never automatically fetch or redistribute external NAM, IR or recordings. Never bundle or upload without authorization. Keep comparison models fixed. Prefer [TONE3000](https://www.tone3000.com/) for new NAM. Record author, page, terms, SHA256 and rationale for alternate sources.
- No unrequested dependencies, cloud access, publication, services, CI or platforms. Add dependencies only in the consuming PR with pinned tag, minimum Go, transitive dependencies, license and scope.

## Start here

Check branch and diff on resume. Preserve existing changes. Read only relevant sections, distinguish plans from implementation and minimize edits. Never push or merge directly to main or develop.

| Task | Entry points |
|---|---|
| Docs and static UI | Relevant sections, [screen](internal/tui/meter.go), [tests](internal/tui/panel_test.go). Mentioning NAM alone needs no skill. |
| Config, CLI and storage | [Config](internal/config), [CLI](cmd/fretty), [example](examples/config.json), [library](internal/library). Add RT for audio control. |
| Callback, device lifetime, mute, meters, tuner, click, riff comparison, live and stopped swaps | [amp-audio-rt](.agents/skills/amp-audio-rt/SKILL.md). Add diagnostics for budgets. |
| Serial Rig, IR, Gate, EQ, Mix, correction and history | [amp-dsp-regression](.agents/skills/amp-dsp-regression/SKILL.md). Add RT for real-time changes. |
| NAM load, size, compatibility, inference and reference | [amp-nam-oracle](.agents/skills/amp-nam-oracle/SKILL.md). Add RT for real-time inference. |
| Dropouts, diagnostics JSON, budget and Gapless measurements | [amp-audio-diagnostics](.agents/skills/amp-audio-diagnostics/SKILL.md) alone for saved results. Add RT for callback or swap control. |
| Approved hardware trials | [Startup](README.md#play-through-your-own-hardware) and latest relevant [dry](docs/pr1-5-device-test.md), [NAM](docs/nam-device-test.md), [controls](docs/tui-device-test.md) or [meters](docs/tui-meter-device-test.md) record. Carry forward input gain cautions. Recheck jack, low volume, DIRECT MONITOR and LOOPBACK both OFF and muted startup each time. Verify silence before cueing play and announce the end. |

Use [architecture](docs/architecture.md) for contracts, [README](README.md) for operations, [Makefile](Makefile) for commands and trial records for observations. Avoid duplicating thresholds, model data and history.

## Branches and push

The [branch ruleset](https://github.com/mopemope/fretty.go/rules/29858486) protects `develop` and `main` with no bypasses. Direct pushes, force pushes and deletion are prohibited. Both branches require a PR and the GitHub Actions check `Linux / Go`. GitHub requires neither reviewer approval nor an up-to-date PR branch. Still perform the [self-review](#review-and-draft-pr) before merging.

Replace NAME with the task name. Never use `main` or `develop` as a Git push source or destination. Selecting `develop` as the head of a PR to `main` uses the existing remote branch.

1. From latest origin/develop run `git switch --no-track -c codex/NAME origin/develop`. Immediately and on resume check `git status -sb` and `git branch -vv`.
2. Before every push recheck current branch and upstream. Allow only unset or matching origin branch. Stop, correct any other upstream and recheck.
3. Always use full refspecs. Never rely on push.default=tracking or omit the destination. Run `git push --dry-run --porcelain origin refs/heads/codex/NAME:refs/heads/codex/NAME`. Verify repository and exactly one matching branch. Only then run `git push -u origin refs/heads/codex/NAME:refs/heads/codex/NAME`. Verify result and upstream with `git status -sb`. Immediately report mistakes. Never force push a work branch without permission.

## Verification

Use [go.mod](go.mod) and export `GOWORK=off GOTOOLCHAIN=local` before direct Go commands. Planning alone needs no runs. Iterate on affected packages and select one final check.

- Docs only — git diff --check, changed paths and links. Run make check-skills for AGENTS or skills (included in check). Check actual CI results.
- Config or CLI — `CGO_ENABLED=0 go test -count=1 ./internal/config ./cmd/fretty`. Select internal/tui, library or diagnostics for static UI, persistence or reports. Finish with make check.
- Diagnostics formats, collection, export, Linux+cgo integration, audio control, UI integration or real-time DSP — `CGO_ENABLED=1 go test -count=1 -race ./internal/audio ./cmd/fretty`. Include affected diagnostics, dsp and tui packages. Finish with make check-audio only (includes check). Null only. Report missing Linux+cgo coverage.
- NAM — `CGO_ENABLED=0 go test -count=1 ./internal/nam ./internal/dsp`. Finish with make check offline or audio checks for real-time changes.

Use -v for filtered tests. Never count zero matches or skips as passes. Check concurrency with race detection. Avoid combining build and build-audio during verification because both replace bin/fretty. Report changes, tests and omissions separately, distinguishing external Core, real models and hardware.

## Review and draft PR

1. Review the entire diff including new files for omissions, regressions, failure paths, missing tests and unrelated files.
2. Address findings, add regressions, review again and verify the final version. Hold the PR for unresolved findings or failed checks and report impact.
3. Commit only reviewed and verified changes. Follow [push rules](#branches-and-push). Open or update a draft PR from `codex/NAME` to `develop`. Include changes, review fixes, results and omissions.
4. Only with separate owner approval, open a promotion PR from `develop` to `main`. Review the full change since `main`. Route fixes through a work branch and a PR to `develop`, then recheck the promotion PR.
5. For either PR, verify the head and base, address review findings and confirm that `Linux / Go` passed on the latest revision. Report the PR link and CI result. Do not mark ready or merge without explicit instruction.
6. After each merge, check the destination branch's CI. Leave automatic deletion enabled for merged work branches. Verify that `develop` remains after promotion.
