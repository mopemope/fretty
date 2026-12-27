# Scenes and setlists

Use a saved Rig in [Rig playback with the Library](rig.md#files-and-playback). The Rig must appear in the scanned library. In **Amp** or **Play**, press **F6** to open Show. Tab and Shift+Tab move between Scenes, Setlist and [MIDI Learn](midi.md#midi-learn). Press **m** to mute before editing. Esc returns to the playing screen. Show never unmutes the stream.

## Build three sounds for one Rig

1. Set the gains and effects for a clean sound. Press **F6**, select **A** with ↑/↓, press **s**, type a name and press Enter.
2. Return with Esc. Adjust the sound for rhythm and lead, then store **B** and **C** the same way. Replacing a scene asks for confirmation and updates every song that uses that slot.
3. From Amp or Play, press **F7**, **F8** or **F9** for A, B or C, or use Enter in Scenes. The star marks a matching sound. Ctrl+Z undoes the last scene change. A live gain increase during undo can require a second press.

A scene stores the active input and output gains, each amp’s active GAIN and level trim, Presence, Resonance, gate, pitch, master EQ, stage gains, bypass, EQ, Mix, Compressor, Chorus and Digital Delay. Recalling a scene keeps the other side of Gain A/B intact, even for scenes saved by older versions. When loading a different Rig, the other side comes from that Rig. Switching scenes on the same Rig reuses the running processor. Check levels before live use. If automatic input trim blocks a change, mute and retry.

To change models, stage order or routing, save and scan a new Rig first. Use Delete and confirm to clear a scene after removing it from any songs.

## Arrange songs

From Setlist, press **a** to add the current saved Rig and its matching scene, tempo and tuner guide. Type the song title and press Enter. If the sound has been edited, store a scene first. Return to Amp and load another Rig to add songs with different sounds.

| Key | Action |
|---|---|
| ↑ / ↓, Home / End | Select a song, the first song or the last song |
| [ / ] | Move the selected song up or down |
| r / Delete | Rename or remove the song |
| ← / → | Adjust tempo by 1 BPM |
| s | Cycle through the original Rig and its stored scenes |
| t | Choose a [tuner guide](playing.md#tuner) for this song |
| Enter | Load the selected song |
| c | Check all song references while muted |

From Amp or Play, use **Ctrl+→** for the next song and **Ctrl+←** for the previous one. Navigation wraps. A song sets the rhythm and synchronized delay tempo and selects a tuner guide. The guide does not retune the instrument. The song position advances only after a successful switch.

A song with a different Rig or the original saved sound uses the [Rig switching path](rig.md#rig-slots). Save changes to the other gain memory or chain before leaving. The setlist compares them with the scanned Rig even after Library Apply. If you save a new Rig, load it before continuing. Allow time for preparation and check for a muted restart. If a live change is unavailable while rhythm is playing, mute and try again. Finish recording before opening Show or changing songs. The three scene shortcuts remain available during recording.

After loading a song, press **Ctrl+P** to [practice with a local WAV](practice.md). Saving in Practice links loop settings to that song and updates its BPM.

## Check the setlist before playing

Run `fretty show check` without opening audio or MIDI. Use `--file PATH` for a specific device config. If you play with `--library DIR`, supply the same folder with `--dir DIR` after any `--file` option. Each library has its own Show.

The report gives one result per song, in order. It checks the Rig path and revision, reads each stage asset and verifies any saved SHA256, then compares the selected scene with the stage count and chain including asset hashes. It flags amp controls assigned to a pedal or IR. The command exits with 1 if a song fails, the setlist is empty or the Show cannot be read. A missing scene is reported against its song even when it prevents playback from loading the Show.

In a running session, mute with **m**, open **F6 → Setlist** and press **c**. This checks the current Show against the current catalog and reopens the referenced files. Use ↑/↓ to inspect a song and Esc to cancel or go back. Rescan after changing files. Both **c** and the default command check song references only.

### Check every saved reference

Run `fretty show check --all` before a [Show transfer](#transfer-a-show). It also checks unused scene banks, MIDI Program Change assignments and assigned Rig slots. The backup resolver checks for ambiguous relative filenames even when a Rig plays locally. The Show and slots have separate results, so a damaged file still allows inspection of the other one. Unassigned slots are fine. A broken reference or unreadable state file gives exit status 1.

### Compare song levels offline

```sh
fretty show check --sound
fretty show check --all --sound --dry guitar.wav
```

Each song uses its saved Rig, scene gains and effects, and BPM for synced delay. The same four-second extended riff drives every sound. Use `--dry` for a local mono 48 kHz WAV up to 30 seconds. Use `--file PATH` to include the config's automatic NAM trim and `--full-scale-dbu N` for explicit input calibration. With `--dir` alone the command skips the device config.

Read the integrated loudness (LUFS), true peak (dBTP) and clipped sample counts (left/right). **Δ prev** compares loudness with the immediately preceding song. **Trim** suggests attenuation to match measurable songs while keeping their true peaks at or below full scale. A missing reading, including loudness for input shorter than 400 ms, appears as `n/a`. The check never changes gains, files or assignments.

**ERROR** flags a reference or processing failure, **SILENT** means both channels stayed silent, **CLIP** means a sample reached full scale and **PEAK** means only the interpolated peak exceeded full scale. Each gives exit status 1 after checking the remaining songs. Measurements cover the input duration at 1x with fresh processor state and no device room effect. Check live switching, effect tails and actual playing levels separately.

## Transfer a Show

Run these offline. Select the same library you use for playing on each machine. Add `--config PATH` for a specific device config or `--dir DIR` for a library override. Use a new output file for each backup.

```sh
fretty show backup --out show.json
fretty show backup --part slots --out slots.json
```

The Show includes song order, scenes, MIDI channel and assignments, and song-linked practice settings and sections. Slots travel separately so each restore replaces one state file. Favorites, history and standalone WAV practice settings stay local. The backups contain references only. Supply your own Rigs and assets at the destination. Keep the same relative Rig filenames. FretTTY checks the saved controls, chain and asset hashes against the destination catalog. Missing, ambiguous or changed Rigs block the transfer.

New Show and slot backups use version 2 to check both sides of each amp’s GAIN and level trim. Update FretTTY on the destination before restoring them. Version 1 backups still load, but they cannot verify the inactive amp settings. Check those settings manually before switching A/B.

```sh
fretty show restore --file show.json --check
fretty show restore --file show.json --apply TOKEN
fretty show check
```

Read the destination and changed rows (`-` old, `+` new) before replacing the entire Show. Substitute the token printed by `--check`. Repeat the preview if the inputs or saved state change. To replace the Rig slots, repeat the two restore commands with `slots.json` and its own token. Reopen the same backing WAV to use a song's exercises.

## Local storage

Edits are saved per library under `$XDG_STATE_HOME/fretty/shows/` (fallback `~/.local/state/fretty/shows/`). The file holds up to 128 songs and 128 banks of three scenes, plus MIDI assignments. Rig files remain unchanged. Songs and assigned programs refer to a specific path and Rig revision. If a Rig is moved or overwritten, rescan and register the new revision. Scenes also check the loaded chain and asset hashes.

If you see **State changed on disk**, another session or a restore changed the saved file. FretTTY leaves the newer file in place. Note any unsaved changes, close the stale session and reopen the same library. Check the current values before reapplying edits. This protection also covers Rig slots, favorites and recent selections, which share a separate file from the Show.

An unreadable show disables MIDI control and blocks edits to protect the saved file. Check the state directory and restore a known good copy before restarting.
