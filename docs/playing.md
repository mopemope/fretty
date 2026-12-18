# Playing

After [muted startup](../README.md#play-through-your-own-hardware), Tab or ↑/↓ selects input or output. ←/→ changes it by 1 dB from −60 to +12. Press 0 for unity. The bars show recent peaks. Max and clip indicators persist until reset with r. Use a to alternate gain settings for the same NAM. Session edits expire on exit.

Press t for the tuner. When live, you hear dry sound with gains. F6 cycles standard, Drop D and half-step down. Select strings with 1–6. F7/F8 change A4 within 430–450 Hz and F9 restores 440 Hz. For live practice k toggles a 4/4 click and [ and ] change tempo from 40 to 240 BPM.

On the normal live screen with fixed bypass, NAM or Rig, tap v and wait for REC. Tap again to stop. The final stereo signal includes any click and is saved as 48 kHz 16-bit PCM under `$XDG_DATA_HOME/fretty/recordings` (default `~/.local/share/fretty/recordings`). The filesystem must support O_TMPFILE and hard links. Mute, focus loss, a terminal below minimum size, tuner, editing, exit or ten minutes stop recording. Check the save result. In the library v previews a Rig.

For a repeated synthetic phrase, `bin/fretty tui --riff --compare first.nam second.nam` opens **real output** and starts muted. Use the same volume precautions. The comparison renders both models before playback and cannot log diagnostics.

## Listen to a saved take

Turn down the physical output volume first. In a Linux terminal with the cgo build, replace the filename with the one shown after saving.

```sh
fretty recording play --file "${XDG_DATA_HOME:-$HOME/.local/share}/fretty/recordings/TAKE.wav" --config config.local.json
```

Omit `--config PATH` to use normal config discovery. Check the displayed stereo sink before pressing **u** to play once at −18 dB. Playback starts muted and never opens the guitar input. Only explicitly requested FretTTY WAV files (48 kHz stereo PCM16, up to ten minutes) are supported. **m** stops and **q** quits. Terminal focus loss (when reported), input loss or an underrun ends playback. Run the command again to start over.
