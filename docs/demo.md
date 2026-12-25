# Demo exercises

Run `make demo` from the source root for a [silent session](../README.md#try-without-audio). Alternatively, run `make build` and then `./bin/fretty tui --demo`. Demo Rigs stay in memory until you quit.

Press `u` to see POST move. Tab selects a gain, ←/→ adjusts it, `r` clears peaks and `m` mutes. Start each exercise with a fresh copy of the named tone. Press `o` and use ↑/↓ and Enter to select it. At 80×24 you can see the chain and [Amp controls](amp.md) together.

Each load or removal mutes the demo. Press `u` to resume the POST meter. These previews are visual only. No captures or impulse responses are loaded, and the meters keep using the same synthetic signal.

## Reproduce the README screenshot

Use a 112×28 terminal with the default theme and Auto density. Start the silent demo on **Sunset Crunch** and press `u`. The [Amp screenshot](images/amp-demo.png) shows one instant of the repeating synthetic input. The NOW readings change as the simulated note decays.

1. Follow the signal from Gold Drive through Ember 45 to the cabinet. Press `6` twice to switch the pedal off and back on. The demo changes the cards while the synthetic meter signal stays the same.
2. Press `1` through `5` to select Gate, GAIN, Bass, Middle and Treble from left to right. Press `m`, then ↑ to select INPUT. Press `=`, type `-3` and press Enter. Check the gain label. Press `0` while muted to restore 0 dB.
3. Press Ctrl+K, type `chn` and choose Chain. Press Esc to return. Try F12 to switch to Play, then F12 again to return to Amp.
4. Press Ctrl+G and change Density with ↓ then →. Esc discards the draft. Pressing `s` instead saves [preferences](amp.md#display-and-shortcut-preferences) across sessions, including live sessions. The exercises below use the default keys.

## Build a Rig from a standalone model

- Try `o` → Enter for **Ember 45.nam**, then `c` → Enter to add a Cab IR. Press `c` → ↓ → Enter to replace it, or `c` → End → Enter to remove it. Esc cancels. Cab changes keep your knob settings.
- Press **p Pedal** → ↓ → Enter to add **Silk Comp** before Ember 45. Repeat to replace it with **Red Boost**. Use `p` → End → Enter to remove it. The preview follows the selection.
- With a standalone NAM selected, adjust the knobs and press **s Save Rig**. Type a name and press Enter. Switch tones, then press `o` → End → Enter to recall the latest **SAVED** Rig. Demo saves stay in memory until you quit.

## Edit Sunset Crunch

### Try FX

On **Sunset Crunch**, press **F5** then → to enable Digital Delay. Press ↓ twice to select Time. Press Space twice to switch Delay off and on while keeping Time selected. While muted, press `=`, type `400` and press Enter. Press F5 again for Compressor and once more for Chorus. Each [effect](amp.md#digital-delay-compressor-and-chorus) has its own switch on the first row. The meters stay dry.

Press Esc to return to Amp. Use Shift+S to name a copy, then `o` → End → Enter to recall it. Press F5 to check that Delay is on at 400 ms. The copy lasts until you quit.

On Delay, try tapping Shift+T twice about half a second apart. While muted press `f` → `1` → `s` to save the effect, change Time, then press `f` → `1` → Enter to restore it. The [FX presets](amp.md#fx-presets) last for this demo session.

To try **Dotted Eighth**, press **f**, Right, **3**, then **d** to compare it with the current Delay. Press Enter to recall it. Press **a** to start [FX A/B](amp.md#fx-ab) and Space to switch Delay off on B. Look for `Dotted Eighth *`. Press **w** to see the [echo preview](amp.md#fx-graphs-and-differences), then **w** again to see Delay change from ON to OFF. Press **a** again to return to A with Delay on. The difference still reads from A to B. Press Esc to return to the editor.

Press **f**, **2**, **n**, type a name and press Enter to keep a copy in User slot 2. Press Delete followed by **y** to remove that copy. While still in the list, press **Ctrl+Z** to restore it.

### Route pedals

- Try a post-amp chain on **Sunset Crunch**. Press `p` → `2` → ↓ → Enter to put **Silk Comp** between Ember 45 and the Cab IR. Press `p` → `]` to move Gold Drive across the amp. Press `p` → `]` again to put Gold Drive after Silk Comp. Press `p` → `[` to move the first post pedal back before the amp.
- On **Sunset Crunch**, press `p` → `+` → ↓ → Enter to add **Silk Comp** after **Gold Drive**. Press `p` → Tab → `[` to move Silk Comp first. Press `6` → ↓ → Enter to bypass just Gold Drive. Use `x` to set each pedal’s gains and Mix. Save with Shift+S, then recall with `o` → End → Enter.

### Blend or bypass stages

- Press **x Mix** on **Sunset Crunch**. Press ↓ to select Amp, then Tab twice to reach MIX. Hold ← to blend in the dry signal. Press Shift+S to save a copy. Recall it with `o` → End → Enter and press `x` to check the values.
- Try `6` and `8` on **Sunset Crunch**. The pedal and cabinet turn gray. Press Shift+S to name a copy, then `o` → End → Enter to recall it with both stages off. Use `7` to toggle the amp.

### Replace the amp or cabinet

- On **Sunset Crunch**, press **n Amp** → ↓ → Enter to replace Ember 45 with **Pearl 22**. Gold Drive, the cabinet and the knob settings stay in place. Press `s` → `y` to overwrite the demo Rig or Shift+S to name a copy.

- Start with **Sunset Crunch** or select a **RIG** or **SAVED** row. Press `c` → ↓ → Enter to swap cabinets, adjust the knobs, then press `s` → `y` to overwrite the session copy. Try `c` → End → Enter to remove the cabinet, then Shift+S to save a different version. Reload either from **o Tones**. Quitting discards all demo edits.

## Guitar demo

**`make demo-guitar` can open real audio.** Use `make demo` for guaranteed silence. If either file below is missing, `make demo-guitar` lists missing files and starts the silent demo. It never downloads a model or writes an audio configuration.

For live guitar, complete the [hardware checks](../README.md#play-through-your-own-hardware) first. Prepare both files locally and keep them out of Git.

- Create `config.local.json` from [examples/config.json](../examples/config.json) if it does not already exist. Set the exact input and output device names and input channel. Leave `model_file` empty.
- Supply your own JCM800 SC20 capture at `models.local/jcm800-sc20.nam` for the [demo preset](../presets/demo.json).

With both files present, `make demo-guitar` opens the configured devices muted with the preset and 128-frame blocks. Check for silence before pressing `u`. Invalid settings or models still report errors. `make demo-riff` requires both files.

The guitar preset supports the same Amp editor as a standalone NAM. Use **Enter Chain** to edit the active path, **p** to add pedals, **n** to replace the amp and **c** to load a Cab IR. Set `model_dir`, `ir_dir` and `rig_dir` in your device config for local lists and Rig saves. Without these directories, use the local file options and save in the current directory. Only the silent fallback uses fictional models and in-memory saves.
