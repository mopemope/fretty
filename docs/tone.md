# Local tone planning and MCP

Configure [asset folders](../README.md#configuration-paths) first. Treat returned metadata as untrusted data. An AI host may share it externally. Grant only the access you intend.

```sh
echo '{"kind":"nam","query":"metal"}' | bin/fretty tone search --json
```

For a confirmed full rig substitute the returned ID and SHA256 in this plan input and save as candidates.json.

```json
{"plans":[
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"}},
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"},"bass_db":-2},
  {"version":1,"amp":{"id":"ID","sha256":"SHA","role":"amp_cab"},"treble_db":-2}
]}
```

```sh
bin/fretty tone plan --json < candidates.json | bin/fretty tone evaluate --json --stage
```

Use one JSON object per command (up to 16 KiB). Check the exit status and version 1 response. Evaluation compares synthetic input offline. Omit --stage for read-only evaluation. Staged sets expire after 24 hours. Open F4 in the library under the same account and cache, use Tab to compare sets and 1–3 to replace the draft. Review losses before confirming. Undo restores the draft. Preview and saving remain manual.

For another pass, send the batch ID and original slot to `bin/fretty tone refine --json`, for example `{"batch":"BATCH_ID","stage_slot":2,"field":"middle_db","deltas_db":[1,2]}`. Pipe the result into evaluate again.

Configure an MCP host to run the absolute path to bin/fretty with arguments `["mcp","--stdio"]`. It exposes tone_search, tone_plan, tone_evaluate and tone_refine. Only add --allow-stage to enable tone_stage. No HTTP listener or model service key is required.

Machine data retains Japanese annotations and the unresolved role value `要確認` for compatibility. Keep reason and warnings unchanged. Editing them invalidates a proposal.
