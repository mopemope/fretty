# Playing and recording

[Start muted](../README.md#play-through-your-own-hardware) · [Levels](#levels-and-play-view) · [Tuner](#tuner) · [Click and drums](#click) · [Record](#recording) · [Reamp a DI](#reamp-a-di) · [Play a take](#listen-to-a-saved-take) · [Compare models](#compare)

## Levels and Play view

Check for silence and pluck softly while **Muted**. PRE shows the input before software gain. If PRE clips, lower the gain on the interface. Once the level is safe, press `u` to play. Watch POST for clipping at the final output. Press `m` to mute. This clears pending Cab and Room IR tails, delay repeats and any [Practice](practice.md) backing fade, even if you unmute quickly. NAM processing continues with silence while muted.

The wide display shows the current PRE level as **NO SIGNAL**, **Low**, **OK** or **Hot**. See [meter ranges](amp.md#navigation). If NOW has fallen but CLIP remains, check the held MAX before clearing it. [Simple meters](amp.md#display-and-shortcut-preferences) keep the bar and warnings while hiding the extra NOW number and scale.

The NOW bar runs from −60 to 0 dBFS. Cyan and green show the lower levels. Yellow starts at −6 dBFS and red indicates clipping. As the bar falls, a thin marker (▎) holds the MAX position until you press `r`. The MAX number and CLIP warning remain readable without color.

Show, Rig slots and the live Library list keep a short warning in the header. **CLIP PRE** takes priority over **CLIP POST**, followed by **Mix limited** when only the rhythm mix reached its ceiling. Return to Amp and press `r` to clear peaks. In [Practice](practice.md#controls), use `Shift+X` to clear peaks. Lowercase `x` raises the loop by a semitone and `r` resets it.

| On Amp | Action |
|---|---|
| Tab or ↑/↓ | Select INPUT or OUTPUT. |
| ←/→ | Adjust the selected gain by 1 dB (−60 to +12 dB). |
| `0` | Reset to 0 dB. If this raises a live gain, press again within two seconds. Another key cancels. |
| `1` | Select Gate threshold. Press Enter to toggle Gate. |
| `2` | Select [amp GAIN](amp.md#amp-gain). Adjust with ←/→ and toggle level trim with Enter. |
| `3` / `4` / `5` | Select Bass, Middle or Treble. Adjust with ←/→. |
| `6` / `7` / `8` | Toggle a pedal, amp or cabinet, or pick a stage when several share a key. |
| `a` | Alternate between two settings for INPUT, OUTPUT, amp GAIN and level trim. Save a Rig to keep both. |
| `j` | [Tone Down](pitch-shift.md) on Amp or Play. Cycle through −1 semitone, −2 semitones and off. |
| `r` | Clear held peaks and clip indicators. |
| F6 | Open [Show](performance.md) with a live Rig and Library. Mute before editing. |
| F7 / F8 / F9 | Recall Scene A / B / C on the current Rig in a live Library session. These shortcuts also work during recording. |
| Ctrl+← / Ctrl+→ | Load the previous / next [setlist song](performance.md#arrange-songs) in a live Library session. Wait for recording and saving to finish. |
| F12 | Switch to Play view for the model, beat, recording status and meters. Amp shortcuts still work. At 100×28 the performance view shows MIDI status and effect switches. With Show, A/B/C cards mark the matching scene and the next song includes its Rig when available. Use F12 again to return to Amp. After selecting a knob, Chain or Mix, F12 returns directly to Play. |
| Esc | Release a selected knob, then leave Play view. |
| `q` | Quit outside text entry. |

In the wide Play view, follow the tempo and highlighted beat while the rhythm runs. **COUNT IN** precedes the first numbered **BAR** when count-in is enabled. With a [setlist](performance.md#arrange-songs), **Next (locked)** keeps the upcoming song visible while recording or saving blocks song changes. Stop recording with `v` and wait for saving to finish before switching.

**Switching windows can leave the guitar and rhythm playing.** Press `m` first for silence. Amp, Play, Help on Amp and Rhythm continue playing in the background. Tones, Go to and Tuner mute on reported focus loss. Recording stops on focus loss even when the guitar stays live. Shrinking below 38×10 mutes audio. Returning to the terminal never unmutes it.

### Set Gate from your playing

With a live Rig on Amp or Play, finish recording, turn off global bypass and press **Ctrl+L**. Output stays muted throughout. Leave the guitar volume and interface gain fixed. The software cannot detect changes to physical knobs.

1. Damp the strings and press **Enter**. Stay quiet for two seconds.
2. Start playing soft, sustained notes. Press **Enter** and keep playing for two seconds.
3. Check the range. **Enter** enables Gate at the lowest suggested threshold. **Esc** cancels. Both leave output muted. Use **Ctrl+Z** to undo an edit.

The measurement uses levels after INPUT and the same two-sample confirmation as Gate. The suggested range leaves room for the 5 dB closing margin and soft attacks. Silence, unstable noise, clipping, overlapping levels or changes to software input settings can prevent a suggestion. No recording is saved. Check the sustain at low volume before saving the Rig.

## Tuner

Press `t` with real input. The tuner stops recording and rhythm. If unmuted, you hear dry guitar with the current gains. Press `t` again or Esc to return. The current session remembers your tuning and string across Rig switches. A song can select its own guide.

You can tune while muted. `u` turns on dry monitoring. If the display says **No signal**, check the input and channel. For **Signal too low**, pluck one string more firmly. For **No clear pitch**, mute the other strings and try again.

At 80×22 or larger, the tuner shows the target note, measured note and adjustment side by side in large characters. An up arrow means raise the pitch, a down arrow means lower it, and a check mark confirms stable tuning. A question mark means check the selected string or lock a target. Choose compact density to keep the small layout.

In Guide or with a string locked, **3/6** means three different strings have reached OK in this session. Wider layouts mark them with ✓. If a checked string stays 5 to under 100 cents off target for 160 ms, **Recheck** appears and the string returns to the unchecked list. A brief miss or playing another open string keeps the mark. Changing the tuning set or A4, or leaving Tuner, clears progress. Confirming the D2 shortcut checks the sixth string if the set uses D2 and clears its mark otherwise. Just outside the accepted range, **Fine tune ↑** or **↓** indicates which way to adjust.

The tuner checks for new readings about every 33 ms. The meters refresh every 100 ms. The detector reduces broadband noise before estimating pitch. This leaves the input meter and the sound you hear unchanged.

If you enter while recording, a successful save appears in the title for three seconds. Saving and failure notices stay visible until the status changes. Press `?` to scroll through the last recording paths and any error, including a failed half of a Mix+DI take.

Compare **Input** (the measured note) with **Target**. In chromatic mode the target is the nearest note. Near the midpoint between notes, lock a string to see which way to tune. In Guide, lock a string if the tuner cannot choose one. A bracketed string is the current target.

If the tuner shows an octave or a twelfth above the string you played, lock the string with `1`–`6` or use `d` for D2. When the waveform repeats more closely at twice or three times the detected period, the tuner can recover a weaker fundamental within a semitone of the locked target. A pure higher note still prompts you to check the string. Chromatic and Guide keep the original estimate.

- **In range** means the displayed pitch is within ±3 cents. **◆ OK** requires consecutive readings within that range for at least 160 ms. A missed pitch or a reading outside the range restarts the timer, even between screen updates. Changing the target or A4 also restarts it.
- **<** or **>** means the difference exceeds the ±50-cent scale. The gauge zooms to ±10 cents near the target. The OK threshold stays at ±3 cents. At 100 cents or more, check the string and tuning before adjusting it.
- **now** indicates clipping in the latest meter interval. **held** marks an earlier peak. Press `r` to clear peaks.

| Key | Action |
|---|---|
| F6 | Open the guide and cycle through Standard, Drop D, Half down, Full down, Drop C, Open G and DADGAD. |
| `z` | Toggle mute on entry (off by default). Enabling also mutes immediately. Leaving the tuner or disabling the option never unmutes. Use `u` explicitly. |
| `l` | Toggle compact or automatic layout. Compact display density always takes precedence. |
| `s` | Save A4, tuning, target mode and string, layout and mute preference to `$XDG_STATE_HOME/fretty/tuner.json` for future sessions. Step and check marks are temporary. |
| `d` | Lock just string 6 to D2. The set stays unchanged. For example, in Standard, pressing `6` afterwards targets E2 again. |
| `1`–`6` | Lock to one string in the current set. |
| `a` | Toggle **Step** for automatic string changes. From a numbered lock it keeps that string. Otherwise it locks the first unchecked string. After OK, damp the string for at least 160 ms to advance. Holding a note or losing pitch in a loud signal does not advance. Switch to Chromatic, Guide or the D2 shortcut, or leave Tuner, to turn Step off. |
| Tab | Lock the next unchecked string, going from 6 to 1 and wrapping around. From Chromatic, Guide or the D2 shortcut, start at 6 in the selected set. The target stays put when all six are checked. |
| Backspace | Clear the check marks and restart pitch confirmation without changing the target or A4. |
| `0` | Return to chromatic mode. |
| F7 / F8 / F9 | Lower or raise A4 within 430–450 Hz, or reset to 440 Hz. |

## Click

On Amp with real input, press **F10** while muted to check the click and drum volumes. Lower a high saved drum level before unmuting. Fast rolls and overlapping hits can peak higher than a steady backbeat. Lower the drum level if POST reaches the top or you see **Mix limited**.

Press **?** in Rhythm to review the keys. Esc closes the guide. Tab selects which volume to edit without switching playback. Use `,` and `.` to adjust it from −60 to +12 dB. Guitar OUTPUT and Gain A/B affect only the guitar.

After the [startup checks](../README.md#play-through-your-own-hardware), press `u`, then `k` for click or `d` for drums. Repeat the key to stop. Switching between click and drums starts on beat one. The filled dot marks the beat on Amp. Where space allows, `○●○○ 2/4` means beat two of four. Rhythm shows the current number in brackets, the bar number and a separate **COUNT IN** before bar one. In 4/4 and 3/4 the click accents beat one. In 6/8 the first and fourth eighth notes are accented. BPM always counts quarter notes. If it is hard to hear, pause your playing and watch POST.

| Key | On Amp or in Rhythm |
|---|---|
| F10 | Open or close Rhythm. |
| b in Rhythm | Cycle 4/4, 3/4 and 6/8 for click and Play. The click restarts on beat one. Changing meter stops drums, which require 4/4. |
| Shift+D | Next drum pattern. In Rhythm, ← and → step backward and forward. |
| j / l in Rhythm | Previous / next drum kit. |
| `[` / `]` | Slower / faster by 1 BPM. Leave Chain or the pedal picker first. |
| `{` / `}` | Slower / faster by 10 BPM. |
| `,` / `.` | Quieter / louder by 1 dB. Changes apply on the next hit and affect recordings. |

Outside Rhythm, the volume keys adjust the playing sound or the last sound selected when stopped (initially Click). In Tones, `k` keeps a NAM. Close Tones to control rhythm. The silent demo, riff playback and Compare have no rhythm controls.

### Set tempo and count-in

- **Type a tempo** in Rhythm (40–240 BPM) and press Enter. Esc cancels a pending number or returns to Amp. If focus loss or a small window interrupts a number, press Esc to dismiss the notice before using Amp shortcuts.
- **Practice a passage** with `h` to halve the current tempo or `x` to double it. Odd halves round up and results stay within 40–240 BPM. Press `r` to restore the tempo from when you opened Rhythm, even after several changes.
- **Tap Space** at least twice. FretTTY averages up to four intervals. Pause for two seconds to start a fresh estimate.
- **Press `c`** to toggle a one-bar count-in for the next drum start. The four clicks use the drum level. The guitar stays live and recording starts immediately, including the count-in. At equal gain settings the standalone click peaks about 1 dB above the count-in, whose downbeat peaks with the kick.

Muting, shrinking below 38×10 or entering Tuner stops the rhythm. After unmuting, press `k` or `d` to restart on beat one.

### Choose a drum pattern

In **F10 Rhythm**, use **← / →** to choose a 4/4 groove and **j / l** to choose its kit. Try **Funk 16** with **Dry** for short, distinct hits or **Blues 12** with **Warm** for a softer triplet feel. Changes take effect together on the next quarter note without cutting off ringing hits or restarting the bar. If a hit is still ringing at the switch, the incoming beat's first strike is capped at +9 dB to leave room for the tail. Changing tempo preserves pitch.

All five kits use [acoustic kick, snare and closed hi-hat recordings](../internal/dsp/drums/README.md). **Rock** pairs a low-tuned snare with a clear kick attack and a closed hat that rings briefly between strokes. **Dry** shortens the tails, **Warm** softens the highs, **Deep** lowers the tuning and **Bright** emphasizes the stick and beater. Light hits and ghost notes have progressively softer attacks and shorter tails. Each instrument cycles through three subtle tuning variations on successive hits. The timing stays on the grid.

At 18 rows or more, the 4/4 grid shows one bar of **Kick**, **Snare** and **Hat**. Each beat has four sixteenth notes or three triplet positions. Read `X` as accented, `x` as light, `g` as a ghost note and `·` as a rest. Brackets surround the current beat and `▼` follows the subdivision, including rests. **NEXT BEAT** means the grid still shows the groove you hear while the selected change waits. Stopping, counting in or playing the click leaves a static preview.

| Pattern | What you hear |
|---|---|
| Rock 8 | Eighth-note hats and kick on 1 and 3. |
| Rock 8 Heavy | Extra kicks on the offbeats after 1 and 3. |
| Rock 16 | Sixteenth-note hats. |
| Shuffle | The offbeat falls on the last triplet. |
| Half Time | A single snare on beat 3 with syncopated kicks. |
| Pocket | Kick pickups and an extra hat leading into the next bar. |
| Funk 16 | Sixteenth-note syncopation with ghost snares around the backbeat. |
| Four Floor | Kick on all four beats with hats between them. |
| Punk | Double-time backbeat with offbeat snares. |
| Train | A rolling snare with accents on 2 and 4. |
| Blues 12 | Three hat strokes per beat and a kick pickup into beat 3. |
| Jazz Swing | Light kicks with a skipping triplet figure on the hat. |
| Hard Rock | Quarter-note hats leave space for kick pickups and a backbeat on 2 and 4. |
| Gallop | An eighth and two sixteenths on the kick at beats 1 and 3. |
| One Drop | Accented offbeat hats with the only kick and snare together on 3. |
| Half Shuffle | Swung hats, a snare accent on 3 and soft ghost notes between strokes. |

For rhythm guitar, try **Hard Rock** with **Rock** at 110 BPM. Keep your strumming hand moving in eighths against the quarter-note hat. For palm muting, start **Gallop** with **Dry** at 90 BPM and follow the kick. Try **One Drop** with **Warm** at 80 BPM for offbeat chords, or **Half Shuffle** with **Deep** at 120 BPM to practice triplet phrasing.

### Saved rhythm settings

**Mix limited** means the sum of guitar and rhythm hit the mix ceiling on at least one channel. Lower the click or drum level in F10. PRE and POST clip warnings take priority. Press `r` to clear the held readings.

Meter, tempo, both volumes, pattern, kit and count-in save automatically on exit across amps and Rigs. The file is `$XDG_STATE_HOME/fretty/click.json` (default `~/.local/state/fretty/click.json`). New sessions start muted with both rhythms stopped.

Older settings without a kit select Rock. Without saved settings, the pattern is Rock 8 at 120 BPM, count-in is off and both volumes start at the initial OUTPUT gain capped at 0 dB. A previously saved shared level initializes both volumes.

## Recording

1. On Amp with real input, unmute and press `v`. Wait for **REC**. Recording works with dry input, a NAM or a Rig. In a live `--library` session, close the Library browser first. MIDI is optional.
2. Press `v` again to stop. Outside text entry, **v** also stops recording in Tones, Go to, Help, Rhythm and Settings. In the **Ctrl+K** command search or **=** number prompt, **v** still stops recording while unmuted. In Library, `v` previews a Rig. With MIDI, use [CC 87 in Play](midi.md#play-footswitches).
3. Check the save result. The WAV contains the final stereo output, including rhythm, at 48 kHz and 16 bits per sample.

The Record result in **Ctrl+K** shows the shortcut. To start recording, close the search with **Esc**, return to Amp and unmute first.

On Amp, `e`, F5 and `t` stop recording when they open an editor or Tuner. Go to shows the warning before you confirm. Wait until saving finishes before saving a Rig or opening Practice, Show or Rig slots.

In Tones or Help, pressing `m` to type a search mutes audio and stops the take. Press Esc to cancel the prompt and keep recording. Opening the Library also stops the take. Its header shows saving, success or failure.

Recording stops on mute, focus loss, a window below 38×10, entering Rig edit, FX, Tuner or Library, quitting or reaching the time limit. The limit is ten minutes for stereo alone and 30 seconds for any take that includes DI. Files go to `$XDG_DATA_HOME/fretty/recordings` (default `~/.local/share/fretty/recordings`). The filesystem must support `O_TMPFILE` and hard links. Recording refuses that folder when it lies inside the current directory or an asset folder. With the default location, starting FretTTY from `~` therefore cannot record: start it from another folder or set `XDG_DATA_HOME`. `fretty recording list` works from any folder.

For both files in one take, start with **Alt+V**, wait for **REC Mix+DI** and stop with **v**. The stereo mix and dry mono input share a 30-second limit and identical frame boundaries. Look for the same filename stem with `.wav` and `.di.wav`. If only one file is published, the status line identifies which one was saved. Press **?** on Amp, Play or Tuner to scroll through the saved paths and any error.

## Reamp a DI

On Amp, **Shift+V** starts a separate dry take wherever normal recording is available. Wait for **REC DI**, play a phrase, then press **v** to stop. Leave a little silence for the decay. The normal stop conditions apply, with a 30-second limit. The file ends in `.di.wav` and contains the selected mono input at 48 kHz float32, before software gain, effects and rhythm. The normal **v** recording still captures the stereo mix. Only one take can run at a time.

### Choose takes and Rigs in one session

Run `fretty recording compare` in a terminal, optionally with `--config PATH`. The picker and measurements work offline, even without cgo. The picker never records, uploads, writes rendered WAVs, edits a Rig or changes the DI selected for external tools.

1. Use ↑/↓ to select a recording. Files with the same stem appear together. **Mix only** has no dry signal. **DI only** and **Length mismatch** allow reamping the DI but cannot supply an aligned Mix reference. Set the tempo for synced delay with **[** and **]** before pressing **Enter**. The range is 40–240 BPM, starting at the saved rhythm tempo or 120 BPM.
2. Choose a saved Rig with ↑/↓ and **Enter**. The picker scans `rig_dir`, or just the current directory if unset. It renders A at 1× with the saved gains. Select another Rig to render B. Further selections replace only B. To change A, press **r** to rescan and select the take again.
3. Compare integrated LUFS, estimated true peak and the count of full-scale samples across both channels before playback trim. A dash means a measurement is unavailable. Low, mid and high differences remove overall RMS gain. They compare B against A on the same performance.
4. For **Mix + DI**, **m** in the picker toggles the paired Mix as the [reference WAV](tone.md#match-a-reference-wav). Each Rig is scored against that target using band balance and crest factor. Smaller distances indicate closer measurements. Use at least 250 ms of audible, unclipped guitar. Drums, click, room effects, clipping and loop-edge fades can affect the result. A difference in performance or recording conditions can change these values even with identical EQ. The Mix affects measurements only. Playback still uses the rendered Rigs.

On short screens the picker keeps the A/B names, selection and controls visible down to 40×10. With a DI selected and Blind off, press **Tab** or **Shift+Tab** to see the measurements and the highlighted Rig path. Scroll with ↑/↓ or Page Up/Down. **Tab** or **Esc** returns to the same selection.

**Esc** cancels pending work or returns from Rig selection to the take list. Reported focus loss also cancels pending work. If a selected recording, Rig or asset changes, press **r** and select again. Press **q** to quit without opening audio.

### Listen from the picker

Follow the [hardware checks](../README.md#play-through-your-own-hardware) before pressing **p** or **e**. Playback requires Linux with cgo and a device configuration with an empty `model_file`.

1. You can listen to A alone. With two Rigs, **l** toggles loudness matching and **b** toggles blind comparison. Enable both to [record a preference](#personal-tone-profile).
2. Press **p** to open real stereo output. Playback starts muted at −18 dB. Press **u** to loop, **c** to switch between two Rigs, or **m** to mute. The next **u** restarts the loop.
3. Press **q** to return to the picker with the same DI and Rigs. Turn Blind off with **b** if needed, then choose another Rig to replace B. Press **p** to listen again or **q** to quit.

### Edit a Rig over a DI loop

After the [hardware checks](../README.md#play-through-your-own-hardware), turn down the volume. In `fretty recording compare`, select a DI and Rig A, then press **e** before selecting B. Or start the editor directly with a local mono 48 kHz WAV (PCM16, PCM24 or float32, 10 ms to 30 seconds).

~~~sh
fretty tui --reamp /path/take.di.wav clean.toml --edit --bpm 90
~~~

The editor opens **real stereo output only**, muted. Use Linux with cgo and leave `model_file` empty. The optional final `--bpm` overrides the saved rhythm tempo for synced delay.

1. Press **u** and adjust [Amp controls and FX](amp.md). The DI loops through the live Rig at 1×. **m** or reported focus loss mutes and rewinds. POST shows the level before the fixed −18 dB monitor attenuation. Watch POST when boosting gain.
2. With unsaved changes, press **z** on Amp to mute and render A (last load or save) and B (edits). On screens at least 56×14, check pre-trim LUFS, estimated true peaks, clip counts and the RMS-normalized low/mid/high difference when available. Both sides use the same DI and tempo.
3. Press **u**, then **z** to crossfade at the same position. Matching only attenuates. If LUFS is unavailable the screen shows the common peak trim. A silent or invalid render leaves the editor muted with edits intact.
4. **Esc** returns muted to the edits. Use normal Undo, **s** to save or **Shift+S** for Save As. Neither the comparison trims nor monitor attenuation are saved. Quit the editor to rescan the picker.

During editing the dry take fades over 5 ms at each edge and the effects continue across loops. The A/B renders use the same output edge fades and fixed length as saved-Rig comparisons, so delay and reverb tails can differ. No device room, recording, rhythm playback or live input runs in this mode.

### Choose paths on the command line

Find the absolute path with `fretty recording list`. You can use the DI for [offline measurement](rig.md#compare-rigs-and-nam-oversampling) or listen through one or two saved Rigs. Replace the example paths below. To specify the device configuration, put `--file PATH` before `--reamp`. For listening, follow the [startup checks](../README.md#play-through-your-own-hardware), turn the volume down and leave `model_file` empty. Each TUI command opens **real stereo output only** and starts muted at −18 dB.

~~~sh
fretty tui --reamp /path/take.di.wav clean.toml
fretty tui --reamp /path/take.di.wav clean.toml lead.toml --match-loudness --blind --bpm 90
~~~

- Press **u** to loop the entire take. **c** crossfades between two Rigs at the same position. **m** mutes and the next **u** starts from the beginning. Use ←/→ for output and **q** to quit.
- **--match-loudness** attenuates the rendered loops to a common integrated LUFS target, accounting for estimated true peaks. It needs measurable audio in both loops (at least 400 ms). Without it, common attenuation protects peaks and keeps the level difference. Output gain applies afterwards.
- **--blind** randomizes A/B per launch and hides names and trim values until **Enter** reveals them. Both options are independent and require two Rigs.
- To hear delay and reverb after the take, add `--tail-ms 2000` at the end, before any `--bpm`. This adds 0–5000 ms of silent input per loop and also works after `--edit`. Loop matching includes the extension. For separate measurements and an unfaded file, use [offline render](rig.md#render-a-di-to-wav).
- For tempo-synced delay, put `--bpm N` last (40–240). Without it, reamp uses the saved rhythm tempo for synced delay. [Offline Rig comparison](rig.md#compare-rigs-and-nam-oversampling) defaults to 120 BPM. Set the same tempo explicitly in both commands to compare results.
- The loops use saved Rig settings and the configured NAM input reference at 1× with a 5 ms fade at each edge. Device room and rhythm are excluded. By default each loop ends at the end of the DI, including recorded silence. Restart the command to try different settings. No Rig changes or processed files are saved.

### Blind Rig tournament

Use 3–8 different saved Rigs on one local DI. Follow the [hardware checks](../README.md#play-through-your-own-hardware), leave `model_file` empty and start with low volume. This opens **real stereo output only**, muted at −18 dB.

~~~sh
fretty tui --reamp /path/take.di.wav clean.toml crunch.toml lead.toml --tournament --tail-ms 500 --bpm 90
~~~

Each Rig renders once. All entrants share one attenuation-only LUFS target that accounts for true peaks. Use at least 400 ms of audible material. If any Rig fails to render or match, the entire comparison stops before opening output. Eight 30-second takes with five seconds of tails need about 103 MiB for the stereo loops alone. The optional tail and BPM flags follow `--tournament` in that order. Blind and loudness matching are automatic.

1. Press **u** to start each match. Use **c** to crossfade at the same position. Keep the output level fixed. Listen for at least 400 ms of non-silent blocks on each side, excluding crossfades.
2. Select the winner with **c**, then press **f** to mute. **Space** advances without saving. **y** advances and records the preference in your [profile](#personal-tone-profile) when there is a measurable difference. A write failure keeps the same pair for retry. **n** cancels the decision.
3. Only the final ranking reveals the names. Brackets are randomized, with first-round byes when needed. Rigs eliminated in the same round tie. Numbers in brackets identify the original Rig arguments. **q** exits early or closes the results. Any confirmed profile saves remain.

## Personal Tone Profile

After the [hardware checks](../README.md#play-through-your-own-hardware), start a two-Rig comparison in either of these ways.

- In [`fretty recording compare`](#listen-from-the-picker), turn on **l** (Match LUFS) and **b** (Blind), then press **p**.
- With [`fretty tui --reamp`](#choose-paths-on-the-command-line), include both `--match-loudness` and `--blind`.

Each playback session randomizes the order. Press **u** to start. Listen at the same output setting. Use **c** to switch. The profile needs at least 400 ms of non-silent playback blocks on each side, excluding crossfades.

Before revealing names, select the side you prefer and press **f**. Playback mutes and the screen asks you to confirm the selected side. **y** records that choice and reveals both Rigs. **n** or **Esc** cancels and stays muted. **Enter** outside confirmation reveals without saving. You can save one choice per playback session. In the picker workflow, **q** returns to the picker and **p** starts a new session. If saving fails, you can retry while still blind.

~~~sh
fretty profile show
fretty profile show --json
fretty profile undo
~~~

`undo` removes the latest choice. To delete the whole profile, use `fretty profile clear --yes`. These commands do not open audio.

The profile compares the selected stereo loop with the other loop after randomization and listening trims. For each of low, mid and high it removes the overall RMS difference from the band difference (250 Hz and 3 kHz splits). Crest measures peak relative to RMS. A difference under 0.5 dB in either direction is ignored for that metric. If all four are ignored, the choice is skipped. Only the four directions are stored per choice, without names, audio or paths, in `$XDG_STATE_HOME/fretty/tone-profile.json` (default `~/.local/state/fretty/tone-profile.json`). The latest 100 choices are retained across libraries.

A trend needs at least three counted comparisons for that metric and at least two thirds in one direction. Otherwise it is `insufficient` or `mixed`. These are observations about the pairs you chose. Multiple differences can move together. Try one small EQ suggestion at a time and check by ear. Nothing changes automatically. See [optional MCP access](tone.md#personal-tone-profile).

## Listen to a saved take

Run `fretty recording list` offline to see durations and absolute paths for the ten newest files by UTC filename. A Mix + DI pair counts as two files. Use `--limit 3` for just three (1–100). The list checks headers of private, single-link files with their original filename format and scans up to 4096 directory entries. It never starts playback.

Turn down the physical output volume. In a Linux terminal with the audio build, replace `TAKE.wav` with the saved filename.

```sh
fretty recording play --file "${XDG_DATA_HOME:-$HOME/.local/share}/fretty/recordings/TAKE.wav"
```

Append `--config PATH` for a specific device configuration. Playback opens only the stereo output and starts muted. Wait for the **Muted** prompt and check the displayed output. Press lowercase **u** alone, without Enter, to play once at −18 dB. Only FretTTY mix WAV files (48 kHz stereo PCM16, up to ten minutes) are supported.

**m**, **q**, Enter or another unrelated key ends the command. Reported focus loss, input loss or a buffer underrun ends playback. Run the command again to start over.

## Compare

To compare two NAM models on a repeated synthetic phrase, follow the [hardware checks](../README.md#play-through-your-own-hardware) and turn the physical volume down. The following command opens **real output** and starts muted.

```sh
fretty tui --riff --compare first.nam second.nam
```

Press `u` to start, `c` to switch models, ←/→ to adjust output and `m` to mute. Press `0` to reset OUTPUT to 0 dB. When this raises a live gain, press it again within two seconds. Esc quits Compare. Both models render before playback. Diagnostics are unavailable in this mode.

The first model or factor is A and the second is B. After muting, `u` restarts the phrase from the beginning.

By default the original riff plays with a common peak trim that preserves the models' level difference. Append either or both options after the two filenames.

- `--extended` plays soft and hard picks, a palm mute and a bright note for half a second each, followed by a strummed G chord for 1.25 seconds and 0.75 seconds of silence. The screen shows the current section.
- `--match-rms` measures the output of each model over the phrase before the loop fades, excluding its mean. It attenuates to equal AC RMS while keeping both sample peaks at or below unity. **RMS trim** shows the selected model's attenuation. Silent and constant tracks cannot be matched. Equal RMS can still sound different in loudness. Only the comparison loops change.

To compare two oversampling factors on a single capture, use the same hardware checks and leave `model_file` empty. This command also opens **real output** and starts muted.

```sh
fretty tui --riff --compare-factors amp.nam 1 2 --extended
```

Choose two different factors from 1, 2 and 4. Both loops use the same file hash, compensate for the FIR delay and match AC RMS automatically. Press `c` to switch between the labeled factors. The optional `--extended` selects the phrase described above. Both loops render before playback, so this comparison does not measure live processing load.

For a device-free test of a complete Rig use [rig check --sound](rig.md#offline-sound-check).
