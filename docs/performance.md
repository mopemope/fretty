# Scenes and setlists

Use a saved Rig in [Rig playback with the Library](rig.md#files-and-playback). The Rig must appear in the scanned library. In **Amp** or **Play**, press **F6** to open Show. Tab and Shift+Tab move between Scenes, Setlist and [MIDI Learn](midi.md#midi-learn). Press **m** to mute before editing. Esc returns to the playing screen. Show never unmutes the stream.

## Build three sounds for one Rig

1. Set the gains and effects for a clean sound. Press **F6**, select **A** with ↑/↓, press **s**, type a name and press Enter.
2. Return with Esc. Adjust the sound for rhythm and lead, then store **B** and **C** the same way. Replacing a scene asks for confirmation and updates every song that uses that slot.
3. From Amp or Play, press **F7**, **F8** or **F9** for A, B or C, or use Enter in Scenes. The star marks a matching sound. Ctrl+Z undoes the last scene change. A live gain increase during undo can require a second press.

A scene stores the active input and output gains, gate, pitch, master EQ, stage gains, bypass, EQ, Mix, Compressor, Chorus and Digital Delay. It leaves the other gain memory alone. Switching scenes on the same Rig reuses the running processor. Check levels before live use. If automatic input trim blocks a change, mute and retry.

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
| t | Choose Standard, Drop D or Half down for the tuner guide |
| Enter | Load the selected song |
| c | Check all song references while muted |

From Amp or Play, use **Ctrl+→** for the next song and **Ctrl+←** for the previous one. Navigation wraps. A song sets the rhythm and synchronized delay tempo and selects a tuner guide. The guide does not retune the instrument. The song position advances only after a successful switch.

A song with a different Rig or the original saved sound uses the [Rig switching path](rig.md#rig-slots). Save changes to the other gain memory or chain before leaving. Allow time for preparation and check for a muted restart. If a live change is unavailable while rhythm is playing, mute and try again. Finish recording before opening Show or changing songs. The three scene shortcuts remain available during recording.

After loading a song, press **Ctrl+P** to [practice with a local WAV](practice.md). Saving in Practice links loop settings to that song and updates its BPM.

## Check the setlist before playing

Run `fretty show check` without opening audio or MIDI. Use `--file PATH` for a specific device config. If you play with `--library DIR`, supply the same folder with `--dir DIR` after any `--file` option. Each library has its own Show.

The report gives one result per song, in order. It checks the Rig path and revision, reads each stage asset and verifies any saved SHA256, then compares the selected scene with the stage count and chain including asset hashes. The command exits with 1 if a song fails, the setlist is empty or the Show cannot be read. A missing scene is reported against its song even when it prevents playback from loading the Show.

In a running session, mute with **m**, open **F6 → Setlist** and press **c**. This checks the current Show against the current catalog and reopens the referenced files. Use ↑/↓ to inspect a song and Esc to cancel or go back. Rescan after changing files. Neither check loads a song, changes assignments or measures playback. A passing check does not establish model compatibility, loudness or live switching performance.

## Transfer a Show

Run these offline. Select the same library you use for playing on each machine. Add `--config PATH` for a specific device config or `--dir DIR` for a library override. Use a new output file for each backup.

```sh
fretty show backup --out show.json
fretty show backup --part slots --out slots.json
```

The Show includes song order, scenes, MIDI channel and assignments, and song-linked practice settings and sections. Slots travel separately so each restore replaces one state file. Favorites, history and standalone WAV practice settings stay local. The backups contain references only. Supply your own Rigs and assets at the destination. Keep the same relative Rig filenames. FretTTY checks the saved controls, chain and asset hashes against the destination catalog. Missing, ambiguous or changed Rigs block the transfer.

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
