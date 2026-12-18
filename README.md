# FretTTY

**Experimental guitar amp for Linux.** Play through a local Neural Amp Modeler (NAM) capture, build a Rig in the terminal and watch input and output peaks. Supply your own NAM files and any impulse responses (IRs) you want to use. The silent demo and dry input need neither.

[Try without audio](#try-without-audio) · [Play through your own hardware](#play-through-your-own-hardware) · [Choose a NAM model](#choose-a-nam-model) · [Troubleshooting](#troubleshooting)

## Try without audio

From the source root, use Go 1.27.5 or newer (see [go.mod](go.mod)), Make and an interactive terminal at least 38 columns by 10 rows. The first run may download Go modules.

```sh
make demo
```

Or run `make build` and then `./bin/fretty tui --demo`. Neither opens audio devices or needs configuration. PRE shows synthetic input. Press `u` to see POST move too. Use Tab to select a gain, ←/→ to adjust it, `r` to reset peaks, `m` to mute and `q` to quit.

### Guitar demo

Run `make demo-guitar` directly after cloning. If either local file below is missing, it lists the missing files and starts the **silent demo** with synthetic input. In this mode `u` moves the POST meter only. The target never fetches a model or writes an audio configuration.

For live guitar, complete the [hardware checks](#play-through-your-own-hardware) first. Prepare both files locally and keep them out of Git.

- Create `config.local.json` from [examples/config.json](examples/config.json) if it does not already exist. Set the exact input and output device names and input channel. Leave `model_file` empty.
- Supply your own JCM800 SC20 capture at `models.local/jcm800-sc20.nam` for the [demo preset](presets/demo.json).

With both files present, `make demo-guitar` opens the configured devices muted with the preset and 128-frame blocks. Check for silence before pressing `u`. Invalid settings or models still report errors. `make demo-riff` requires both files. Use `make demo` for a guaranteed silent run.

## Panel keys

**Go to EQ** from Amp with a Rig by pressing F1, moving ↓ three times to **Edit: EQ** and pressing Enter once. Use ↑/↓ to browse, Esc to close or Enter to go. The menu starts on the current panel. Editing or tuning stops recording. Tuner uses dry input and Library mutes audio.

**For Help**, press `?` to read the current panel’s keys. Close Help with `?` or Esc before navigating.

Esc returns one level from Tuner to the previous panel or from Rig edit to Amp. Applied changes stay in effect. From Amp or standalone Compare, Esc quits. Use `q` to quit directly outside text entry. Library and Preview keep their own controls.

| Screen | Keys |
|---|---|
| Amp, Rig edit, Tuner, Compare | `?` opens read-only Help. `?` or Esc closes it. `m` mutes, `q` quits and Ctrl+C exits immediately, including in Help. Close Help before using `u` to unmute. |
| Amp | ↑/↓ or Tab selects a gain, ←/→ adjusts it, `0` resets it. `r` clears peaks. With effects, `b` toggles bypass and `a` swaps gain memories. |
| Amp with recording | Unmute with `u` before recording. `v` starts or stops recording. Entering edit or Tuner stops recording. |
| Rig edit | `e` cycles Rig → Gate → EQ → Master → Amp. ↑/↓ or Tab selects a field, ←/→ changes it immediately, `j`/`l` selects a stage. |
| Real input | `t` enters the dry Tuner or returns. F6 selects a guide, `0` selects chromatic mode, 1–6 lock a string and `d` selects Drop D. F7/F8 adjust A4, F9 resets it. |
| With Library | `i` opens Library muted. `g` keeps audio live only when already unmuted with live switching available. Library has its own `?` keys. Esc cancels search. At the discard prompt, `y` discards and `n` or Esc cancels. Preview uses `y` to keep or `n` to revert. |
| Compare | `u` starts playback from mute, `c` switches models, ←/→ adjusts output. |

## Play through your own hardware

You need a C compiler, Linux with cgo, an existing PulseAudio server or PipeWire with PulseAudio compatibility, and `pactl`. Both builds overwrite **the same** `bin/fretty`. Run `make build-audio` for playback. Running `make build` again replaces it with the silent build.

```sh
make build-audio
./bin/fretty config init
pactl list sources
pactl list sinks
```

1. Edit the [TOML file](internal/config/example.toml) at the printed path. Init refuses to overwrite an existing file. Replace `YOUR_INPUT` with the exact source **Name** and `YOUR_OUTPUT` with the sink **Name**. Choose the physical guitar input, avoid monitor sources and check the actual output jack. Both names are required.
2. Select one zero-based `input_channel` (0 for the first channel). It feeds a mono signal into a stereo output. Leave `model_file = ""` for **BYPASS**.
3. Run `./bin/fretty config validate` and `./bin/fretty config paths`. Validation checks configuration format only. It cannot test devices, load models or confirm sound.
4. Turn the physical volume down, check the input channel and output connection by hand and turn off direct monitoring and loopback. Run `./bin/fretty tui`. Check that it starts **muted** and that you hear silence. Pluck softly and check PRE. If it clips, lower the interface input gain.
5. Press `u` to hear the dry guitar. Press `m` to mute again, confirm silence and quit with `q`. Mute before changing connections.

### Configuration paths

Init uses `$XDG_CONFIG_HOME/fretty/config.toml`, falling back to `~/.config/fretty/config.toml` for an empty, unset or relative base. If absent, lookup tries absolute entries in `$XDG_CONFIG_DIRS` (default `/etc/xdg`) in order. First match wins. Files are never merged. Pass `--file PATH` immediately after `tui`, `config validate` or `config paths` to select TOML or [legacy JSON](examples/config.json) explicitly.

Set `model_dir`, `ir_dir`, `preset_dir` and `rig_dir` above `[audio]`. Relative directories start at the config file. Relative `model_file` starts at `model_dir` or, if unset, at the config file. Absolute paths stay absolute. Neither `~` nor environment variables expand inside TOML.

## Choose a NAM model

Obtain a compatible 48 kHz capture manually under its own terms. Keep its author, page, license and SHA256. Prefer a full rig with cabinet for a first listen. Adding a cab IR to that capture can filter it twice.

```sh
./bin/fretty model check --file "$HOME/Music/NAM/clean.nam"
./bin/fretty tui --library "$HOME/Music/NAM"
```

Substitute your file and directory. Both commands work offline. To play, set `model_file` to the checked path, repeat the muted startup checks above and try `b` to compare dry and processed sound at low volume. Levels can jump.

## Troubleshooting

- **No PRE** — check the cable, selected source and channel. **PRE clips** — reduce hardware gain. **POST clips** — lower output gain or stage levels.
- **No sound** — check the build, mute state, stereo sink and physical volume. Recheck exact device names after reconnecting.
- **PipeWire dropouts** have been heard in [hardware tests](docs/tui-meter-device-test.md). Try `./bin/fretty tui --block-frames 256` for one comparison with the same setup. This leaves the template at 128 frames. The server may negotiate different periods. The problem remains open.
- **Tested example** — ZOOM AMS-22 left input to Realtek ALC289 stereo speakers worked for [dry input](docs/pr1-5-device-test.md) and [NAM](docs/nam-device-test.md). Other hardware is unverified.

## AI and local tone planning

With a configured `model_dir`, an AI host can search local assets, propose up to three options and compare them offline using the built-in synthetic riff. Set the host command to the absolute path of your local `fretty` binary and arguments `["mcp","--stdio"]` for read-only `tone_search`, `tone_plan`, `tone_evaluate` and `tone_refine`. A temporary `fretty tui --library DIR` folder stays in that TUI session.

The default tools cannot select devices, change configuration, download or import captures, play audio, apply changes or save Rigs. Model metadata may reach the AI host. Keep device IDs, absolute paths and recordings out of prompts. Staging for Library F4 is a separate, opt-in action after approval. See the [copyable prompt and three worked examples](docs/tone.md#copy-a-prompt).

## Guides

[Playing and recording](docs/playing.md) · [Rigs and library](docs/rig.md) · [MIDI](docs/midi.md) · [AI and MCP](docs/tone.md) · [Diagnostics and benchmarks](docs/bench.md) · [Architecture](docs/architecture.md)

[Contributing](CONTRIBUTING.md) · [Apache-2.0 code license](LICENSE). Models, IRs and external test assets have separate terms. No service affiliation or redistribution rights are implied.
