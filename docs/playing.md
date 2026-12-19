# Playing

After [muted startup](../README.md#play-through-your-own-hardware), Tab or ↑/↓ selects input or output. ←/→ changes it by 1 dB from −60 to +12. Press `0` for unity (0 dB). To raise a live INPUT or OUTPUT this way, tap `0` twice within two seconds. Any other key cancels confirmation. The bars show recent peaks. Max and clip indicators persist until reset with r. Use a to alternate gain settings for the same NAM. Session edits expire on exit.

Press **F12** on Amp to hide the editing rows and focus on the model, beat, recording and meters. The usual Amp keys still work. Esc leaves a selected knob first, then Play view. Press `q` to quit.

On the main Amp screen, switching to another window keeps the guitar and selected rhythm playing. Press `m` before switching away if you want silence. This also applies to Play, Help on Amp and Rhythm. Tones, Go to and Tuner mute on reported focus loss. Recording stops on focus loss even if the guitar stays live. Returning to the terminal never unmutes it. Shrinking the terminal below 38×10 still mutes audio.

Press t for the tuner. When live, you hear dry sound with gains. F6 cycles standard, Drop D and half-step down. Select strings with 1–6. Reopening the tuner on the same Amp remembers the tuning and string. Press `0` for chromatic mode. F7/F8 change A4 within 430–450 Hz and F9 restores 440 Hz.

## Click

On Amp with real input, check silence and PRE at low volume, then press `u` to unmute and choose `k` for the click or `d` for rock drums. Press the same key again to stop. The other key switches sounds and starts on beat one. The silent demo, riff playback and Compare have neither rhythm. In Tones, `k` keeps a NAM. Close Tones to control the rhythm.

Press **Shift+D** to cycle through four 4/4 patterns using the same [acoustic drum samples](../internal/dsp/drums/README.md). A live change takes effect on the next quarter note, keeping your place in the bar. The snare stays on 2 and 4. Rock 8 plays eighth-note hats with kick on 1 and 3. Rock 8 Heavy adds kicks on the offbeats after 1 and 3. Rock 16 doubles the hat rate. Shuffle delays the offbeat to the last triplet. Changing BPM preserves pitch.

**F10 Rhythm** opens the controls on Amp. Choose a pattern with ←/→, type 40–240 and press Enter, or tap Space at least twice in time. The tempo follows the last four intervals. Pause longer than 1.5 seconds to start tapping again. Esc cancels a pending number or returns to Amp. Bracket keys in Rhythm always control tempo.

Press `c` in Rhythm for a one-bar count-in before the next drum start. Four clicks precede the drums at the drum volume. This leaves the guitar live and does not delay recording. Count-in defaults to off. Recordings include the count-in when it plays.

| Key | Action |
|---|---|
| `u` then `k` | Unmute, then start the click |
| `k` | Toggle the click while live |
| `d` | Toggle the selected drums while live |
| Shift+D | Next pattern |
| F10 | Open or close Rhythm |
| `{` / `}` | Slower / faster by 10 BPM |
| `[` / `]` | Slower / faster by 1 BPM |
| `,` / `.` | Quieter / louder by 1 dB |

Use `,` and `.` to adjust the sound playing, or the last sound selected when stopped (initially Click). Open F10 and press **Tab** to move the brackets between Click and Drums. Adjust either level while muted or while the other sound plays. Closing F10 returns the volume keys to the current sound. Guitar OUTPUT is independent.

**Tempo, both volumes, drum pattern and count-in save automatically on exit.** The next live-input session restores them across amps and Rigs, with both rhythms off and audio muted. No Rig save is needed. The file is `$XDG_STATE_HOME/fretty/click.json` (default `~/.local/state/fretty/click.json`).

- Without saved settings, the tempo starts at 120 BPM and both levels start at the initial OUTPUT gain capped at 0 dB. A previously saved shared level initializes both volumes.
- Adjust tempo (40–240 BPM) and volume (−60 to +12 dB) even while muted. Leave Chain before changing tempo because the bracket keys move pedals there.
- The click now lasts 20 ms with the same peak level. Drums and the count-in have 12 dB more gain than before. If you saved a high drum level, lower it in F10 while muted before playing. At equal settings the standalone click peaks about 3.5 dB above the count-in.
- The filled dot in `●○○○` marks the current beat. The click accents the first beat. If the click is hard to hear, pause your playing and watch POST.
- Volume changes apply on the next hit and affect recordings too. OUTPUT and gain A/B affect only the guitar.
- Muting, shrinking below 38×10 or entering Tuner stops both rhythms. Neither key starts playback while muted. Once live again, press `k` or `d` to restart on beat one.

## Recording

On the normal live screen with fixed bypass, NAM or Rig, tap v and wait for REC. Tap again to stop, including from Tones, Go to, Help or Rhythm outside text entry. The final stereo signal includes any click or drums and is saved as 48 kHz 16-bit PCM under `$XDG_DATA_HOME/fretty/recordings` (default `~/.local/share/fretty/recordings`). The filesystem must support O_TMPFILE and hard links. Mute, focus loss, a terminal below minimum size, tuner, editing, exit or ten minutes stop recording. Check the save result. With `--library --midi`, Amp also supports recording. Use [CC 87 in Play](midi.md#play-footswitches) or `v` on Amp. Opening Library stops the take. Inside Library, `v` previews a Rig.

## Compare

For a repeated synthetic phrase, `bin/fretty tui --riff --compare first.nam second.nam` opens **real output** and starts muted. Use the same volume precautions. The comparison renders both models before playback and cannot log diagnostics.

## Listen to a saved take

Turn down the physical output volume first. In a Linux terminal with the cgo build, replace the filename with the one shown after saving.

```sh
fretty recording play --file "${XDG_DATA_HOME:-$HOME/.local/share}/fretty/recordings/TAKE.wav" --config config.local.json
```

Omit `--config PATH` to use normal config discovery. Check the displayed stereo sink before pressing **u** to play once at −18 dB. Playback starts muted and never opens the guitar input. Only explicitly requested FretTTY WAV files (48 kHz stereo PCM16, up to ten minutes) are supported. **m** stops and **q** quits. Terminal focus loss (when reported), input loss or an underrun ends playback. Run the command again to start over.
