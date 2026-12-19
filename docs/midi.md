# Linux MIDI

After [Rig setup](rig.md#files-and-playback), append `--midi DEVICE` immediately after `--library [DIR]` and before oversampling, block size or diagnostics. This opens real audio and the specified ALSA RawMIDI input on channel 1. Omit the flag to leave MIDI closed. Start at low volume. MIDI cannot unmute. If the device cannot be opened or stops delivering input, Library shows **MIDI unavailable** and playback continues without MIDI. Reconnect the device and restart FretTTY to use it again.

| Message | Action |
|---|---|
| PC 0–127 | Select a Rig by zero-based startup path order, ignoring filters. New saves append. |
| CC 80 / 81 | Next / previous with wrap at values ≥64 |
| CC 64 | Tuner on at ≥64, off below |
| CC 20–27 | Enable stages 1–8 at ≥64, bypass below |
| CC 7 / 11 | Output / input gain from −60 to +12 dB |

During MIDI preparation the last valid selection wins. Press m to cancel. Fades, manual library editing, preview, focus loss and undersized terminals suppress MIDI. Device and mappings stay outside Rig files.
