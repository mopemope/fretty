# Practice with a local backing track

After the [hardware checks](../README.md#play-through-your-own-hardware), start the interactive TUI with a guitar input. From Amp or Play, press **Ctrl+P**. Entering Practice mutes the stream and stops the click or drums. Finish any recording first. Practice is unavailable in the silent demo, offline editor, riff playback and comparisons.

## Loop a phrase

1. Press **o**, type or paste a local WAV path without quotes and press Enter. Use a regular file, 250 ms to 10 minutes long, mono or stereo, 44.1 or 48 kHz, PCM16, PCM24 or float32. FretTTY decodes the WAV in blocks and keeps the decoded track in memory. A ten-minute stereo track at 48 kHz needs about 220 MiB for the samples. Conversion from 44.1 kHz needs additional temporary memory.
2. With your output volume low, press **u** to hear your guitar. **Space** starts the backing. It starts at −18 dB for a new track. Preparation can take a moment for long tracks at reduced speeds. Press **m** to cancel and mute.
3. Press **a** at the start of the phrase. This stops the backing and marks A. Seek to the end of the phrase or press **Space** to resume. Press **b** to mark B. B must be at least 250 ms after A. The cursor returns to A. Press **Space** to repeat the phrase.
4. Use **−** or **+** to change speed in five percentage point steps from 50% to 125%. Try 75%, then press **g** for +5 points on each pass up to 100%. Press **c** for a one-bar count-in, then **Space**. The count-in follows the selected speed. A new track uses the Rhythm meter until you choose another with **h**. Transients can sound different at slower speeds.

To change key, select a loop of up to 30 seconds and use **z** or **x**. The backing shifts by up to six semitones either way. The guitar, count-in and original file stay unchanged. Preparation runs before playback and caches one stereo excerpt (up to 11 MiB). The loop keeps its length at the selected speed. Listen for changes in sharp drum attacks, especially with large shifts or slow speeds. Switching looping off or extending the loop past 30 seconds resets the shift.

## Compare three guitar takes

1. [Set an A/B loop](#loop-a-phrase) and press **m** to mute. Choose a fixed speed with **g** set to +0% per lap. Each lap must fit in 30 seconds at that speed. Turn on the optional count-in with **c**.
2. Press **v** to prepare three stereo takes in memory, up to 34 MiB including timing data. Check the duration and speed. **Esc** cancels. Press **u** to start recording from A. The count-in plays once before the first lap.
3. The backing plays while you record. Each take contains the processed guitar only, before device room, rhythm and backing. After three laps the output falls silent and Practice returns to mute. Press **m** to stop earlier. Only completed laps remain. Losing focus or shrinking the window also stops recording and preserves completed laps in the take view.
4. Press **1**, **2** or **3** to select a completed lap. **Space** plays it once with a −18 dB monitor trim and short edge fades. Live input and the backing stay out of the audition. Press **m** to stop. Select another lap while muted.
5. While muted, **s** saves only the selected lap as a new [private stereo PCM16 recording](playing.md#recording) without the audition trim or fades. Check the path with `fretty recording list`. **Esc** returns to Practice. Confirm with **y** to discard any unsaved takes or **n** to keep comparing.

Takes stay in memory until saved or discarded. Exiting the program loses unsaved takes. Boundaries follow the backing's playback cursor. Timing adjustments leave the recorded audio unchanged. Use the regular [DI recorder](playing.md#reamp-a-di) for a dry take.

## Check pick timing

Set the original BPM with **[** and **]** in Practice and put A on a beat before recording [takes](#compare-three-guitar-takes). While muted after recording, press **t**. The display uses the playback tempo at the selected speed.

- **g** cycles quarter, eighth and sixteenth notes. Choose the grid that fits your phrase. Each lap starts at beat one. The loop boundary also counts as a downbeat.
- **[** and **]** subtract less or more of your measured audio round-trip latency (RTT), from 0 to 200 ms. Hold Shift for 10 ms steps. The default is zero. Corrected attacks can move to a previous lap. Attacks before the first A are excluded. FretTTY does not measure latency automatically. Grid and RTT are temporary and only affect the analysis.
- Compare the number of detected attacks, mean offset and standard deviation (SD) across completed takes. Negative means early, positive means late. A smaller SD means more consistent offsets. SD needs at least two attacks.
- **1–3** selects a take and highlights its largest absolute offset. **←/→** steps through individual attacks. The time identifies the nearest grid point on the original track. **Esc** returns to listening and saving.
- **r** previews a short retry loop around that grid point within the original A/B range. **n** cancels. **y** discards unsaved takes and sets the new loop while muted. Use **u** then **Space** to practice. **Ctrl+Z** restores changed markers. It cannot recover discarded audio.

The detector uses 1 ms input peaks before effects, skips the count-in and ignores successive rises within 32 ms. String noise can trigger it and quiet, sustained or very fast notes can be missed. Swing, intentional syncopation, a misaligned A or an incorrect tempo can all affect offsets. Use the results alongside listening.

## Controls

Press **?** for Practice help and Esc to return. **Tab** switches the shortcut guide between the main controls and section options. Both sets of keys work on either page.

The header shows whether the guitar is Live or Muted. The next line shows the backing state (Stopped, Preparing, Count-in, Playing or Paused), position and duration. On a ten-row terminal a warning replaces the filename. **CLIP PRE** and **CLIP POST** distinguish a peak in the latest meter interval (**now**) from an earlier peak (**held**).

At 14 rows or more, **▼** marks the playback position above a timeline of the entire WAV. A heavier line between A and B means looping is on. The timestamps give the precise boundaries even when the two marks are side by side.

| Key | Action |
|---|---|
| Space | Play, pause or resume at the current speed and pass |
| ← / → | Move one second backward or forward |
| Shift+← / Shift+→ | Move 100 ms |
| Page Up / Page Down | Move ten seconds |
| Home / End | Go to A or the end of the track |
| a / b | Mark A or B and enable the loop |
| l / r | Toggle looping or reset both markers and rewind |
| Ctrl+Z / Ctrl+Y | Undo or redo a Practice edit. Both mute the guitar and stop the backing before restoring settings, sections and position |
| Shift+X | Clear held peaks without changing the loop or interrupting playback. A backing LIMIT stays visible until the backing stops |
| − / + | Change speed while preserving pitch |
| z / x | Lower or raise the backing loop by one semitone |
| g | Cycle +5, +10 and off below 100%. Enabling acceleration turns on looping |
| t | Cycle the speed target in five-point steps above the starting speed through 100%. Use g to enable acceleration |
| h | Cycle the Practice count-in through 4/4, 3/4 and 6/8. BPM counts quarter notes. In 6/8 the first and fourth eighths are accented |
| 1 / 2 / 3 | While muted, name the current loop in an empty slot or recall a saved section at A |
| Delete then 1 / 2 / 3 | While muted, clear a section. Esc cancels the choice |
| [ / ] | Adjust the source BPM for the count-in and optional delay sync |
| d | Toggle delay follow. The default keeps the session tempo |
| c | Toggle a one-bar count-in before starting |
| ↑ / ↓ | Raise or lower the guitar's Amp output gain |
| , / . | Lower or raise the backing and count-in level from −60 to 0 dB |
| m / u | Mute and stop, or unmute the guitar |
| v | Prepare [three guitar takes](#compare-three-guitar-takes) while muted |
| s | Save settings while muted |
| Esc | Stop the backing and return to Amp or Play |

Changing position, markers, pitch, speed, tempo, delay follow or count-in stops the backing. Press Space to start again at the configured starting speed. A start outside the active loop goes to A. With looping off, playback continues to the end. The guitar remains audible when pausing or leaving Practice unless muted. Focus loss or a too-small window mutes and closes Practice unless completed takes need review. Returning focus never restarts playback.

Practice keeps up to 64 edits for the loaded WAV, including changes to backing volume and cleared sections. Seeking creates no history entry. Guitar output changes belong to Amp history. Saving keeps the history, so you can undo a saved edit and press **s** to save the correction. Loading a WAV starts a fresh history.

**Delay follow** applies to a tempo-synced PRE or POST delay during the count-in and backing. With a 120 BPM track at 75%, quarter notes repeat every 666.7 ms. At 80% they repeat every 625 ms. Practice shows the effective BPM and time, including fractional tempos. Above 1,500 ms the display shows the fallback session BPM. Manual delay times stay fixed. Pausing, stopping, muting or leaving Practice restores the session tempo. Acceleration never writes its effective BPM to a song.

For loops longer than five seconds, playback can start once the first speed is ready. If the next speed is still being prepared at a loop boundary, the next pass keeps the current speed. Starting again on the same track can reuse the timing calculations for the same markers and speed. Each start uses the current cursor.

Pause and stop fade the backing out over 2 ms. Pause freezes the position, including any count-in. Resume fades back in at the same position. Mute silences the output immediately.

**LIMIT** stays on if the stereo sum ran out of headroom during this playback. Its percentage counts frames limited on either channel in the last completed half-second of playback or the final shorter window. A frame counts once even if both channels hit the ceiling. A later 0.00% means the latest window was clear. Pause fades are excluded from the count. Check input gain at the interface if PRE clips.

**Free** is the percentage of full-scale amplitude left after the highest guitar and click sample. **G** and **T** show the current guitar and track levels in dB. For **Try T-27dB**, press **,** to lower Track to −27 dB. This suggestion uses the window's highest backing peak before volume and the same gain for both channels. The peaks may occur at different times. The estimate is conservative for that window and cannot predict louder passages or inter-sample peaks. Nothing changes automatically. If the lowest track setting leaves too little room, lower Guitar.

The backing bypasses the Rig, including its pitch effects. MIDI cannot start playback or change Rigs in Practice.

## Save and recall

To keep up to three exercises per WAV or per song, set a loop and press **m**, then **Tab** to see the slots. Choose an empty number, type a name and press **Enter**. Each slot remembers both markers, starting speed, target, step, BPM, delay follow, count-in, meter, pitch shift and backing level. Clear and re-add a slot to change it. Press **s** to persist additions or deletions. Changing the Practice meter leaves F10 Rhythm unchanged.

Press **m**, then **s**. With no current setlist song, FretTTY saves the markers, loop, speed, acceleration, tempo, delay follow, count-in, meter, pitch shift and backing volume under `$XDG_STATE_HOME/fretty/practice/` (fallback `~/.local/state/fretty/practice/`). Reopening the same WAV restores the settings even after a rename. Guitar gain is an Amp edit.

`Practice *` marks unsaved changes to the current exercise or its sections. Seeking and guitar gain do not change this marker. **Esc** keeps the draft in memory. Return with **Ctrl+P** to continue editing.

Before quitting with **q**, opening another WAV or switching to a song or Rig that would replace the draft, FretTTY mutes and asks what to do. Press **s** to save and continue, **d** to discard on replacement or **Esc** to cancel. Amp edits are confirmed separately. **Ctrl+C** still forces a quit without saving. If the new WAV fails to open, the old recording is unavailable for playback but **s** can still save its pending edits.

If another session changes the standalone WAV settings, **Not saved · settings changed** preserves your edits and the other session's file. Cancel any pending confirmation with **Esc**. Note any changes you want to keep, then press **o**, enter the same path and choose **d** to reload the other session's settings.

For separate exercises on the same WAV, first [create and load a setlist song](performance.md#arrange-songs) with the desired Rig and scene. Open Practice and check the song name. Saving here updates the song's BPM and practice settings in the local show. Replacing a different WAV association requires confirmation. Recall the song, press Ctrl+P and open the same file to resume its settings. Only the file hash and frame count identify the recording. Audio and file paths are never saved in the show, and selecting a song never opens a WAV.
