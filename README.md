# FretTTY

**Play now.** After the [hardware checks](#play-through-your-own-hardware), keep the volume low and run `fretty tui` → **o** (Tones) → **↑/↓** to pick a NAM → **Enter** to load muted. Check silence and PRE, then press **u** to play. Pick from `model_dir` or [try a download](#play-one-local-file) without copying it. You can play without a Rig, credits or a save step.

**Experimental guitar amp for Linux.** Play through a local Neural Amp Modeler (NAM) capture, build a Rig in the terminal and watch input and output peaks. Supply your own NAM files and any impulse responses (IRs) you want to use. The silent demo and dry input need neither.

[Install on Linux](#install-on-linux) · [Play through your own hardware](#play-through-your-own-hardware) · [Try without audio](#try-without-audio) · [Choose a NAM model](#choose-a-nam-model) · [Create your first tone with AI](#create-your-first-tone-with-ai) · [Troubleshooting](#troubleshooting)

## Install on Linux

Install GNU Make, Go 1.27.5 or newer, and a C compiler. Follow the [A2 SIMD setup](docs/bench.md#a2-simd-setup) to prepare the pinned engine before running:

```sh
make install
"$HOME/.local/bin/fretty" config setup
```

This installs the audio-capable binary to `~/.local/bin/fretty` without sudo. If that directory is on your PATH, use `fretty` directly. Setup is separate and needs an interactive terminal and `pactl` with JSON support. Installation does not start playback, write configuration, or download models. The first build may download Go modules.

Use `make install-offline` for the silent demo and local tone tools without a C compiler. It installs to the same path and replaces the previous binary, so use a separate `PREFIX` if you want both builds. Set `PREFIX=/absolute/path` or `BINDIR=/absolute/path` to choose a different destination, and `DESTDIR=/absolute/staging/path` for packaging. Existing configuration and library contents are unaffected.

By default, `make install` verifies the engine and installs `fretty.LICENSE` and `fretty.NOTICE` alongside the executable. Compatible models use A2 SIMD on supported CPUs. Other supported models and CPUs use Go. For audio without the engine checkout, use `make install-go`.

Run `fretty version` to see `NAM build: A2 SIMD` or `NAM build: Go`. To check which backend a specific model uses, run `fretty model check --file PATH.nam`.

## Play through your own hardware

Start with **BYPASS** to hear your dry guitar. This uses local audio and needs no NAM model, network connection or AI. Build with a C compiler on Linux and use an interactive terminal, `pactl` from PulseAudio 16 or newer with JSON support and a running PulseAudio server or PipeWire with PulseAudio compatibility. The first build may need to download Go modules. Both source-checkout builds write to `bin/fretty`. If you already installed and ran setup above, skip the next block and use the installed binary in place of `./bin/fretty` throughout this guide.

```sh
make build-audio
./bin/fretty config setup
```

1. Enter a number for **Audio input**, **Input channel** and **Stereo output**, even when there is only one choice. For the first input channel, choose **Channel 1**, which is saved as `input_channel = 0`. Check the device labels and names against your guitar input and speaker or headphone connection.
2. In **Review & save**, check the selected devices and XDG path. To choose again, type **b** and press Enter. Review the new selections and press Enter to create a private config for 48 kHz / 128 frames in BYPASS. Esc or Ctrl+C cancels. Setup only lists devices. It leaves OS defaults alone, keeps any existing user or system configuration and exits without starting playback.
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

Press **o Tones** and use ↑/↓ and Enter to choose a fictional standalone NAM or a complete Rig. At 80×24 you can see the signal chain and [Amp knobs](#panel-keys) together.

- Try a post-amp chain on **Sunset Crunch**. Press `p` → `2` → ↓ → Enter to put **Silk Comp** between Ember 45 and the Cab IR. Press `p` → `]` to move Gold Drive across the amp. Press `p` → `]` again to put Gold Drive after Silk Comp. Press `p` → `[` to move the first post pedal back before the amp.
- On **Sunset Crunch**, press `p` → `+` → ↓ → Enter to add **Silk Comp** after **Gold Drive**. Press `p` → Tab → `[` to move Silk Comp first. Press `5` → ↓ → Enter to bypass just Gold Drive. Use `x` to set each pedal’s gains and Mix. Save with Shift+S, then recall with `o` → End → Enter.
- Press **x Mix** on **Sunset Crunch**. Press ↓ to select Amp, then Tab twice to reach MIX. Hold ← to blend in the dry signal. Press Shift+S to save a copy. Recall it with `o` → End → Enter and press `x` to check the values.
- Try `5` and `7` on **Sunset Crunch**. The pedal and cabinet turn gray. Press Shift+S to name a copy, then `o` → End → Enter to recall it with both stages off. Use `6` to toggle the amp.
- On **Sunset Crunch**, press **n Amp** → ↓ → Enter to replace Ember 45 with **Pearl 22**. Gold Drive, the cabinet and the knob settings stay in place. Press `s` → `y` to overwrite the demo Rig or Shift+S to name a copy.
- Try `o` → Enter for **Ember 45.nam**, then `c` → Enter to add a Cab IR. Press `c` → ↓ → Enter to replace it, or `c` → End → Enter to remove it. Esc cancels. Cab changes keep your knob settings.
- Press **p Pedal** → ↓ → Enter to add **Silk Comp** before Ember 45. Repeat to replace it with **Red Boost**. Use `p` → End → Enter to remove it. The preview follows the selection.
- With a standalone NAM selected, adjust the knobs and press **s Save Rig**. Type a name and press Enter. Switch tones, then press `o` → End → Enter to recall the latest **SAVED** Rig. Demo saves stay in memory until you quit.
- Start with **Sunset Crunch** or select a **RIG** or **SAVED** row. Press `c` → ↓ → Enter to swap cabinets, adjust the knobs, then press `s` → `y` to overwrite the session copy. Try `c` → End → Enter to remove the cabinet, then Shift+S to save a different version. Reload either from **o Tones**. Quitting discards all demo edits.

Each load or removal mutes the demo. Press `u` to resume the POST meter. These previews are visual only. No captures or impulse responses are loaded, and the meters keep using the same synthetic signal.

### Guitar demo

Run `make demo-guitar` directly after cloning. If either local file below is missing, it lists the missing files and starts the **silent demo** with synthetic input. Press **F1 → Tones → Enter** or **o** to try a demo tone. Demo saves last only for this session. In this mode `u` moves the POST meter only. The target never fetches a model or writes an audio configuration.

For live guitar, complete the [hardware checks](#play-through-your-own-hardware) first. Prepare both files locally and keep them out of Git.

- Create `config.local.json` from [examples/config.json](examples/config.json) if it does not already exist. Set the exact input and output device names and input channel. Leave `model_file` empty.
- Supply your own JCM800 SC20 capture at `models.local/jcm800-sc20.nam` for the [demo preset](presets/demo.json).

The guitar preset supports the same Amp editor as a standalone NAM. Use **Enter Chain** to edit the active path, **p** to add pedals, **n** to replace the amp and **c** to load a Cab IR. Set `model_dir`, `ir_dir` and `rig_dir` in your device config for local lists and Rig saves. Without these directories, use the local file options and save in the current directory. Only the silent fallback uses fictional models and in-memory saves.

With both files present, `make demo-guitar` opens the configured devices muted with the preset and 128-frame blocks. Check for silence before pressing `u`. Invalid settings or models still report errors. `make demo-riff` requires both files. Use `make demo` for a guaranteed silent run.

## Panel keys

On **Amp**, start at the top to choose a sound. Use the lower controls while playing. Try the layout with `make demo` for a silent session. Model loading needs a Tones-enabled session such as `fretty tui`.

| Area | What to look for |
|---|---|
| **SOUND** | Open **o Tones** to select a model. In a Rig Library session, **F11 Rigs** recalls a slot live during a rhythm or muted otherwise, **F12 Play** enables [F2–F4 quick recall](docs/rig.md#rig-slots) and **i** opens Library muted. The model name stays visible during bypass. **Dry BYPASS** means you hear the dry signal when live. |
| **RIG** | Follow the signal from left to right. Longer chains and parallel branches can use a list. Check on/off state, Mix and, when space allows, Gate and master EQ. Use `e` to edit. |
| **LEVELS** | The arrow marks INPUT or OUTPUT. Tab switches between them. Adjust with ←/→ in 1 dB steps. PRE measures the incoming signal before software gain. Lower the interface gain if PRE clips. POST shows the final level. |
| **KEYS** | Check the available shortcuts at the bottom. Press `?` for help. In My Tones, the bottom row tells you what Enter will do for the selected item. |

**Gain A/B** works with a NAM, a Rig or the silent demo. A saved Rig restores both INPUT/OUTPUT pairs and selects the one active at save time. Older Rigs without A/B data start on A with identical values in B. Brackets mark the active pair, for example `[A  +0 dB]  B  -6 dB`. The arrow marks the row you edit.

1. On Amp, press `a` if needed to select B. Press ↓ for OUTPUT and tap ← six times to lower B by 6 dB.
2. Press `a` again to compare with A. Use ↑ to adjust INPUT before the effects. Gate, EQ and stage settings stay the same.
3. In `make demo`, press `u` to animate the silent meters. Compare POST while switching. Demo saves last for the session.

**Enter Chain** from INPUT or OUTPUT selects the first loaded stage. From a knob, press ↑ first. The highlighted card and the marked row identify the same stage. This works on Amp, including `make demo` and `make demo-guitar`.

| In Chain | Action |
|---|---|
| ← / → | Select a pedal, amp or Cab IR in signal order. |
| Space | Toggle only that stage. |
| Tab / Shift+Tab | Select IN, OUT or MIX. Use ↑/↓ to adjust and `0` to reset. |
| Enter | Pick a replacement for the selected stage. |
| Delete then `y` | Remove the stage from the chain. Esc cancels. Files stay on disk. |
| `[` / `]` | Move a pedal earlier or later, including across the amp. |
| Esc | Return to the main controls. |

Topology changes restart muted. Stop recording first. Replacing a standalone amp keeps its settings in an unsaved Rig. Removing the only amp keeps the remaining stages in order. Press `n` to add an amp after the leading pedals. Removing the final stage returns to dry input. Save edits with `s` or Shift+S. Outside Chain and the pedal picker, `[` and `]` still adjust the metronome.

**Amp knobs** work with a standalone NAM, an active Rig and the silent demo. Press `1` for Gate threshold, `2` for Bass, `3` for Middle or `4` for Treble. The arrow marks the selected knob. Use ←/→ for 1 dB steps. Press Enter with Gate selected to toggle it. Adjusting the threshold while Gate is off leaves it off. Press `0` to reset the threshold to −55 dB or the selected EQ band to 0 dB. Press ↑ for INPUT or ↓ for OUTPUT to resume gain adjustment. Changes take effect immediately. Global bypass hides the knobs and preserves their settings.

**x Mix** on the standard Amp screen and in the demo replaces the knob strip with the loaded pedal, amp and Cab IR stages. Each stage has its own IN gain, OUT gain and wet MIX. The main INPUT and OUTPUT gains stay independent. Turn off global bypass first.

- Choose a row with ↑/↓ and a column with Tab or Shift+Tab. Adjust with ←/→ in 1 dB steps (−60 to +12 dB) or 1 percentage point (0–100%). Press `0` to reset the selected gain to 0 dB or MIX to 100%.
- Changes apply immediately. At 0% MIX the stage passes dry audio through its OUT gain. Bypassing the stage skips that gain too. You can edit a bypassed stage before turning it back on.
- Press `s` to save the Rig or Shift+S to save a copy directly from the table. Press `x`, Enter or Esc to return to the knobs. This keeps your edits in the current session.

**Stage switches** on the standard Amp screen and in the demo work independently. Press `5` for a pedal NAM, `6` for an amp NAM or `7` for a Cab IR. Only loaded stages appear. Press again to restore a bypassed stage. Changes apply immediately, so start at low volume. When several stages share a key, the screen shows the number enabled (for example, `1/2`). Choose a stage with ↑/↓ and press Enter to toggle it or Esc to cancel.

A stage marked **OFF** stays loaded and keeps its settings. Use **s** to save the individual switches with the Rig or **Shift+S** to save a copy. Global dry bypass (`b`) is temporary. Turn it off to use the stage switches again.

Each standalone NAM loads with Gate off and flat EQ. Gate acts before the model and the three EQ bands follow it. These settings last for the current sound. Loading a new capture resets them. Gain A/B switches only the input and output gains.

An 80×24 terminal fits the main sections. Compact layouts down to 38×10 prioritize mute status, warnings, meters and controls over section headings and extra hints.

**Go to EQ** from Amp with a Rig by pressing F1, moving ↓ three times to **Edit: EQ** and pressing Enter once. Use ↑/↓ to browse, Esc to close or Enter to go. On a Rig the menu starts on the current panel. On a standalone input Amp it starts on **Tones**. Editing or tuning stops recording. Tuner uses dry input and Library mutes audio.

**For Help**, press `?` to read the current panel’s keys. Close Help with `?` or Esc before navigating.

Esc returns one level from Tuner to the previous panel or from Rig edit to Amp. Applied changes stay in effect. In Amp, Esc releases a knob selection or leaves **F12 Play** without ending the session. In standalone Compare, Esc quits. Use `q` to quit outside text entry. Amp asks before discarding unsaved edits. Library and Preview keep their own controls.

| Screen | Keys |
|---|---|
| Amp, Rig edit, Tuner, Compare | `?` opens Help. `?` or Esc closes it. `m` mutes, `q` quits and Ctrl+C exits immediately, including in Help. Close Help before using `u` to unmute. |
| Amp | ↑/↓ or Tab selects a gain, ←/→ adjusts it, `0` resets it to 0 dB. If this raises a live gain, press `0` again within two seconds to confirm. `r` clears peaks. With effects, `b` toggles bypass and `a` swaps gain memories. `w` switches to the next AI candidate live when the assets and Gate settings match and the increases in EQ and amp input gain total at most 3 dB. Otherwise it reloads muted. |
| Amp with real input | After the startup checks, press `u` to unmute, then `k` for the click or `d` for drums. Use Shift+D for the next pattern and F10 for tap tempo, direct BPM entry and count-in. Press the same key to stop or the other key to switch. Use `,` and `.` to adjust the current sound. In F10, press Tab to select either volume without switching playback. Outside Chain, `[` slows down and `]` speeds up. [Tempo and both rhythm volumes](docs/playing.md#click) save automatically on exit. |
| Amp with recording | Unmute with `u` before recording. `v` starts or stops recording. Tones, Help, Go to and Rhythm also accept `v` to stop an existing recording outside text entry. Entering edit or Tuner stops recording. [MIDI footswitches](docs/midi.md) can control Rigs, drums, click and recording in Play. |
| Rig edit | `e` cycles Rig → Gate → EQ → Master → Amp. ↑/↓ or Tab selects a field, ←/→ changes it immediately, `j`/`l` selects a stage. |
| Real input | `t` enters the dry Tuner or returns. F6 selects a guide, `0` selects chromatic mode, 1–6 lock a string and `d` selects Drop D. F7/F8 adjust A4, F9 resets it. |
| With Library | `i` opens Library muted. `g` keeps audio live only when already unmuted with live switching available. Press `m` before typing in Library. Library has its own `?` keys. Esc cancels search. At the discard prompt, `y` discards and `n` or Esc cancels. Preview uses `y` to keep or `n` to revert. |
| Compare | `u` starts playback from mute, `c` switches models, ←/→ adjusts output. |

## Choose a NAM model

### Play one local file

With your devices [set up](#play-through-your-own-hardware), run `fretty tui`. You can start dry or with a configured capture. No Rig or Library setup is required.

1. Open **Tones** as above or via **F1 → Tones → Enter**. **Playing** identifies the current sound. **Selected** follows the arrow. Press **a** for details and credits. My Tones lists standalone NAM captures from `model_dir` and saved Rigs from `rig_dir`. If `rig_dir` is unset, it looks for Rigs directly in the working directory. If the list is empty, select **Open local .nam…** to enter a path or press Tab twice to reach **Get NAM**. Press F5 to refresh both. A changed or missing selection needs a new choice.
2. While muted, use `/` to search the list or select **Open local .nam…** and enter a path relative to the working directory or an absolute path. If you request a text field while live, press `m` to mute and open it or Enter or Esc to cancel. Results and the match count update as you type or paste. Use space-separated words in any order, for example `clean twin`. All words must match, ignoring case, across the filename, parent folder, Rig name or available metadata such as author, make and model. Use ↑/↓ or PgUp/PgDn to browse while typing. Ctrl+U clears the field. Enter applies the filter without loading. Esc restores the previous filter and selection. Inside the field, `m` and `q` are text.
3. Stop recording with `v` on Amp or Tones and wait for saving to finish. **Enter** on a capture or completed path mutes playback, stops the click and checks the file. Esc during preparation leaves the old sound muted. A successful load restarts Amp muted with the same devices, block size, gain targets and tempo. Verify silence and PRE at low volume before pressing **u**. Levels can change substantially.
4. Press `b` for temporary dry monitoring or choose **Use dry input** to unload the model. Choose again at any time. The choice leaves `model_file`, Rigs and slots untouched. Loading a standalone NAM starts A and B at the same gains. A failed replacement open can return to the previous sound muted.

After the AI stages proposals (see [Tone planning](docs/tone.md#optional-f4-handoff)), start muted with `fretty tui --ai` or press **Shift+A** on Amp. The AI tab also opens with `o` then Tab. New proposals trigger a notice within a few seconds. The AI tab opens on the newest set. Use `[` for older sets, `]` for newer ones and ↑↓ for candidates. F5 refreshes without moving your selection. Enter loads muted for a trial. Compare within the loaded set with `w` and save a Rig with `s`. Library F4 puts a proposal into the draft only.

For a download, use Tab to reach **Get NAM**. Visit the displayed [TONE3000](https://www.tone3000.com/) URL, check the terms and download one NAM Capture in your browser yourself. **Get NAM** lists the newest `.nam` files (up to 10) in your download folder (`XDG_DOWNLOAD_DIR`, else `~/Downloads`). Pick one and press Enter to try it muted; F5 rescans, and a `.zip` must be unzipped first. **Open local .nam…** still takes any path. Nothing is fetched or copied automatically. After a trial, press `o` then `k` to [keep a copy](#keep-a-model-in-the-library), which is optional.

**Edit Rig** opens an existing Rig Library session. In that session, choosing a NAM opens the F6 stage picker muted. Confirm the target stage there. If the Library snapshot is stale, close Tones and press `i` then F5 to refresh it.

For switching, start without `--diagnostics` or `--oversample 2`. The chooser is also available when starting with `--model` or a NAM `--preset` without `--riff`.

### Load a saved Rig from Amp

In a standard `fretty tui` session (including `--model` or `--rig`), press **o Tones**. Press **r** to jump to the first **RIG** row or use ↑/↓. Search by Rig name or filename with `/` while muted. Check the saved input and output gains and press `a` for stage details. Press Enter to load the entire Rig muted, including its Gate, EQ and stage settings. Check silence and levels before unmuting.

Open **o Tones** again to switch back to a **NAM** row. A standalone NAM inherits the current gain targets and starts without a separate Cab IR. Confirm how to handle unsaved edits before switching. In a `--library` session Tones retains its stage selection workflow. Use the Library to load complete Rigs there.

### Edit and save a loaded Rig

On Amp after loading a Rig with **o Tones** or `--rig`, adjust Gate and EQ with `1`–`4` and ←/→. Press Enter on Gate to toggle it. Use ↑/↓ to return to input/output gain. Stop recording and wait for saving to finish before changing stages or saving a Rig.

**Unsaved** in the Amp or Rig edit header means the sound differs from the last load or successful save. This includes both gain pairs, the A/B selection, Gate, EQ, stage settings and the signal chain. Restoring those values clears the marker. Mute, global bypass and peak reset leave it unchanged. The silent demo tracks changes for the current session only.

On **Amp** and **Rig edit**, use **Ctrl+Z** to undo and **Ctrl+Y** to redo up to 64 edits to gains, A/B selection, Gate, EQ, stage levels, mix and stage bypass. A held arrow counts as one edit when the terminal reports repeats. If restoring an input, output or stage gain would raise it by more than 1 dB while unmuted, press the same shortcut again within two seconds to confirm.

Saving keeps the history. A new edit clears redo. Loading another sound, changing the chain, switching AI candidates or changing gain or stage bypass via MIDI clears the history. Library drafts have separate undo and redo.

On **Amp**, press **z** with unsaved edits to compare the whole tone. **A** is the last loaded or saved sound. **B** is your current edit. The lowercase **a** shortcut on Amp still switches only the gain pair.

- **z** opens on A and switches between A and B. Each switch mutes playback and stops the rhythm. Check levels before pressing **u** to listen. **m** mutes. Use ↑/↓ or PgUp/PgDn to review the changes from A to B.
- **Esc** returns to B muted. Editing, saving and recording are disabled during comparison. Your edits and undo history survive the comparison.
- Stop recording and wait for the write to finish before comparing. Turn off global bypass first. A different signal chain requires a muted stream restart. If preparation fails, your edited sound stays available.

When saving an edited Rig, **CHANGES** compares the current sound with the last load or successful save. It lists the active gain pair and each pair’s edits separately. Stage numbers refer to positions in the chain. Use ↑/↓ or PgUp/PgDn to scroll through changes while keeping the destination and save controls visible.

Amp shows why playback muted when space allows. After a focus or window-size interruption, check **Focus lost** or **Window too small**. Loading a tone or opening Save mutes playback. The result stays visible until the next key. If a load fails and the previous tone is restored, it stays muted. Press **u** when ready to resume.

With **Unsaved** edits, quitting, loading a full tone, removing the last stage or switching to an AI candidate that replaces edits opens a muted confirmation. Individual stage replacements keep the edit session. Library drafts have their own confirmation.

- **s Save** opens the usual save dialog. The requested action continues only after a successful save. Canceling the save, losing focus or shrinking below 38×10 cancels the pending action. An already confirmed write can still finish.
- **d Discard** continues without saving. **Esc** cancels and keeps your edits muted. Press **u** on Amp when ready to play again.
- **Ctrl+C** exits immediately without asking. Demo saves last only until exit, so the demo quit prompt offers discard and cancel.

- **n Amp** replaces just the amp NAM. Choose a capture from `model_dir` or **Open local .nam…**. The list includes all usable NAMs. Use Tab to select the target if the Rig has multiple amp stages. Unclassified NAMs are eligible too. Press Enter to apply muted or Esc to cancel. The pedal, Cab IR, Gate, EQ, gains and stage settings stay in place. Check whether the new capture already includes a cabinet and check levels before unmuting. Use **o Tones** to switch the entire sound.
- **c Cab IR** opens the WAV list. If the Rig has multiple cabinets, Tab selects the target stage. Choose a WAV to replace it or **Remove Cab IR** to remove that stage. Press Enter to apply muted. Other stages and current knob settings are kept. The Rig file stays unchanged until you save.
- **s Save** mutes and shows the loaded file. Press **y** to replace it, **a** for Save As or Esc to cancel. The file is rewritten from the Rig settings, so comments and formatting are lost. A changed, missing or symlinked file cannot be overwritten.
- **Shift+S Save As** creates a new file under the same rules as a standalone NAM save. After saving, the new copy becomes the active Rig and subsequent overwrites target it.

These controls apply to ordinary Amp sessions. In `--library`, use the [Library draft editor](docs/rig.md#build-a-rig).

### Place pedals before and after the amp

On Amp with a standalone NAM or a saved Rig, press **p Pedal**. Choose a pedal capture from `model_dir` or **Open local .nam…**. The list shows all usable NAMs. Use `a` to inspect a capture, `/` to search or F5 to rescan. Mute before typing. Stop recording and wait for the save to finish before applying a change.

- Choose **1 PRE** to append a pedal before the first amp or **2 POST** to append one after it. Select a NAM and press Enter. With no pedals, Enter defaults to PRE. With pedals loaded, `+` also opens PRE addition. The limit is eight stages including the amp and Cab IR.
- The usual order is **PRE pedals → Amp → POST pedals → Cab IR**. An unclassified NAM counts as an amp. POST includes consecutive pedal NAMs immediately after the first amp on its branch and stops before a cabinet or other stage.
- To replace, press **p**, use Tab to target a pedal, choose a NAM and press Enter. To move it, use `[` toward the input or `]` toward the output. Each key swaps it with the neighboring pedal or the adjacent amp and restarts muted. A pedal keeps its settings and cannot cross branches.
- Use **5** to toggle individual pedals. In **x Mix**, select a stage with ↑/↓, cycle through IN, OUT and MIX with Tab and adjust with ←/→.
- To remove the selected pedal, choose **Remove Pedal NAM** with End and press Enter. Esc cancels. Changes preserve the cabinet, Gate, EQ and gains and restart muted. Check silence and levels before unmuting.
- Adding a pedal to a standalone NAM creates an unsaved Rig. Keep any local trial capture in My Tones first if you want a managed copy. All referenced files must remain available. Press **s** to name the Rig. For a saved Rig, use **s** → **y** to overwrite or **Shift+S** to save a copy.

### Add a cabinet to a standalone NAM

In a standard `fretty tui` session, load a NAM with **o Tones** or start with `--model`. Check whether the capture already includes a cabinet before adding another. Amp starts without an IR.

1. Press **c Cab IR** on Amp. Select a WAV from `ir_dir` with ↑/↓ or choose **Open local .wav…** to enter an absolute path or a path relative to the working directory. Use `/` to search, `a` for details and F5 to rescan. Mute before typing.
2. Stop recording and wait for saving to finish. Press Enter to load or replace the cabinet. Amp mutes and prepares the NAM → Cab IR chain. Esc cancels preparation. Check silence and PRE at low volume before unmuting.
3. To return to the NAM alone, press `c`, choose **Remove Cab IR** and press Enter. Changes keep the loaded NAM, gain targets, Gate, EQ, bypass and tempo. Choosing another NAM or dry input clears the cabinet. No config is written.

Cab IRs must be 48 kHz mono or stereo WAVs (PCM16, PCM24 or float32), up to 4096 samples per channel and 1 MiB. The chooser uses the same session restrictions as Tones.

### Save the current Amp sound as a Rig

From a standalone NAM on Amp, press **s Save Rig**. This mutes the session. Check the chain, knobs and destination, type a new name and press Enter. Esc cancels before confirmation. Finish recording and wait for any recording save first.

- FretTTY writes a new file in `rig_dir` or the working directory if unset. The directory must exist. Choose `.toml` or `.json` (default). Save As refuses existing filenames.
- The Rig keeps the amp NAM, ordered pedal NAMs and optional Cab IR, each stage’s IN, OUT, MIX and bypass state, Gate, master EQ and both gain memories with the active selection. Global bypass and mute are temporary. The app stores rhythm settings separately from Rigs. The NAM role stays unknown because a standalone capture may already include a cabinet.
- Keep the original assets in place. The Rig stores relative references and SHA256 hashes. Saving fails if a loaded file changed. Saving leaves the current session muted and does not switch models.

Check the file offline with `fretty rig check --file /path/to/name.json`. See [Rigs and the library](docs/rig.md) for editing and recall.

### Start directly with a capture

1. Hear your dry input in [BYPASS](#play-through-your-own-hardware) first. Review the capture's distribution terms and save a compatible 48 kHz `.nam` locally yourself. Prefer one Full Rig with the cabinet included for your first listen. Use a cabinet IR later if you choose an amp-only capture.
2. Check the saved file offline, then start a muted session with that capture.

   ```sh
   ./bin/fretty model check --file "$HOME/Downloads/clean.nam"
   ./bin/fretty tui --model "$HOME/Downloads/clean.nam"
   ```

3. Follow the hardware checks above. Verify **Muted**, silence and PRE before pressing `u`. Press `m` to mute again. Dry and processed levels can differ.

Add `--file PATH` immediately after `tui` if you use an explicit device configuration. Relative `--model` paths start at your current working directory. The capture selection lasts for this session. For a dry start, run `tui` with `model_file` unset or empty.

### Keep a model in the Library

If `model_dir` is unset, use `./bin/fretty config paths` to find your device config. Create a `models` directory beside that file and set `model_dir = "models"` above `[audio]` in TOML. Press F5 in Library after editing the config to reload its paths and scan for files.

After trying **Open local .nam…**, mute and reopen Tones. Press **k** for **Keep in My Tones**. Fields are pre-filled from the file's metadata where possible; check the author, public TONE3000 tone page and terms against the original listing and confirm each one. Then choose Amp+Cab or Head once so the AI guide does not ask again. Review the destination and confirm. Keep requires an existing `model_dir` and all three fields. A name conflict gets a numbered filename. A changed file needs another trial. The saved copy becomes the selection and playback stays muted. The original file stays in place.

- For manual TONE3000 import, keep the download in its original folder until import. In an interactive terminal, run `./bin/fretty tone import FILE AUTHOR TONE3000_PAGE LICENSE` with the downloaded file, author, capture page and license as separate arguments. Import checks compatibility, records the SHA256 and provenance, and refuses to overwrite an existing file.
- For other sources, confirm that the distribution terms permit local use, keep the author, page, license and SHA256, then place the checked `.nam` in `models`.

To keep a chain of stages and settings, [create a saved Rig](docs/rig.md#make-a-saved-tone). For real input, run `./bin/fretty tui --rig /absolute/path/to/saved-rig.toml --library` with the absolute path to your saved Rig and repeat the muted startup checks. See the [Rig and Library guide](docs/rig.md) for roles and controls.

## Troubleshooting

- **No PRE** — check the cable, selected source and channel. **PRE clips** — reduce hardware gain. **POST clips** — lower output gain or stage levels.
- **No sound** — check the build, mute state, stereo sink and physical volume. Recheck exact device names after reconnecting.
- **PipeWire dropouts** have been heard in [hardware tests](docs/tui-meter-device-test.md). Try `./bin/fretty tui --block-frames 256` for one comparison with the same setup. This leaves the template at 128 frames. The server may negotiate different periods. The problem remains open.
- **Tested example** — ZOOM AMS-22 left input to Realtek ALC289 stereo speakers worked for [dry input](docs/pr1-5-device-test.md) and [NAM](docs/nam-device-test.md). Other hardware is unverified.

## Create your first tone with AI

[OpenCode で音作りを始める（日本語）](docs/opencode-ja.md) · MCP の登録、依頼文の例、NAM のロードと聴き比べ

For a new capture, ask for `tone_discover`, download the NAM yourself, then ask for `tone_downloads` to [try it without importing](docs/tone.md#i-need-a-model).

[Find tone candidates with AI](docs/tone.md) and compare settings on a synthetic riff. Set [style](docs/tone.md#choose-a-sound-or-genre) for two combinations of NAM input gain, EQ and Gate plus a flat reference. The default tools are read-only and silent. Model metadata may reach the host. With explicit staging approval, [prepare a local NAM](docs/tone.md#prepare-a-local-nam-in-one-request) with `tone_prepare` and open `fretty tui --ai` after the hardware checks. Press Enter to load muted and `w` to compare.

[Set up the host, copy a prompt or check your Library from the CLI](docs/tone.md).

## Guides

[Playing and recording](docs/playing.md) · [Rigs and library](docs/rig.md) · [MIDI](docs/midi.md) · [AI and MCP](docs/tone.md) · [Diagnostics and benchmarks](docs/bench.md) · [Architecture](docs/architecture.md)

[Contributing](CONTRIBUTING.md) · [Apache-2.0 code license](LICENSE). Models, IRs and external test assets have separate terms. No service affiliation or redistribution rights are implied.
