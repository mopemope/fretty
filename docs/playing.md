# Playing

After [muted startup](../README.md#play-through-your-own-hardware), Tab or ↑/↓ selects input or output. ←/→ changes it by 1 dB from −60 to +12. Press 0 for unity. The bars show recent peaks. Max and clip indicators persist until reset with r. Use a to alternate gain settings for the same NAM. Session edits expire on exit.

On the main Amp screen, switching to another window keeps the guitar and click playing. Press `m` before switching away if you want silence. Returning to the terminal never unmutes it. Shrinking the terminal below 38×10 still mutes audio.

Press t for the tuner. When live, you hear dry sound with gains. F6 cycles standard, Drop D and half-step down. Select strings with 1–6. F7/F8 change A4 within 430–450 Hz and F9 restores 440 Hz.

## Click

On Amp with real input, check silence and PRE at low volume, then press `u` to unmute and `k` to start. Press `k` again to stop. The silent demo, riff playback and Compare have no click. In Tones, `k` keeps a NAM. Close Tones to control the click.

| Key | Action |
|---|---|
| `u` then `k` | Unmute, then start the click |
| `k` | Toggle the click while live |
| `[` / `]` | Slower / faster by 1 BPM |
| `,` / `.` | Quieter / louder by 1 dB |

**Tempo and volume save automatically on exit.** The next live-input session restores both across amps and Rigs, with the click off and audio muted. No Rig save is needed. The file is `$XDG_STATE_HOME/fretty/click.json` (default `~/.local/state/fretty/click.json`).

- Without saved settings, the tempo starts at 120 BPM and the click uses the initial OUTPUT gain capped at 0 dB.
- Adjust tempo (40–240 BPM) and volume (−60 to +12 dB) even while muted. Leave Chain before changing tempo because the bracket keys move pedals there.
- `Beat 1/4` through `Beat 4/4` follow the audio processor. The first beat is accented. If the click is hard to hear, pause your playing and watch POST.
- Volume changes apply on the next beat and affect recordings too. OUTPUT and gain A/B affect only the guitar.
- Muting, shrinking below 38×10 or entering Tuner stops the click. Pressing `k` while muted leaves it off. Once live again, press `k` to restart on beat one.

## Recording

On the normal live screen with fixed bypass, NAM or Rig, tap v and wait for REC. Tap again to stop. The final stereo signal includes any click and is saved as 48 kHz 16-bit PCM under `$XDG_DATA_HOME/fretty/recordings` (default `~/.local/share/fretty/recordings`). The filesystem must support O_TMPFILE and hard links. Mute, focus loss, a terminal below minimum size, tuner, editing, exit or ten minutes stop recording. Check the save result. In the library v previews a Rig.

## Compare

For a repeated synthetic phrase, `bin/fretty tui --riff --compare first.nam second.nam` opens **real output** and starts muted. Use the same volume precautions. The comparison renders both models before playback and cannot log diagnostics.

## Listen to a saved take

Turn down the physical output volume first. In a Linux terminal with the cgo build, replace the filename with the one shown after saving.

```sh
fretty recording play --file "${XDG_DATA_HOME:-$HOME/.local/share}/fretty/recordings/TAKE.wav" --config config.local.json
```

Omit `--config PATH` to use normal config discovery. Check the displayed stereo sink before pressing **u** to play once at −18 dB. Playback starts muted and never opens the guitar input. Only explicitly requested FretTTY WAV files (48 kHz stereo PCM16, up to ten minutes) are supported. **m** stops and **q** quits. Terminal focus loss (when reported), input loss or an underrun ends playback. Run the command again to start over.
