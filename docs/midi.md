# Linux MIDI

After [Rig setup](rig.md#files-and-playback), append `--midi DEVICE` immediately after `--library [DIR]` and before oversampling, block size or diagnostics. This opens real audio and the specified ALSA RawMIDI input. Channel 1 is the default. Select channels 1–16 in MIDI Learn. Omit the flag to leave MIDI closed. Start at low volume. MIDI cannot unmute. If the device cannot be opened or stops delivering input, Library shows **MIDI unavailable** and playback continues without MIDI. Reconnect the device and restart FretTTY to use it again.

| Message | Action |
|---|---|
| PC 0–127 | Select a Rig by zero-based startup path order, ignoring filters. New saves append. |
| CC 80 / 81 | Next / previous with wrap at values ≥64 |
| CC 64 | Tuner on at ≥64, off below |
| CC 20–27 | Enable stages 1–8 at ≥64, bypass below |
| CC 7 / 11 | Output / input gain from −60 to +12 dB |

The reader wakes on input and processes up to 256 bytes per 5 ms window. Switch presses, releases, expression values and Program Changes stay in wire order.

During Program Change preparation the last valid PC or next/previous selection wins. Press m to cancel. Fades, manual library editing, preview, focus loss and undersized terminals suppress MIDI. Device and mappings stay outside Rig files.

While searching Help, new MIDI commands are ignored. Releasing a learned momentary switch still ends the held effect. If the device disconnects during MIDI Learn, the pending assignment is canceled. Reconnect and restart before learning again.

## Output pedal

By default the pedal sets the output directly. Add either or both options immediately after `--midi DEVICE`, in the order shown. They apply to CC 7 or the learned Output control for this session.

- `--midi-pickup` waits for the pedal to reach or cross the current output before taking control. After a scene, Rig or keyboard change, follow the ↑ or ↓ prompt in Play. If the output is outside the pedal range, use the keyboard to bring it into range or change the learned range.
- `--midi-max-db -6` caps output pedal requests at −6 dB. Choose an integer from −60 to +12. With Pick-Up enabled, keep the cap within the learned range so the pedal can reach the target.

The cap only affects output expression messages. Input gain, scene recall, keyboard edits and the audio signal itself remain uncapped by this option.

## MIDI Learn

1. On Amp or Play, press **F6** and Shift+Tab to open MIDI Learn in [Show](performance.md). Press **m** to mute. Use **[** and **]** to change the input channel for all assignments.
2. Choose an action with ↑/↓. Press Enter and operate the pedal. The next CC from 0 through 119 on that channel is offered for assignment. For **PC to current Rig**, send a Program Change from 0 through 127 instead. This binds the saved Rig revision, independent of the current scene.
3. Check the number and any control being replaced. Press **y** to confirm or Esc to cancel. Release the pedal before returning to Amp. A custom CC takes priority over the default action on that number. The remapped action stops listening to its original CC.
4. To remove a mapping, select it and press Delete, then **y**. End jumps to the last assigned program if any. Removing a PC assignment restores selection by library order.

For Input and Output, the default learned range is −30 to 0 dB. Adjust the minimum with ←/→ and the maximum with −/+. Check both pedal positions at low volume.

For **Delay Mix**, **Chorus Mix**, **Chorus Depth**, **Tremolo Depth** and **Drive Mix**, learn a continuous CC and set the low and high percentages with the same keys. The initial range is 0–50%. Enable the effect separately. Pedal motion leaves disabled effects and the mute state unchanged. Drive Mix respects the live gain interlock. With a momentary Compressor mapping and nonzero Makeup, turn Compressor off before adjusting Drive Mix so a pedal release can always turn it off safely. If a gain change is still settling, move the pedal again after it settles.

**Amp Gain** drives the NAM selected by the GAIN knob, from −12 to 0 dB initially. The editable limits are −12 and +12 dB. The pedal leaves global INPUT and OUTPUT unchanged and skips bypassed stages. Check POST and leave headroom before raising the upper limit.

Press **t** to change switch mode. A high value is 64 or greater.

| Action | Momentary | Toggle |
|---|---|---|
| Stage, Delay, Compressor, Chorus, Tremolo, Tuner | On while held, off on release | Flip on each high edge |
| Scene, song, Rig, Play footswitch | Trigger on a high edge | Trigger on alternating high and low edges from a latching pedal |

Assign **Scene A**, **Scene B** or **Scene C** to recall a [scene](performance.md#build-three-sounds-for-one-rig) on the current Rig, just like F7–F9. The selected Gain A/B side stays selected. **Next song** and **Previous song** follow the [setlist](performance.md#arrange-songs). An in-place scene change can replace unsaved edits immediately. The [checks for unsaved Rig changes](performance.md#when-a-song-switch-stops) apply when a song reloads or replaces the Rig. A failed load leaves the song position, tempo and tuner guide unchanged.

The six Play actions below still require Play. Learning a pedal never grants permission to unmute. Mappings and channel are saved with the local show.

## Play footswitches

[Assign up to three Rigs](rig.md#rig-slots) with F11 in Library. Return to Amp and press **F12**. Set momentary switches to send 127 when pressed and 0 on release. Each action fires once on crossing from below 64 to 64 or higher. Release before pressing again.

| Default CC | Play action |
|---|---|
| CC 82 / 83 / 84 | Apply Rig slot 1 / 2 / 3 like F2 / F3 / F4 |
| CC 85 | Start or stop drums |
| CC 86 | Start or stop click |
| CC 87 | Start or stop [stereo recording](playing.md#recording) |

The six switches act only on the Play screen. Close menus, Help, Tuner and Rhythm first. Unmute manually before starting rhythm or recording. Selecting the other rhythm switches to it. Check **REC** before playing. On Amp, `v` also controls recording with or without MIDI. Inside Library, `v` still previews a Rig.

Stop recording and wait for saving to finish before a Rig change. Slot recall and MIDI Rig changes are ignored while a take is busy. Entering Library or Tuner stops recording. A [live Rig change](rig.md#rig-slots) keeps the rhythm playing. If the fade is unavailable during accompaniment, the previous Rig stays live. Press `m` and retry for a muted switch.
