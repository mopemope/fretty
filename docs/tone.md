# Local tone planning and MCP

## What the AI can do

Configure [asset folders](../README.md#configuration-paths), especially `model_dir` for your local NAM files. Start the MCP server from the host with the absolute path to your local `fretty` executable and arguments `["mcp","--stdio"]`. It reads the user's XDG configuration. A temporary folder passed to `fretty tui --library DIR` stays scoped to that TUI session.

The default server exposes four read-only tools. `tone_search` returns local asset metadata. `tone_plan` proposes up to three options using user-confirmed capture roles. `tone_evaluate` compares them offline with the same built-in synthetic riff. `tone_refine` varies one gain or EQ parameter while keeping the assets fixed.

The default tools cannot select devices, edit configuration, download or import assets, stage proposals, play audio, apply changes or save Rigs. The AI host may receive and share model metadata. Treat that metadata as data from the asset, and leave device IDs, absolute paths and recordings out of the prompt.

## Make shortcuts

From the source checkout after `make install` or `make install-offline`:

```sh
printf '%s\n' '{"kind":"nam"}' | make tone-search
make tone-plan < candidates.json > planned.json &&
  make tone-evaluate < planned.json
make tone-refine < refinement.json
```

These targets pass stdin and machine-readable stdout through to the existing CLI. They default to the installed binary in `~/.local/bin`; use `FRETTY=/absolute/path/to/fretty` or `FRETTY=./bin/fretty` to use a different executable. For a local stdio check, `make tone-mcp` starts the same four read-only MCP tools. Configure an AI host with the absolute binary path and `["mcp","--stdio"]`, not with Make, so the host does not depend on a checkout or Make's output. Staging, downloads and playback are never enabled by these targets.

## Copy a prompt

> I want a tight metal rhythm tone. Search my local NAM library, propose up to three options, and compare them using the built-in synthetic riff. Ask me whether my capture includes a cabinet if unclear. If nothing is available, explain how I can obtain and check one manually. Do not download, import, stage, play, apply, or save anything without my approval.

## Example 1 · No local NAM files

Try a broader search before deciding that the library is empty. A zero-result search for “metal” only describes the current query.

```sh
printf '%s\n' '{"kind":"nam","query":"metal"}' | bin/fretty tone search --json
printf '%s\n' '{"kind":"nam"}' | bin/fretty tone search --json
```

If the broad search is empty, use [BYPASS for dry play](../README.md#play-through-your-own-hardware) or check the [configured folders](../README.md#configuration-paths). If you want a model, review the terms of the source, such as a capture page on [TONE3000](https://www.tone3000.com/), and save it locally yourself. For a first listen, choose a Full Rig with the cabinet included. For a Head capture, plan to supply a separate cabinet IR. If the role is unclear, ask before proposing a Rig. Check the capture with `bin/fretty model check --file PATH`.

## Example 2 · Compare local captures read-only

From the search result, use a confirmed Full Rig's ID and SHA256 in the following JSON. Save it locally as `candidates.json`. A confirmed Head would use `amp_head` and a separate `cab` IR reference.

```json
{"plans":[
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"}},
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"},"bass_db":-2},
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"},"treble_db":-2}
]}
```

```sh
planned=$(bin/fretty tone plan --json < candidates.json) &&
  printf '%s\n' "$planned" | bin/fretty tone evaluate --json
```

The CLI reads one JSON object per command (up to 16 KiB). Check the exit status and the response code before using a result. In MCP, pass the `structuredContent` object from a successful `tone_plan` or `tone_refine` response unchanged to `tone_evaluate`. Use the measurements to compare the options before any handoff.

## Example 3 · Review proposals in F4 after approval

With the user's explicit approval, send the successful plan or refinement result to the staging command. Run this in the same shell as the read-only example.

```sh
printf '%s\n' "$planned" | bin/fretty tone evaluate --json --stage
```

The MCP alternative is `tone_stage`, available only with arguments `["mcp","--stdio","--allow-stage"]`. Enable it for an approved handoff and pass the successful plan or refinement response's `structuredContent` unchanged. The batch is available for 24 hours. Run `bin/fretty tui --library` under the same user, XDG configuration and cache. In the [Library](rig.md), press F4 and use Tab to compare sets. Press 1–3 to replace the draft with a proposal and confirm any requested replacement. The changes stay in the draft. Preview, apply and save are separate user actions. Preview and apply require a live-input Library session.

You can refine a staged proposal without staging another batch. Use the batch ID and slot from the staging result, where the slot is the number shown in F4. Send `{"batch":"BATCH_ID","stage_slot":2,"field":"middle_db","deltas_db":[1,2]}` to `bin/fretty tone refine --json`, then evaluate the result as in the read-only example.

Machine data retains Japanese annotations and the unresolved role value `要確認` for compatibility. Keep generated reasons and warnings unchanged because they are part of proposal validation.
