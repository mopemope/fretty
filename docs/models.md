# Choose a NAM model

[Play a file](#play-one-local-file) · [Downloads](#try-a-download) · [Keep a copy](#keep-a-model-in-the-library) · [Load a Rig](#load-a-saved-rig-from-amp) · [Command line](#start-directly-with-a-capture)

## Play one local file

After the [hardware checks](../README.md#play-through-your-own-hardware), run `fretty tui`. You can start dry or with a configured capture. No Rig or Library setup is required.

1. Press `o` or **F1 → Tones → Enter**. **Playing** identifies the current sound. **Selected** follows the arrow. Press `a` for details and credits.
2. Mute with `m`. Choose a capture with ↑/↓, use `/` to search or select **Open local .nam…** and enter an absolute path or one relative to the working directory.
3. Stop recording with `v` on Amp or Tones and wait for saving to finish. **Enter** on a capture or completed path mutes playback, stops the click and checks the file. Esc during preparation leaves the old sound muted. A successful load restarts Amp muted with the same devices, block size, gain targets and tempo. Verify silence and PRE at low volume before pressing **u**. Levels can change substantially.
4. Press `b` for temporary dry monitoring or choose **Use dry input** to unload the model. Choose again at any time. The choice leaves `model_file`, Rigs and slots untouched. Loading a standalone NAM starts A and B at the same gains. A failed replacement open can return to the previous sound muted.

### Check a capture offline

Run `fretty model check --file ./clean.nam` with a path to a local capture. This probes a short synthetic signal without opening audio. Check the backend, model size, switch points, format and rate. A finite result confirms that the probe ran. It cannot tell you whether the model meets a real-time deadline or sounds right.

The default checks full size. For a model with selectable sizes, compare `fretty model check --file ./clean.nam --size smallest` with `--size full`. For a fixed-size capture use `--size default` or `--size full`. A size check leaves playback unchanged. Use [Library stage controls](rig.md#stage-roles-and-routing) to save a size in a Rig.

### Check sample rates

Tones and Library show the declared rate of scanned NAM and IR files. **48k** matches the required 48 kHz. **44.1k≠48k** indicates a mismatch. **Rate?** means the scan could not read a valid rate. Press **a** and use the right arrow to reach **Sample rate**. The Cab picker filters out unsupported IRs. Use Library to inspect individual rates.

A matching header alone cannot verify model architecture, IR format or length. Loading still validates the file. FretTTY does not resample NAM or IR files or change device settings.

### Find a sound

From Amp or Play, Ctrl+F opens search directly when available. In **My Tones**, finish typing with Enter before using the list shortcuts. The cursor marks your selection and ▶ marks the loaded file.

- Press `f` to add or remove ★ on the selected file. Press `s` to cycle **All → Favorites → Recent → Frequent → All**. On Amp with a loaded model or Rig, `s` opens Rig save.
- **Recent** lists up to 32 distinct files, newest first. **Frequent** shows load counts and sorts by them. Only successful direct loads count. Failed opens and Library stage selections do not count.
- If a file seems missing, return to **All** and clear the search with `/`, Ctrl+U, Enter. Reopening My Tones in the same session restores your search and selection.

Favorites, recent files and counts are stored in `$XDG_STATE_HOME/fretty/tone-usage.json` (normally `~/.local/state/fretty/tone-usage.json`). The file identifies each tone by a hash of its path and content digest. Moving or editing the file gives it a new identity. Raw paths and search terms stay out of this file.

When several sessions use My Tones, each save adds its new loads and applies only the favorites you changed. For the same favorite, the last successful edit wins. If a save fails after startup, press `s` in My Tones to retry while cycling the sort order. If the history was unreadable at startup, edits stay in memory for that session. Repair the file and restart before making changes you want to keep.

My Tones lists captures from `model_dir` and saved Rigs from `rig_dir` (the working directory if `rig_dir` is unset). Press F5 to refresh both lists. A changed or missing selection needs a new choice.

- If you request a text field while live, press `m` to mute and open it or Enter or Esc to cancel. Inside the field, `m` and `q` are text.
- If focus loss or a small window closes text entry, press Esc before resuming. Pressing / where Tones does not support search also waits for Esc. MIDI controls wait for Esc too. The m key still mutes.
- Type or paste words in any order, such as `clean twin`. All words must match across the filename, parent folder, Rig name or metadata such as author, make and model. Search ignores case. Results and the match count update as you type.
- Prefix a word with `!` to exclude matches. For example, `twin !bright !live` hides bright and live versions, and `!demo` works alone. Type `!!live` to match the literal text `!live`. A single `!` matches an exclamation mark.
- Use ↑/↓ or PgUp/PgDn to browse. Ctrl+U clears the field. Enter applies the filter without loading. Esc restores the previous filter and selection.

For switching, start without `--diagnostics` or `--oversample`. The chooser is also available when starting with `--model` or a NAM `--preset` without `--riff`.

## Try a download

1. In Tones, press Tab twice from My Tones to reach **Get NAM**. Visit the displayed [TONE3000](https://www.tone3000.com/) page in your browser, check the terms and download a NAM Capture yourself. Extract any ZIP first.
2. Press F5 to rescan. Get NAM lists up to ten of the newest `.nam` files. FretTTY checks the absolute `XDG_DOWNLOAD_DIR` setting, then `user-dirs.dirs`, then `~/Downloads`. Use **Open local .nam…** for other paths.
3. Press Enter to try the capture muted. Check silence and levels before unmuting. Nothing is fetched or copied automatically.

## Keep a model in the Library

If `model_dir` is unset, use `fretty config paths` to find your device config. Create a `models` directory beside that file and set `model_dir = "models"` above `[audio]` in TOML. Press F5 in Library after editing the config to reload its paths and scan for files.

After a trial, mute and reopen Tones with `o`.

1. Press `k` for **Keep in My Tones**. Check the author, public TONE3000 tone page and terms against the original listing. Confirm all three fields, including values filled from metadata.
2. Choose Amp+Cab or Head so the AI guide remembers the role. Review the destination and confirm.
3. The saved copy becomes the selection and playback stays muted. The original stays in place. A name conflict gets a numbered filename. A changed file needs another trial.

- For manual TONE3000 import, keep the download in its original folder until import. In an interactive terminal, run `fretty tone import FILE AUTHOR TONE3000_PAGE LICENSE` with the downloaded file, author, capture page and license as separate arguments. Import checks compatibility, records the SHA256 and provenance, and refuses to overwrite an existing file.
- For other sources, confirm that the distribution terms permit local use, keep the author, page, license and SHA256, then place the checked `.nam` in `models`.

## Load a saved Rig from Amp

In a standard `fretty tui` session (including `--model` or `--rig`), press **o Tones**. Press **r** to jump to the first **RIG** row or use ↑/↓. Search by Rig name or filename with `/` while muted. Check the saved input and output gains and press `a` for stage details. Press Enter to load the entire Rig muted, including its Gate, EQ and stage settings. Check silence and levels before unmuting.

Open **o Tones** again to switch back to a **NAM** row. A standalone NAM inherits the current gain targets and starts without a separate Cab IR. Confirm how to handle unsaved edits before switching. In a `--library` session Tones retains its stage selection workflow. Use the Library to load complete Rigs there.

**Edit Rig** opens an existing Rig Library session. In that session, choosing a NAM opens the F6 stage picker muted. Confirm the target stage there. If the Library snapshot is stale, close Tones and press `i` then F5 to refresh it.

To keep a chain and its settings, [save a Rig](amp.md#save-the-current-amp-sound-as-a-rig). See [Files and playback](rig.md#files-and-playback) for live Library sessions.

## Try AI proposals

Follow the [AI handoff](tone.md#optional-f4-handoff) to stage candidates. On Amp, press Shift+A to browse them. Check GAIN, trim, PRES and RES on the selected v5 proposal. On a small screen with both a new set notice and a share message, Full or Head identifies the role, IN shows the input and G shows the Gate threshold or off. Enter loads muted. Press `w` to switch candidates and `s` to save a Rig. Library F4 only changes the draft.

Finish recording and wait for saving before switching. If the set or credits changed or the set expired, press Shift+A then F5 and check the selection again. If the queue is busy, retry `w`.

A switch can stay live when the files, roles, hashes and credits match. Gate, FX, amp GAIN and Level trim, Presence, Resonance and room or reverb Mix must match across both staged candidates and the current sound. Increases in Bass, Middle, Treble and first-stage IN, plus any reduction in the [Rig matching](configuration.md#rig-level-matching) cut, must total at most 3 dB. Cuts do not offset boosts. Otherwise expect a muted reload.

Even a small IN change can switch a nonzero [Auto NAM trim](tone.md#nam-input-and-auto-trim) on or off. In that case `w` mutes before applying the IN and EQ changes in place. Check the new trim while muted before resuming.

## Start directly with a capture

1. Hear your dry input in [BYPASS](../README.md#play-through-your-own-hardware) first. Review the capture's distribution terms and save a compatible 48 kHz `.nam` locally yourself. Prefer one Full Rig with the cabinet included for your first listen. Use a cabinet IR later if you choose an amp-only capture.
2. Check the saved file offline, then start a muted session with that capture.

   ```sh
   fretty model check --file "$HOME/Downloads/clean.nam"
   fretty tui --model "$HOME/Downloads/clean.nam"
   ```

3. Keep the physical volume low. Verify **Muted**, silence and PRE before pressing `u`. Press `m` to mute again. Dry and processed levels can differ.

Add `--file PATH` immediately after `tui` if you use an explicit device configuration. Relative `--model` paths start at your current working directory. The capture selection lasts for this session. For a dry start, run `tui` with `model_file` unset or empty.
