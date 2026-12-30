# Choose a FretTTY command

[English quick start](../README.md) · [日本語の機能ガイド](guide-ja.md) · [Configuration](configuration.md)

**First session?** Run `fretty tui --demo` to learn the controls in silence. For your own files, use `fretty tui --library ./tones` with an existing folder. This works before device setup. Once you have [configured asset folders](configuration.md#top-level-settings), omit `./tones` to scan those instead. Adding `--rig PATH` **before** `--library` starts a live guitar session.

This guide uses the [installed binary](../README.md#install-on-linux). After a local build, substitute `./bin/fretty` for `fretty`. Replace example paths with your own. Keep options in the order printed by help.

```sh
fretty --help
fretty help tui
fretty help rig compare
fretty help tone match
fretty help mcp
```

Use `fretty help COMMAND` or `fretty help COMMAND SUBCOMMAND` even for `tone` and `mcp`. Those two entry points handle their own input protocols. Inside Amp, **?** shows keys, **F1** opens navigation and **Ctrl+K** finds commands and settings. Mute before typing.

## Set up and inspect without playback

| Goal | Command | What to expect |
|---|---|---|
| Check the installed build | `fretty version` | Version and NAM engine build. |
| Find a setup problem | `fretty doctor` | Checks the audio build, configuration, paths and recording destination. It does not test a stream or write a recording. An offline build reports the missing audio build. |
| Choose devices | `fretty config setup` | Interactive [device selection](../README.md#set-up-or-change-audio-devices) on Linux with cgo. Review before saving. |
| Configure by hand | `fretty config init` | Creates a [user template](configuration.md#minimal-setup) if absent. |
| Find the active file | `fretty config paths` | Shows resolved directories. Add `--file PATH` to inspect another configuration. |
| Validate format, device names and input channel | `fretty config validate --playback` | Omit `--playback` for offline configuration validation. Neither mode queries devices. |
| Test a NAM | `fretty model check --file ./clean.nam` | [Check compatibility and model size](models.md#check-a-capture-offline). |
| Search the catalog | `fretty library list --dir ./tones --filter 'kind:nam name:clean'` | [Filters and history](rig.md#search-and-history). |
| Edit silently | `fretty tui --library ./tones` | [Build a Rig](rig.md#make-a-saved-tone), [compare a folder](rig.md#compare-folder-variants) or [find similar NAMs](rig.md#find-similar-nams). Save the draft with **s**. |

## Select a live input

**These modes open real audio.** Follow the [hardware checklist](../README.md#every-time-you-play) every time. Start at low physical volume and verify the destination, muted state and silence. In a live input TUI, check PRE, press **u** to play, **m** to mute and **q** to exit. For a different device file put `--file PATH` immediately after `tui`, `nam` or `bypass`.

| Starting point | Command | Next step |
|---|---|---|
| Configured sound | `fretty tui` | With an empty `model_file`, start without a NAM. Use **o** for [My Tones](models.md#find-a-sound). |
| One capture | `fretty tui --model ./clean.nam` | [Try a file](models.md#start-directly-with-a-capture) for this session. Only `--block-frames N` may follow this form. |
| One model with initial gains | `fretty tui --preset clean-preset.toml` | [Create a Preset](configuration.md#write-a-preset). |
| Saved chain | `fretty tui --rig ./lead.toml` | [Edit the sound](amp.md#edit-and-save-a-loaded-rig) or save a copy. |
| Live switching | `fretty tui --rig ./lead.toml --library` | Use a Rig from the scanned library. **i** opens Library muted. [Show](performance.md), [Rig slots](rig.md#rig-slots) and optional [MIDI](midi.md) are available in this mode. Append `--midi DEVICE` to learn pedal assignments. |
| Staged proposals | `fretty tui --ai` | [Choose a proposal](models.md#try-ai-proposals) from a previously staged set. |

For normal TUI sessions with a NAM or Rig, see [oversampling](../README.md#optional-live-guitar-processing). For a block size trial, use `fretty tui --block-frames 256`. For a timing report, append `--diagnostics PATH` last to a supported form. Use a new filename. For switching via My Tones, leave off diagnostics and oversampling.

### Line controls

Use `fretty bypass` with an empty `model_file` for guitar without a NAM (set `room_percent` to 0 for dry input), or `fretty nam` with a configured `model_file`. The latter tries 2× by default. Use `fretty nam --oversample 1` to select 1×. Both start muted.

Wait for the **Muted** prompt. Type a whole lowercase word and press Enter each time. Use `unmute` to play, `mute` to silence and `quit` to exit. With diagnostics enabled, `mark` records a perceived gap. Other lines mute the stream, including single-letter TUI shortcuts. End of input ends the session.

## Compare and record

For playback or recording, repeat the [hardware checks](../README.md#every-time-you-play). Leave the device configuration's `model_file` empty for reamping and riff comparisons.

| Goal | Entry point | Audio |
|---|---|---|
| Record a take | [**v** for stereo, **Shift+V** for dry DI, **Alt+V** for both](playing.md#recording) | Live input. Press **v** to stop and wait for saving. |
| Find a take | `fretty recording list --limit 5` | The limit counts files, including each half of a Mix + DI pair. [Play a saved mix](playing.md#listen-to-a-saved-take) with `fretty recording play --file TAKE.wav` only after the output checks. |
| Compare three guitar takes | **Ctrl+P** → A/B loop → **m** → **v** | [Practice takes](practice.md#compare-three-guitar-takes). Press **u** to record, then select and save individual laps or press **t** to [check pick timing](practice.md#check-pick-timing). |
| Rehearse setlist changes | `fretty show check --transitions --wrap` | [Offline transitions](performance.md#rehearse-transitions-offline). Add `--probe` for an isolated CPU test. |
| Compare saved Rigs on a DI | `fretty recording compare` | [Offline picker](playing.md#choose-takes-and-rigs-in-one-session) until **p** or **e** requests playback. For a WAV by path, use [`rig compare --dry`](rig.md#compare-rigs-and-nam-oversampling) offline. |
| Check two Cab branches | Library → **c** → **c** or **d** | [Compare mono levels and polarity](branch-mixer.md#check-mono-compatibility) with the riff or a selected DI. |
| Export a DI through one Rig | `fretty rig render --dry DI.wav --tail-ms 2000 --out NEW.wav RIG` | [Offline stereo export](rig.md#render-a-di-to-wav). Omit `--out NEW.wav` for the report alone. |
| Edit while a dry take loops | `fretty tui --reamp DI.wav RIG --edit [--tail-ms N] [--bpm N]` | [Real output, starts muted](playing.md#edit-a-rig-over-a-di-loop). Press **z** on Amp to compare edits. |
| Rank 3–8 Rigs on a dry take | `fretty tui --reamp DI.wav A.toml B.toml C.toml --tournament` | [Blind tournament](playing.md#blind-rig-tournament). Real output starts muted. Press **f** to choose each winner. |
| Loop a dry take through a Rig | `fretty tui --reamp DI.wav RIG` | [Real output](playing.md#choose-paths-on-the-command-line). For a loudness-matched blind comparison, use `fretty tui --reamp DI.wav A.toml B.toml --match-loudness --blind`. |
| Compare captures or oversampling | `fretty tui --riff --compare A.nam B.nam` or `fretty tui --riff --compare-factors A.nam 1 2` | [Real output](playing.md#compare) with a synthetic phrase. `fretty tui --preset clean-preset.toml --riff` plays one Preset. |
| Register a guitar for MCP | `fretty guitar set "Strat"` | [Select a guitar](tone.md#my-guitar) with `fretty guitar use NAME`. See `fretty help guitar` for all options. |
| Review blind choices | `fretty profile show` | Offline. [Profile](playing.md#personal-tone-profile) covers `fretty profile show --json`, `fretty profile undo` and permanent removal with `fretty profile clear --yes`. |

**For measurements only**, use `fretty rig check --file ./lead.toml --sound`, `fretty rig compare ./clean.toml ./lead.toml` or `fretty show check --all --sound`. See [single Rig checks](rig.md#offline-sound-check), [level and oversampling comparisons](rig.md#compare-rigs-and-nam-oversampling) and [song levels](performance.md#compare-song-levels-offline).

## Save, move and troubleshoot

- **Move sounds.** [Rig backup and restore](rig.md#move-rigs-to-another-machine) transfer references. Bring the NAM and IR files separately. [Show backup and restore](performance.md#transfer-a-show) cover songs, scenes and assignments. Transfer slots separately. Check before applying.
- **Inspect dropouts.** Use `fretty diagnostics summary session.json` for a [saved report](bench.md#saved-diagnostics) or `fretty diagnostics compare a.json b.json` for compatible fixed sessions. Neither opens audio.
- **Find a control.** See [Amp and FX](amp.md), [Play, tuner and rhythm](playing.md), [WAV practice](practice.md) and [display and shortcuts](amp.md#display-and-shortcut-preferences).

## Plan and recall tones

Use the [tone CLI](tone.md#cli-reference) with one JSON object on stdin, or let a host run `fretty mcp --stdio`. The default MCP tools are read-only. Check [what each optional permission enables](tone.md#optional-mcp-access) before sharing local data.

| Task | Use after `fretty tone` with `--json` |
|---|---|
| [Explore local models](tone.md#i-have-local-models) | `guide`, `search`, [`similar`](tone.md#find-similar-local-nams) |
| [Describe a target](tone.md#start-with-an-artist-or-song) and choose a head and cab | `target`, `recommend` |
| [Build and measure](tone.md#build-a-plan-by-hand) | `plan`, [`fx`](tone.md#compare-effects), `evaluate` |
| [Adjust after listening](tone.md#adjust-after-playing) | `feedback`, `refine`, `shape` |
| [Match a tone](tone.md#tone-matching) or [a WAV](tone.md#match-a-reference-wav) | `match` |
| [Revisit staged sets](tone.md#compare-favorites-across-rounds) | `history`, `compare` |
| [Keep or remove a song part](tone.md#save-and-recall-song-parts) | `song_find`, `song_load`, `song_save`, `song_delete` |

Use [import](models.md#keep-a-model-in-the-library) to keep a downloaded file, [staging](tone.md#optional-f4-handoff) to send proposals to the TUI and [Save Rig](amp.md#save-the-current-amp-sound-as-a-rig) to keep a playable sound. These are separate actions.
