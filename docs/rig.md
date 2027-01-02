# Rigs and the library

## Make a saved tone

Already using a standalone NAM on Amp? Press **s Save Rig** to [save the current sound](amp.md#save-the-current-amp-sound-as-a-rig), including an optional Cab IR and knob adjustments. To build a Rig in the offline editor, follow these steps.

1. Run `fretty tui --library ./tones` with an existing folder containing your NAM or IR files. This works without a device configuration. If you already [configured folders](configuration.md#top-level-settings), run `fretty tui --library` to use them. Both open the silent editor.
2. In an empty new Rig, press **1 Full Rig** for one Amp+Cab NAM or **2 Head + Cab** for a Head NAM followed by a Cab IR. Select each file and press Enter. Check the maker's description before assigning an Unknown role. In Head + Cab, **h** leaves the head alone. For **3 Dual Cab**, choose a Head NAM, then left and right mono Cab IRs. One amp feeds both cabinets. The two pans start at −35 and +35 with Auto Align on. Use **c Mix** to adjust pan, polarity and alignment. Esc cancels the selection. One undo removes the whole new chain.
3. Check **F8 Signal flow**. Press **s** and give the Rig a new `.toml` or `.json` filename. Save As keeps relative asset references and refuses overwrites.
4. For Dual Cab, open the saved Rig on Amp and press [**x Mix**](amp.md#mix). Leave each cabinet’s MIX at 100% and adjust its OUT gain to blend the two cabinets.

A **NAM Capture** is one `.nam` model of equipment. A **Cab IR** is a cabinet response in a WAV file. A **Rig** saves stages and adjustments. A **Tone Pack** groups multiple models. A local folder can contain files from several releases.

## Edit a saved Rig on Amp

Use [Amp’s save controls](amp.md#edit-and-save-a-loaded-rig) for a Rig loaded from Tones or `--rig`. Cabinet replacement keeps the stage ID, branch, Mix, bypass, gains and EQ. The new WAV supplies its own file reference and credits. IR stages with the cab role or an unspecified role are selectable. Room and reverb stages are excluded. Without a cabinet, adding one places it before trailing shared room or reverb stages. A stereo cabinet must be the final stage. Invalid edits leave the previous sound muted.

Rig files keep the selected pair in `input_db` and `output_db`. The optional `gain_memory` table records `active` (A or B), `other_input_db` and `other_output_db`. Without it, A is selected and B starts with the same INPUT and OUTPUT.

Each amp stage can store [GAIN](amp.md#amp-gain) in `amp_gain`. The active slot uses `db` and `compensate`. The other uses `other_db` and `other_compensate`. Both default to 0 dB with trim off. Changing the stage to a non-amp role clears these settings. Older versions that reject unknown fields cannot open files containing the new table.

An amp stage saves [Presence and Resonance](amp.md#presence-and-resonance) in `amp_tone` as `presence_db` and `resonance_db`. Both are integers from −6 to +6. A missing value means 0 dB. Saving omits the table when both are zero. Changing to a non-amp role clears both. Older versions may reject files containing `amp_tone`.

Overwriting changes the Rig file’s hash. Reassign Library slots that report **Changed** after a rescan. Save As leaves the original file and its slots intact. [Scenes, songs and learned Program Changes](performance.md#local-storage) also refer to a specific Rig revision. Register them for the new Rig if you want to use the copy.

## Build a Rig

In the Library list, press **[** or **]** to lower or raise the draft's **Fine trim** by 0.5 dB. Use preview to check the result and Save As to keep it. The optional top-level `fine_trim_db` ranges from −6 to +6 and defaults to zero. It adjusts [live Rig level matching](configuration.md#rig-level-matching) only. Older versions may reject files with this field.

**Playing** identifies the current sound. **Selected** is the highlighted file. **Unsaved draft** marks changes to the editable Rig. Signal flow separates global processing from stages, shows bypassed stages and groups parallel paths by channel. For [real input](#files-and-playback), F11 opens Rigs from Amp when slot recall is available. Use `v` to preview the draft, `n` to revert and `y` to keep the preview. Use `p` to apply directly. Neither operation saves a file. Applying an unchanged copy of the Amp keeps its **Unsaved** marker. If applying the draft would replace unsaved Amp edits, press **s** to save the Amp under a new name, **d** to discard the edits or **Esc** to cancel. With accompaniment running, mute before replacing unsaved edits.

When you open Library while holding a momentary MIDI switch, the new draft uses the switch's released setting. Release the pedal before previewing a Rig or a folder variant. Reverting restores the previous Amp sound and its **Unsaved** marker. If the original Amp has pending edits, choose Keep or Revert before quitting. To save those edits, revert first. Folder Variants also protects a pending Library draft.

When preparing **v** or **p** from the Library list, **q** mutes and asks before discarding a draft. If a live fade is already underway, **q** mutes and waits for the switch result. Check the current Rig and press **q** again to quit. During Folder Variants preparation, use **m** to mute.

Leave the device config's model_file empty for presets and Rigs. Use [configured folders](../README.md#configuration-paths) or pass a directory to limit scanning and saving.

```sh
bin/fretty library list --filter 'kind:nam model:jcm800'
bin/fretty tui --library
bin/fretty rig check --file ./clean.toml
```

These commands run offline. Check [configured folders](../README.md#configuration-paths) before adding files. Use Tab or Shift+Tab to change category, **/** to [filter the list](#search-and-history) and ↑/↓ to pick a file. Press **a** for paths, provenance and hashes, then **[** or **]** for individual saved stages. F2 shows paths, F3 exclusions, F4 [proposals for the draft](tone.md#optional-f4-handoff) and F5 refreshes settings and files.

### Stage roles and routing

Use the **Advanced** editor for pedals, room responses and branches. Press + to add a NAM or IR. Enter replaces that stage in the draft only. Loading a preset or Rig replaces all stages. Use x to remove, d to duplicate, h/l to move, u to undo and Ctrl+Y to redo. Press r to rename. For the stage shortcuts, press **?** then **4**. To find a shortcut by name, press **?**, then **/** and type `role` or `size`. Mute before typing during live playback.

Use **←/→** to select the stage in the draft. The file highlighted in the catalog can be different. Selecting the same scanned NAM or IR again keeps the stage’s role, size and credits when the file path and SHA256 match. A copy at a different path is a replacement.

**F7** shows the TONE3000 site address and **Integration unavailable**. [Choose and download a capture yourself](models.md#try-a-download) before importing it.

| Key | What changes in the draft |
|---|---|
| **n** on a NAM | Choose **1** head, **2** amp with cabinet, **3** cabinet, **4** pedal, **5** preamp, **6** power amp, **7** EQ, **8** unknown or **0** unset. Check the author's description. An amp with cabinet followed by a Cab IR can color the sound twice. |
| **z** on a NAM | Cycle default → smallest → full → default. The editor validates the selected stage. If the NAM is fixed-size, leave it at default or full. [Check size support](models.md#check-a-capture-offline). |
| **z** on an IR | Choose **1** Room, **2** Reverb, **3** Cab or **0** unset. See [IR length and placement](room-ir.md). |
| **w** | Cycle unassigned → left → right → post → unassigned. Leave the initial shared stages unassigned. Assign at least one stage to each side before adding shared post stages. |
| **c** | Open the [branch mixer](branch-mixer.md) after assigning both sides. Adjust delay, pan or balance, then Enter to commit or Esc to cancel. |
| **j** | Edit [pitch shift](pitch-shift.md). On Amp, the same default key cycles Tone Down. |

Use **F8** to inspect the order. Save with **s**, then run `fretty rig check --file ./clean.toml` with the actual saved path to check the assembled Rig offline.

### Draft recovery

The library stores search text, history, path hashes and a separate recoverable draft under `$XDG_STATE_HOME/fretty/library` (fallback `~/.local/state/fretty/library`).

If F5 finds a different set of library folders, the new library has its own Show. Release any held MIDI effect and retry F5 if prompted. For unsaved [Practice](practice.md) changes linked to a song, press **s** to save to the original Show before switching, **d** to discard on switching or **Esc** to stay in the original library.

Each library has one recovery draft. If another session changes it, **No draft backup** means your edits are still in memory. Use **s** to save a valid Rig under a new name before leaving. Undo and discard preserve the other session's draft. If the draft changes while the recovery prompt is open, deleting it requires confirmation of the new draft.

With **No draft backup**, applying the Rig or choosing Keep or Revert after a preview brings you back to the Library editor with your draft and undo history. Resolve the preview before quitting. Folder Variants keeps the same warning when you return to the list after a muted restart.

### Search and history

In Library, press **/** and enter `kind:nam name:clean`. Press Enter to apply the filter. Use the same query on the configured folders from the shell with `fretty library list --filter 'kind:nam name:clean'`. For one folder, put `--dir ./tones` before `--filter`. Every space-separated term must match. Searches ignore case. Use `kind:` and `bytes:` for exact values or `name:`, `path:`, `author:`, `make:`, `model:`, `gear:` and `tag:` for partial text. Plain words search across fields.

In the file list, **f** toggles a favorite, **g** limits results to favorites and **o** puts recent selections first. Press **Shift+H** for recent selection shortcuts, then ← for search history shortcuts. These histories are separate from [My Tones](models.md#find-a-sound).

| Action | In the search field | In the file list |
|---|---|---|
| Delete | Remove the search selected with ↑/↓ | Remove the highlighted file from recent selections |
| Ctrl+D / Ctrl+X | Clear search history for this tab / all tabs | Clear recent selections for this type / all types |
| Undo / redo deletions | Ctrl+Z / Ctrl+Y | Ctrl+U / Ctrl+R |
| Ctrl+P then **y** | Purge active searches, history and undo/redo across tabs | Purge recent selections and their undo/redo across tabs |

For Ctrl+D or Ctrl+X, check the scope and press **y** to confirm or Esc to cancel. In the file list, clearing includes filtered-out entries. Ctrl+D on **ALL** covers all types. **Ctrl+P followed by y cannot be undone.** Deleting history leaves files and favorites intact. Repeating a search protects it from earlier deletions in the same tab. **Ctrl+P opens Practice only from Amp or Play.** Check the current screen before confirming a purge.

## Compare Rigs and NAM oversampling

```sh
fretty rig compare ./clean.toml
fretty rig compare --bpm 90 --dry ./guitar.wav --oversample 2 ./clean.toml ./lead.toml
```

For tempo-synced delay, set `--bpm N` before the Rig paths (40–240, default 120). To match [reamp playback](playing.md#reamp-a-di), use the same BPM there.

The first command uses the four-second [extended riff](playing.md#compare) at 1×, 2× and 4×. The second runs one local guitar take through two Rigs at 2×. Specify each option once, before the Rig paths. For `rig compare`, choose `--oversample 1`, `2`, `4` or `all` (default). A Rig without a NAM only has a 1× row. Requesting 2× or 4× alone for it fails. There is no live CPU budget test or automatic fallback.

Use an unprocessed mono 48 kHz WAV (PCM16, PCM24 or float32, up to 30 seconds). Use [Shift+V to record a DI](playing.md#reamp-a-di). Stereo mixes from **v** are rejected. The file is read once. Each Rig uses its saved gains, pinned assets, configured automatic NAM reference and optional `--full-scale-dbu N` as in the offline sound check. No device opens, no output file is created and no settings change.

- **delay** is the added resampling delay in samples. The comparison removes that delay and flushes the same number of samples with silence. The measurement spans exactly the original input length. Use `--tail-ms` for a separate [tail measurement](#render-a-di-to-wav).
- **Δ prev** compares each factor with the preceding factor of the same Rig. It shows the RMS of the stereo difference relative to the earlier signal in dB before matching. Identical signals give −Inf. A missing or silent reference gives n/a. This includes filter differences and cannot isolate aliasing or rank tone quality.
- **LUFS** and **dBTP** show [integrated loudness and estimated true peak](tone.md#read-the-measurements). RMS uses linear units. Clips count samples reaching full scale per side.
- **trim** estimates the attenuation in dB to match the quietest measurable row, reducing the target further if a matched peak would exceed full scale. Values are rounded to two decimals. Listen at a low volume when applying adjustments yourself.

## Render a DI to WAV

```sh
fretty rig compare --dry ./guitar.wav --tail-ms 2000 ./clean.toml ./lead.toml
fretty rig render --dry ./guitar.wav --tail-ms 2000 --bpm 90 ./lead.toml
fretty rig render --dry ./guitar.wav --tail-ms 2000 --bpm 90 --out ./lead.wav ./lead.toml
```

Both commands feed the Rig silence for `--tail-ms` after the input (0–5000 ms, default 0). The main meters, factor differences and comparison trim cover the original duration. The extra row reports the tail's estimated true peak, clip count and highest sample in its last 50 ms or less. A sample at or above −60 dBFS there triggers a warning. **full** measures true peak across the whole signal, including the join.

With Delay enabled and Mix above zero, **Beyond** checks one further repeat interval at the selected tempo, even at zero tail or the 5000 ms limit. It reports the interval in frames and milliseconds and warns if either channel reaches −60 dBFS during that interval. Those samples stay out of the WAV and all other readings. A quiet interval cannot rule out later sound, especially with long IRs. Choose a longer tail if needed.

`rig render` takes one [mono DI and saved Rig](#compare-rigs-and-nam-oversampling). Specify each option once, before the Rig path. Rendering defaults to 1×, accepts one factor and uses the same calibration, tempo and delay compensation as comparison. Without `--out` it only prints a report. With `--out` it writes a new stereo 48 kHz float32 WAV in an existing directory on a Linux filesystem supporting anonymous files and hard links. It checks the DI, Rig and assets again before publishing and never replaces an existing path.

If writing the report fails, the command exits with an error before saving. If only the final confirmation fails, the WAV is already saved and the error includes its path.

The file contains the Rig's own effects and gains, including its ambience. There is no normalization, playback trim, loop fade, backing track, click or device room. Samples can exceed full scale. Check the full peak before playback.

## Offline sound check

Run `fretty rig check --file ./clean.toml --sound` to test the saved Rig without opening a device. For explicit calibration, put `--full-scale-dbu N` before `--sound`. The test uses the configured automatic NAM reference when available, 1× processing and the [extended phrase](playing.md#compare). Rig IRs are included. The built-in device room is excluded. The command leaves gains, timing and files unchanged.

- Cab status follows the declared paths and current stage switches. Mix 0% and bypass remove the cabinet from the count. Unlabelled IRs follow Amp's Cab convention. Label room and reverb IRs explicitly to exclude them from cabinet analysis.
- Each Cab channel reports the first tap reaching 1% of its absolute peak and the sign of that tap. For mixed stages, the check compares the actual blend to the same dry and wet magnitudes in phase, including stage IN and EQ. It shows the strongest loss of at least 3 dB from 20 Hz through 12 kHz in 10 Hz steps, down to −120 dB. Narrow dips between points may be missed. Try Mix 100% for comparison.
- L/R correlation is the normalized dot product of the final outputs. A negative value can indicate cancellation. The mono figure compares the RMS of `(L + R) / 2` with the stereo energy average. A silent side leaves correlation undefined. The [six mono bands](branch-mixer.md#check-mono-compatibility) and deepest loss highlight cancellations that the overall level can hide. An unavailable band reads `n/a`.
- The [section measurements](tone.md#read-the-measurements) show the response to picking strength, brightness, a chord and a rest. Full scale is 1. The rest can contain earlier reverb tails.

## Rig slots

In Library, highlight a saved Rig and press F11 or `:` to open **Assign to 1–3**. Pick one of the three numbered slots and press Enter. Confirm with y to replace an occupied slot. Delete followed by y clears only the selected slot. Esc backs out. Library Help (?) lists the slot keys.

On the Amp screen, press F11, pick a slot, then press Enter to recall it. Opening the menu leaves the current sound alone. With drums or click playing, recall tries a live switch. Otherwise it mutes before preparation and leaves Amp muted after the switch. Check the loaded Rig and the PRE meter before pressing u. Use m to mute or Esc to cancel during preparation. In the offline Library, use F11 and r to recall into the editable draft. In the Library list, `x` removes a stage from the draft. Use `u` or Ctrl+Z to undo a draft change.

For quick changes, press **F12** on Amp with Library enabled. In Play view, **F2**, **F3** and **F4** apply slots 1, 2 and 3 directly. The keys still open the usual tools inside Library. Check your levels before switching. A live switch uses the same admission checks as MIDI Program Change. Play view stays selected. Without accompaniment, an unavailable fade still triggers a muted restart. Stop recording and wait for the save before switching.

**Playing with drums or click** keeps the rhythm running during preparation and the live crossfade, including count-in, beat position and ringing drum hits. This also works with MIDI Rig changes and live Library (`g`) apply, preview and revert. If the new Rig cannot fade in safely, **Rig unchanged** means the current Rig and rhythm are still playing. To switch anyway, mute with `m`, retry and check levels before pressing `u`. A stream fault or missed deadline during the fade still interrupts playback.

Keyboard recall confirms unsaved Amp edits before replacing a Rig. While rhythm is running, save the edits or mute before retrying rather than interrupting playback with a prompt. MIDI Program Change remains immediate.

Slots belong to the active Library and keep their numbers across restarts and rescans. A renamed or removed Rig shows **Missing** after a rescan. A modified Rig shows **Changed**. Press F5 in Library to rescan, then select the intended Rig and assign it again.

## Find similar NAMs

In the offline Library or a muted Library, highlight a NAM and press **F9**. FretTTY measures that capture and other distinct NAMs in the current filtered tab, one at a time. Use **/** to narrow a large library first. The counter includes the reference. Results can move while analysis runs.

**Tab** and **Shift+Tab** change the goal using already measured results. Lower distance means closer to that goal. Check the selected candidate’s differences from the original in dB for low, mid, high, palm low end, picking contrast, sustain and crest factor. **CLIP** flags full-scale samples in either response. See [measurement details](tone.md#find-similar-local-nams). The test uses the default NAM size and no additional cabinet, EQ or effects.

Use **↑/↓** to pick a result. **Enter** stops the search and highlights the file in Library, leaving the Rig unchanged. Check its cabinet role before using it. **Esc** cancels and returns to the reference. After file changes, use **F5** in Library to rescan.

## Compare Folder Variants

In Library, press F6 to open **Folder Variants**. Each group is a local folder, independent of TONE3000 releases. Tab switches NAM and IR, Page Up and Page Down choose one folder, and ↑/↓ pick a file. The folders come from the configured model and IR directories. An explicit `--library DIR` sets the NAM root for that session. While muted or offline, use `/` to search the current folder and Enter to confirm the filter. Press a to inspect the selected file and check compatibility, then Esc to return. Use j/l to choose the target stage before Enter to try a replacement, or use + to add a stage.

The preview starts from the current playing Rig. Esc or n restores it. Press y to keep the single stage edit in the draft, then use Library Undo or Save As as usual. If the draft has no matching target stage, return from the preview and select a different stage. Offline, the same controls review and edit the draft. Check the displayed stage, output level, and cabinet roles when comparing. If the new file cannot use the original NAM correction, Esc cancels or c explicitly tries the candidate with the listed correction disabled. When a switch requires a muted restart, press u to hear the preview.

## Move Rigs to another machine

Set `rig_dir`, `model_dir` and `ir_dir` in your FretTTY config. To select one Rig, pass `--rig FILE` with a path relative to `rig_dir`. Omit `--rig` to back up all Rigs. A full backup skips valid Rig, Show and slot backups stored in that folder. It stops at an unreadable folder, a folder past the scan depth or a symbolic link to a folder or Rig file instead of omitting the Rigs it could contain.

```sh
fretty rig backup --out my-rigs.fretty.json
fretty rig restore --file my-rigs.fretty.json --check
fretty rig restore --file my-rigs.fretty.json --out-dir restored-rigs
```

Use `--config PATH` to select a different FretTTY config. Specify each option once and supply nonempty values. For names starting with a dash, use the equals form, such as `--rig=-lead.json`. To restore files, omit `--check`. The command rejects `--check=false`.

On the destination machine, place the NAM and IR files under the configured asset folders. Restore first checks the saved relative path and SHA256. A missing path can match a single file with the same SHA256 under the same kind of asset root. If there are several matches, put the intended file at the saved path. A changed file at that path needs the original bytes. The check reports issues by Rig and stage and shows a public source URL when one was recorded.

The versioned FretTTY reference format carries the signal chain, provenance and asset hashes. Transfer the assets separately. Set up device calibration for the destination machine. Restore validates the complete set offline, then publishes it together in a new directory. It can be checked without writing files or opening an audio device.

To move a setlist, scene banks, MIDI assignments or F11 slots, [transfer the Show and slots](performance.md#transfer-a-show) separately. Preserve the path of each Rig relative to its closest scanned folder. See the [destination setup example](performance.md#on-the-destination-machine).

## Files and playback

For command-line preset and Rig paths, bare names use preset_dir or rig_dir. Explicit ./ and ../ use the working directory, as do relative paths without a configured folder. Inside presets and Rigs, NAM and IR references use model_dir and ir_dir. Explicit ./ and ../ or absent folder settings use the containing file's directory. There is no second search on a miss.

See a [serial Rig](../examples/rig.toml), [split](../examples/rig-split.json) and [merge](../examples/rig-merge.json). Supply your own files. Explore [pitch](pitch-shift.md), [branch mixing](branch-mixer.md) and [room IRs](room-ir.md).

After [hardware checks](../README.md#play-through-your-own-hardware), run `bin/fretty tui --rig ./clean.toml --library` for real input. Press i to mute and edit or g to keep playing while editing. Use m for immediate mute. Press v to preview, then y to keep or n to revert. Press p to apply directly. Preparation can take longer than the fade. Watch for a muted restart and only unmute on the playing screen. Esc cancels preparation or leaves the editor.

### Optional FX

Add any of these tables to a schema 1 Rig. Omit unused tables. In JSON the same fields go under the top-level `fx` object. Keep `time_ms` when using Sync. Omit `sync` or set it to an empty string for manual timing. Delay and Chorus use fractions for `mix` and Delay uses a fraction for `feedback`. Drive uses an integer `mix_percent` from 0 to 100. See [Amp](amp.md#digital-delay-compressor-and-chorus) for ranges and controls.

```toml
[fx.delay]
enabled = true
time_ms = 350
sync = "1/8."
feedback = 0.30
mix = 0.25
pre = false
keep_dry = false
trails = false
damping_percent = 0
quick_switch = false

[fx.compressor]
enabled = true
threshold_db = -18
ratio = 4
attack_ms = 10
release_ms = 120
smooth = false # optional extra smoothing of gain reduction
makeup_db = 0

[fx.tremolo]
enabled = true
rate_hz = 4.5
depth_percent = 45
shape_percent = 30

[fx.drive]
enabled = true
gain_db = 12
tone_hz = 5000
tight_hz = 0 # wet pre-clip low cut, off or 60–180 Hz
level_db = -12
mix_percent = 100

[fx.chorus]
enabled = true
rate_hz = 0.8
depth_percent = 40
width_percent = 0
mix = 0.30
```

### Drive quality

In Library press **Shift+J** to toggle Drive 2× on the draft, then apply or save the Rig. In JSON or TOML set the top-level boolean `drive_2x` before the effect tables. The default is off. This oversamples the soft clipper independently of NAM quality. It costs more CPU and adds 48 samples (1 ms at 48 kHz), including with Drive disabled, Mix at zero or global bypass active. DI comparison and WAV export compensate the combined delay. Switching between Rigs of unequal latency requires a stopped change.

The Drive editor's Tight setting is stored in FX presets and Scenes. It leaves the parallel dry signal untouched. Drive 2× belongs to the Rig and stays fixed across those edits.

### Credits in saved Rigs

When you add a NAM or IR from Library or F6, Save As keeps its SHA256 and the author, public source and terms from a matching `tone import` receipt. Press **a** to check the scan result and **F5** in Library to refresh it. Without a verified receipt, embedded NAM metadata remains available and IRs can still be selected. **Credit could not be verified** means the receipt was ignored.

Reference backups and restores preserve the saved fields. They contain no models or IR audio. Recording credits grants no permission to redistribute the files.
