# Scenes and setlists

Start [Rig playback with the Library](rig.md#files-and-playback) using a saved Rig in the scanned library. The offline editor (`fretty tui --library`) is for building Rigs. In **Amp** or **Play**, press **F6** to open Show. Tab and Shift+Tab move between Scenes, Setlist and [MIDI Learn](midi.md#midi-learn). Press **m** to mute before editing. Esc returns to the playing screen. Show never unmutes the stream.

## Build three sounds for one Rig

1. Set the gains and effects for a clean sound. Mute with **m**, press **F6**, select **A** with ↑/↓, press **s**, type a name and press Enter.
2. Return with Esc. Adjust the sound for rhythm and lead, then store **B** and **C** the same way. To replace a scene, press **y** to confirm before typing its name. Every song using that slot will recall the replacement.
3. From Amp or Play, press **F7**, **F8** or **F9** for A, B or C, or use Enter in Scenes. The star marks the first matching sound. The unused side of [Gain A/B](amp.md#gain-ab) does not affect the match. Immediately after a recall changes the sound, **Ctrl+Z** undoes that sound change. A live gain increase during undo can require a second press. Undo cannot recover an overwritten or deleted scene.

A scene stores the active input and output gains, each amp’s active GAIN and level trim, Presence, Resonance, gate, pitch, master EQ, stage gains, bypass, EQ, Mix, Compressor, Drive, Chorus, Digital Delay and Tremolo. Recalling a scene keeps the other side of Gain A/B intact, even for scenes saved by older versions. When loading a different Rig, the other side comes from that Rig. Switching scenes on the same Rig reuses the running processor. [Rig level matching](configuration.md#rig-level-matching) uses the saved Rig as the baseline when loading a song with a scene. Scene boosts and cuts still change the level, so check POST before live use. Mute before switching automatic input trim or changing Drive together with input gain, output gain, stage gain or compressor Makeup. These combinations can cause a brief volume spike during a live change.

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

**Store any active edits you want to keep before recalling another scene.** A song that recalls a scene in place on the current Rig replaces the active sound without asking you to save it. This also applies to MIDI and the F7–F9 shortcuts. The other gain memory stays intact.

A different Rig or the original saved sound uses the [Rig switching path](rig.md#rig-slots). Allow time for preparation and check for a muted restart. If a live change is unavailable while rhythm is playing, mute and try again. Finish recording before opening Show or changing songs. The three scene shortcuts remain available during recording.

After loading a song, press **Ctrl+P** to [practice with a local WAV](practice.md). Saving in Practice links loop settings to that song and updates its BPM.

### When a song switch stops

Before reloading or replacing a scanned Rig, the setlist checks what you would leave behind. **Apply** in Library changes the playing sound without writing the Rig file.

| Message | What to do |
|---|---|
| **Save edits or store a scene first** | Store the active sound in a scene or save a new Rig. Switching to Gain B and editing it to sound like saved A still changes the selected slot. |
| **Gain A/B changed · save Rig first** | Save both gain memories in a Rig. Storing the active scene alone leaves the other side unsaved. |
| **Chain changed · save a new Rig** | Save the new stage layout as its own Rig before registering scenes. |

To keep both gain memories or a changed chain, press **i** to mute and open Library. Press **s** to save under a new filename. Select the new Rig in the list, press **Enter** to load it into the draft, then **p** to apply it. Songs that name the original Rig still use that revision.

## Check the setlist before playing

Run `fretty show check` without opening audio or MIDI. Use `--file PATH` for a specific device config. If you play with `--library DIR`, supply the same folder with `--dir DIR`. Each library has its own Show.

The report gives one result per song, in order. It checks the Rig path and revision, reads each stage asset and verifies any saved SHA256, then compares the selected scene with the stage count and chain including asset hashes. It flags amp controls assigned to a pedal or IR. The command exits with 1 if a song fails, the setlist is empty or the Show cannot be read. A missing scene is reported against its song even when it prevents playback from loading the Show.

In a running session, mute with **m**, open **F6 → Setlist** and press **c**. This checks the current Show against the current catalog and reopens the referenced files. Use ↑/↓ to inspect a song and Esc to cancel or go back. Rescan after changing files. Both **c** and the default command check song references only.

### Check every saved reference

Run `fretty show check --all` before a [Show transfer](#transfer-a-show). It also checks MIDI Program Change assignments, assigned Rig slots and every stored scene, even those no song uses. The backup resolver checks for ambiguous relative filenames even when a Rig plays locally. The Show and slots have separate results, so a damaged file still allows inspection of the other one. Unassigned slots are fine. A broken reference, unreadable state file, missing Show or empty setlist gives exit status 1. If you only use Rig slots, read the slot results separately.

### Compare song levels offline

```sh
fretty show check --sound
fretty show check --all --sound --dry guitar.wav
```

Each song uses its saved Rig, scene gains and effects, and BPM for synced delay. The same four-second extended riff drives every sound. Use `--dry` for a local mono 48 kHz WAV up to 30 seconds. Use `--file PATH` to include the config's automatic NAM trim and `--full-scale-dbu N` for explicit input calibration. With `--dir` alone the command skips the device config.

Read the integrated loudness (LUFS), true peak (dBTP) and clipped sample counts (left/right). **Δ prev** compares loudness with the immediately preceding song. **Trim** suggests attenuation to match measurable songs while keeping their true peaks at or below full scale. A missing reading, including loudness for input shorter than 400 ms, appears as `n/a`. The check never changes gains, files or assignments.

**ERROR** flags a reference or processing failure, **SILENT** means both channels stayed silent, **CLIP** means a sample reached full scale and **PEAK** means only the interpolated peak exceeded full scale. Each gives exit status 1 after checking the remaining songs. Measurements cover the input duration at 1x with fresh processor state and no device room effect. Check live switching, effect tails and actual playing levels separately.

### Rehearse transitions offline

```sh
fretty show check --all --sound --transitions --wrap
fretty show check --transitions --probe --oversample auto
```

Use `--transitions` to check each adjacent pair of songs by number. Add `--wrap` to include the last song back to the first. The check uses the saved Show and opens no device. The default is 1× without a timing probe. With `--dir` alone it assumes 128 frames at 48 kHz. Supply the same `--file` as on stage to include your block size, input reference and room setting.

- **Scene in place** uses a scene on the same pinned Rig and chain. **Mute before scene** flags an automatic NAM trim switch or a combined Drive and gain change. Returning to the saved Rig sound without a scene requires a reload even for the same Rig.
- **Reload** with matching factor and processing delay is a fade candidate. **Muted restart** means the delays or factors differ or the pair exceeded the measured budget. **Unavailable** indicates an error such as a broken reference. Check the song rows and repair the affected Rig or scene.
- **prepare** measures the offline preparation of the destination, including single-Rig factor selection. **warmup** is input history in samples. Neither includes device restart time. The 20 ms fade is only the overlap after warmup.

For reloads, **Scene candidate** suggests storing the destination controls in a scene on the current Rig. This checks the pinned chain, gain memories and live edit restrictions. The report leaves songs and slots unchanged. Check for a free slot first. Recall keeps the current processing factor and running history, so a scene can sound different from a reload.

With `--probe`, **Steady** reports the single-Rig budget separately at each end, including 1× fallback and scenes at their inherited factor. **Over budget** warns about load, even on a transition that needs no reload. A wrap to a reloaded first song reuses its initial result. The probe never changes playback settings.

`--probe` runs an isolated CPU test with the live fade budget. Add `--oversample 1|2|4|auto` to match the live request. Reload and muted restart rows show the applied factors and additional delays in samples, including any fallback. The separate `--sound` level report stays at 1×. A probe may take time, varies with system load and never grants permission for a future switch. Live playback checks recording, unsaved edits, bypass and rhythm again. When rhythm must continue and a fade is unavailable the current Rig stays active.

## Transfer a Show

These commands run offline. Use `fretty help show` to see the options. Select the same library you use for playing on each machine. For a custom config, use **`--file PATH`** with `show check` and **`--config PATH`** with `show backup` or `show restore`. On restore, `--file` names the backup. All three commands accept `--dir DIR` for a library override.

For backup and restore, specify each option once and supply nonempty values. Use the equals form for names starting with a dash, such as `--out=-show.json`. When applying a restore, omit `--check`. The command rejects `--check=false`.

### On the source machine

Check the saved references and export each part you use to a new file. Skip the Show backup if you have no saved Show. Skip the slots backup if you have no assigned slots.

```sh
fretty show check --all
fretty show backup --out show.json
fretty show backup --part slots --out slots.json
```

- **Show** contains the setlist, scenes, MIDI channel and assignments, and song-linked practice settings and sections.
- **Slots** contains the three F11 Rig assignments. Favorites, history and standalone WAV practice settings stay local.

Both files refer to Rigs by relative name and verified content. [Move the Rigs](rig.md#move-rigs-to-another-machine) and supply the NAM, IR and backing WAV files separately. Keep each Rig at the same path relative to its closest scanned folder. Rig restore converts `.rig` names to `.rig.json`, which Show recognizes.

### On the destination machine

Check the relative paths before restoring. For example, if `clean.json` was directly under `rig_dir` and you restored it into `restored-rigs`, use that folder as the destination `rig_dir`. Scanning only its parent would find `restored-rigs/clean.json`, which does not match `clean.json`. Missing, ambiguous or changed Rigs block the transfer.

New Show and slot backups use **version 2** to check both sides of each amp’s GAIN and level trim. Update FretTTY on the destination before restoring them. **Version 1** backups still load. If the preview warns that it cannot verify inactive amp GAIN or trim, check those values manually before switching A/B.

```sh
fretty show restore --file show.json --check
fretty show restore --file show.json --apply TOKEN
```

Read the destination and changed rows (`-` old, `+` new) before replacing the entire Show. Substitute the token printed by `--check`. Repeat the preview if the backup file, resolved Rig references or saved state change. Even reformatting the backup invalidates the token.

To replace the Rig slots, repeat both commands with `slots.json` and its own token. This replaces all three slots, including empty ones. Run [`fretty show check --all`](#check-every-saved-reference) after restoring the parts you use. Reopen the same backing WAV to use a song's exercises.

## Local storage

Edits are saved per library under `$XDG_STATE_HOME/fretty/shows/` (fallback `~/.local/state/fretty/shows/`). The file holds up to 128 songs and 128 banks of three scenes, plus MIDI assignments. Rig files remain unchanged. Songs and assigned programs refer to a specific path and Rig revision. If a Rig is moved or overwritten, rescan and register the new revision. Scenes also check the loaded chain and asset hashes.

If you see **State changed on disk**, another session or a restore changed the saved file. FretTTY leaves the newer file in place. Note any unsaved changes, close the stale session and reopen the same library. Check the current values before reapplying edits. This protection also covers Rig slots, favorites and recent selections, which share a separate file from the Show.

An unreadable show disables MIDI control and blocks edits to protect the saved file. Check the state directory and restore a known good copy before restarting.
