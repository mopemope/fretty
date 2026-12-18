# FretTTY

**Experimental guitar amp for Linux.** Play through a local Neural Amp Modeler (NAM) capture, build a Rig in the terminal and watch input and output peaks. Supply your own NAM files and any impulse responses (IRs) you want to use. The silent demo and dry input need neither.

[Install on Linux](#install-on-linux) · [Play through your own hardware](#play-through-your-own-hardware) · [Try without audio](#try-without-audio) · [Choose a NAM model](#choose-a-nam-model) · [Troubleshooting](#troubleshooting)

## Install on Linux

With GNU Make, Go 1.27.5 or newer, and a C compiler installed:

```sh
make install
"$HOME/.local/bin/fretty" config setup
```

This installs the audio-capable binary to `~/.local/bin/fretty` without sudo. If that directory is on your PATH, use `fretty` directly. Setup is separate and needs an interactive terminal and `pactl` with JSON support. Installation does not start playback, write configuration, or download models. The first build may download Go modules.

Use `make install-offline` for the silent demo and local tone tools without a C compiler. It installs to the same path and replaces the previous binary, so use a separate `PREFIX` if you want both builds. Set `PREFIX=/absolute/path` or `BINDIR=/absolute/path` to choose a different destination, and `DESTDIR=/absolute/staging/path` for packaging. Existing configuration and library contents are unaffected.

## Play through your own hardware

Start with **BYPASS** to hear your dry guitar. This uses local audio and needs no NAM model, network connection or AI. Build with a C compiler on Linux and use an interactive terminal, `pactl` from PulseAudio 16 or newer with JSON support and a running PulseAudio server or PipeWire with PulseAudio compatibility. The first build may need to download Go modules. Both source-checkout builds write to `bin/fretty`. If you already installed and ran setup above, skip the next block and use the installed binary in place of `./bin/fretty` throughout this guide.

```sh
make build-audio
./bin/fretty config setup
```

1. Enter a number for **Audio input**, **Input channel** and **Stereo output**, even when there is only one choice. For the first input channel, choose **Channel 1**, which is saved as `input_channel = 0`. Check the device labels and names against your guitar input and speaker or headphone connection.
2. In **Review & save**, check the selected devices and XDG path. Press Enter to create a private config for 48 kHz / 128 frames in BYPASS. Esc or Ctrl+C cancels. Setup only lists devices. It leaves OS defaults alone, keeps any existing user or system configuration and exits without starting playback.
3. Turn the physical volume down, check the connections and turn **DIRECT MONITOR** and **LOOPBACK** off. Run `./bin/fretty tui`. Check that the screen shows **Muted** and that you hear silence. Pluck softly and check PRE. Lower the interface input gain if PRE clips.
4. Press `u` to hear the dry guitar. Press `m` to mute again, confirm silence and quit with `q`. Mute before changing connections.

### Manual configuration

Use this route if JSON discovery is unavailable or you prefer to choose the names yourself.

```sh
./bin/fretty config init
pactl list sources
pactl list sinks
```

At the path printed by init, edit the [TOML template](internal/config/example.toml). Replace `YOUR_INPUT` with the exact source **Name** for the guitar input and `YOUR_OUTPUT` with the exact **Name** of a stereo sink. Choose physical input over a monitor source. Set a zero-based `input_channel` if you need a channel other than the first and leave `model_file` empty for BYPASS.

Run `./bin/fretty config validate --playback` before following the muted startup steps above. It checks file format and explicit device names without testing devices, stream formats, models or sound. Plain `config validate` checks the configuration format, including when the template still has placeholders for offline use.

### Configuration paths

Setup and init use `$XDG_CONFIG_HOME/fretty/config.toml`, falling back to `~/.config/fretty/config.toml` for an empty, unset or relative base. If absent, lookup tries absolute entries in `$XDG_CONFIG_DIRS` (default `/etc/xdg`) in order. First match wins. Files are never merged. Pass `--file PATH` immediately after `tui`, `config validate`, `config validate --playback` or `config paths` to select TOML or [legacy JSON](examples/config.json) explicitly.

Set `model_dir`, `ir_dir`, `preset_dir` and `rig_dir` above `[audio]`. Relative directories start at the config file. Relative `model_file` starts at `model_dir` or, if unset, at the config file. Absolute paths stay absolute. Neither `~` nor environment variables expand inside TOML.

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

## Choose a NAM model

1. Hear your dry input in [BYPASS](#play-through-your-own-hardware) first. Review the capture's distribution terms and save a compatible 48 kHz `.nam` locally yourself. Prefer one Full Rig with the cabinet included for your first listen. Use a cabinet IR later if you choose an amp-only capture.
2. Check the saved file offline, then start a muted session with that capture.

   ```sh
   ./bin/fretty model check --file "$HOME/Downloads/clean.nam"
   ./bin/fretty tui --model "$HOME/Downloads/clean.nam"
   ```

3. Follow the hardware checks above. Verify **Muted**, silence and PRE before pressing `u`. Press `m` to mute again. Dry and processed levels can differ.

Add `--file PATH` immediately after `tui` if you use an explicit device configuration. Relative `--model` paths start at your current working directory. The capture selection lasts for this session. To return to dry input, run `tui` with `model_file` unset or empty.

### Keep a model in the Library

If `model_dir` is unset, use `./bin/fretty config paths` to find your device config. Create a `models` directory beside that file and set `model_dir = "models"` above `[audio]` in TOML. Press F5 in Library after editing the config to reload its paths and scan for files.

- For TONE3000, keep the download in its original folder until import. In an interactive terminal, run `./bin/fretty tone import FILE AUTHOR TONE3000_PAGE LICENSE` with the downloaded file, author, capture page and license as separate arguments. Import checks compatibility, records the SHA256 and provenance, and refuses to overwrite an existing file.
- For other sources, confirm that the distribution terms permit local use, keep the author, page, license and SHA256, then place the checked `.nam` in `models`.

Open the silent editor with `./bin/fretty tui --library`. Use F5 to rescan, select the NAM, press `+` to add it to the draft and `s` to save a new Rig. For real input, run `./bin/fretty tui --rig /absolute/path/to/saved-rig.toml --library` with the absolute path to your saved Rig and repeat the muted startup checks. See the [Rig and Library guide](docs/rig.md) for roles and controls.

## Troubleshooting

- **No PRE** — check the cable, selected source and channel. **PRE clips** — reduce hardware gain. **POST clips** — lower output gain or stage levels.
- **No sound** — check the build, mute state, stereo sink and physical volume. Recheck exact device names after reconnecting.
- **PipeWire dropouts** have been heard in [hardware tests](docs/tui-meter-device-test.md). Try `./bin/fretty tui --block-frames 256` for one comparison with the same setup. This leaves the template at 128 frames. The server may negotiate different periods. The problem remains open.
- **Tested example** — ZOOM AMS-22 left input to Realtek ALC289 stereo speakers worked for [dry input](docs/pr1-5-device-test.md) and [NAM](docs/nam-device-test.md). Other hardware is unverified.

## AI and local tone planning

With a configured `model_dir`, an AI host can search local assets, propose up to three options and compare them offline using the built-in synthetic riff. Set the host command to the absolute path of your local `fretty` binary and arguments `["mcp","--stdio"]` for read-only `tone_search`, `tone_plan`, `tone_evaluate` and `tone_refine`. A temporary `fretty tui --library DIR` folder stays in that TUI session.

The default tools cannot select devices, change configuration, download or import captures, play audio, apply changes or save Rigs. Model metadata may reach the AI host. Keep device IDs, absolute paths and recordings out of prompts. Staging for Library F4 is a separate, opt-in action after approval. Use `make tone-search` and the other read-only Make targets from the source checkout, or point the host directly at the installed binary. See the [copyable prompt and three worked examples](docs/tone.md#copy-a-prompt).

## Guides

[Playing and recording](docs/playing.md) · [Rigs and library](docs/rig.md) · [MIDI](docs/midi.md) · [AI and MCP](docs/tone.md) · [Diagnostics and benchmarks](docs/bench.md) · [Architecture](docs/architecture.md)

[Contributing](CONTRIBUTING.md) · [Apache-2.0 code license](LICENSE). Models, IRs and external test assets have separate terms. No service affiliation or redistribution rights are implied.
