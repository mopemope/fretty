# Linux MIDI

After [Rig setup](rig.md#files-and-playback), append `--midi DEVICE` immediately after `--library [DIR]` and before oversampling, block size or diagnostics. This opens real audio and the specified ALSA RawMIDI input on channel 1. Omit the flag to leave MIDI closed. Start at low volume. MIDI cannot unmute. If the device cannot be opened or stops delivering input, Library shows **MIDI unavailable** and playback continues without MIDI. Reconnect the device and restart FretTTY to use it again.

| Message | Action |
|---|---|
| PC 0–127 | Select a Rig by zero-based startup path order, ignoring filters. New saves append. |
| CC 80 / 81 | Next / previous with wrap at values ≥64 |
| CC 64 | Tuner on at ≥64, off below |
| CC 20–27 | Enable stages 1–8 at ≥64, bypass below |
| CC 7 / 11 | Output / input gain from −60 to +12 dB |

During Program Change preparation the last valid PC or next/previous selection wins. Press m to cancel. Fades, manual library editing, preview, focus loss and undersized terminals suppress MIDI. Device and mappings stay outside Rig files.

## Play footswitches

[Assign up to three Rigs](rig.md#rig-slots) with F11 in Library. Return to Amp and press **F12**. Set momentary switches to send 127 when pressed and 0 on release. Each action fires once on crossing from below 64 to 64 or higher. Release before pressing again.

| Channel 1 | Play action |
|---|---|
| CC 82 / 83 / 84 | Apply Rig slot 1 / 2 / 3 like F2 / F3 / F4 |
| CC 85 | Start or stop drums |
| CC 86 | Start or stop click |
| CC 87 | Start or stop [stereo recording](playing.md#recording) |

The six switches act only on the Play screen. Close menus, Help, Tuner and Rhythm first. Unmute manually before starting rhythm or recording. Selecting the other rhythm switches to it. Check **REC** before playing. On Amp, `v` also controls recording with `--library --midi`. Inside Library, `v` still previews a Rig.

Stop recording and wait for saving to finish before a Rig change. Slot recall and MIDI Rig changes are ignored while a take is busy. Entering Library or Tuner stops recording. A [live Rig change](rig.md#rig-slots) keeps the rhythm playing. If the fade is unavailable during accompaniment, the previous Rig stays live. Press `m` and retry for a muted switch.
