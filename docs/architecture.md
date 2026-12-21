# Architecture

## Configuration

[Configuration](../internal/config) accepts UTF-8 TOML (.toml) or legacy JSON up to 64 KiB. Schema 1 requires an explicit source and sink. Legacy JSON also requires the input index, sample rate and block size. TOML defaults them to 0, 48 kHz and 128 frames. Unknown, duplicate, mis-cased, mistyped and null fields fail. See [lookup rules](../README.md#configuration-paths). Keep hardware configuration separate from portable [Rigs](rig.md).

## Audio contract

Linux+cgo uses malgo with the PulseAudio backend. Validate channel counts and the 48 kHz stream before starting muted. Preserve source channel count and select one channel by index. Require stereo output. Native interleaved float32 buffers belong to the backend for the callback only. Requested blocks of 64, 128, 256 or 512 frames, negotiated periods and observed frames can differ. None measures round-trip latency.

The control side prepares processors and allocates scratch storage. [The route](../internal/audio/route.go) owns processing history. Handle short blocks at actual length. Replace nonfinite input with zero. On processing failure silence both channels for the block and latch the fault. Keep allocation, waiting, locks, logging, file access and device control outside application callbacks. malgo itself uses a mutex for dispatch. On shutdown mute, stop, wait for callbacks, uninitialize the device and context, then free. No automatic reconnect.

PRE observes the selected input even while muted. Mute feeds silence to NAM history and clears output. POST observes final output. The tuner copies PRE to a bounded analysis queue and drops analysis on overflow. Dry tuner monitoring retains gain without the click. [Recording](playing.md) copies final stereo blocks for a separate writer. Neither analysis nor disk writes may stall playback.

## Signal chain

[Standalone NAM sessions](../internal/dsp/nam_file.go) use one unity-gain stage with 100% Mix, Gate disabled and flat master EQ. An optional terminal Cab IR reuses the existing mono or stereo FIR processing before master EQ. A separate probe checks the tail before the stopped switch. Amp retains the NAM and IR bytes for rollback and uses the same settings snapshot as a Rig. When a device open fails during model switching, rollback restores the settings with fresh processing history from the retained model bytes.

[Amp and pedal edits](../internal/library/nam_edit.go) use the stopped Rig switch. Amp replacement preserves the stage ID, routing, gain, EQ, Mix, bypass and correction flags. The replacement supplies its own hash and credits and uses its default model size. Its role resets to unknown because the previous capture’s classification may no longer apply.

The first pedal on a standalone NAM converts the current settings and pinned amp and optional cabinet references to an unsaved Rig. Preparation rechecks the assets and probes the chain before restarting muted. PRE insertion puts a pedal immediately before the first amp. POST insertion follows the consecutive pedal NAMs on the amp’s output branch, before any cabinet or other stage. [Reordering](../internal/tui/pedal_chain.go) swaps a pedal with its neighboring pedal or adjacent amp on the same branch in a private snapshot with live edits applied. Block order encodes placement in the saved Rig. Each block keeps its identity and settings. Removing the last pedal leaves the session in Rig mode. The first save establishes the file identity for subsequent overwrites.

Amp Tones reads Rig metadata on the scan worker, then rechecks the selected file hash and uses Library preparation for a muted restart. Saved gains belong to the candidate. Rollback uses the previous gain targets and edits. A previous Rig is rebuilt from its pinned files, so missing or changed assets can prevent rollback. The standalone NAM and Cab IR use retained bytes.

Interactive NAM presets, including `make demo-guitar`, use the same [Amp session](../internal/audio/amp_linux.go) as standalone captures. Riff playback stays separate. [Chain selection](../internal/tui/chain.go) uses the Mix row’s original block index, including when other stages are hidden. Removal and reordering prepare a private snapshot through the stopped switch. An empty chain returns to dry input. The audio callback has no cursor or UI state.

[Amp stage switches](../internal/tui/stage_switch.go) map the loaded blocks to pedal NAM, amp NAM and Cab IR controls. [Stage gain and Mix](../internal/tui/stage_mix.go) use the same classification and retain the original block indices when other stages are hidden. An edit updates one field in the current effects snapshot through `UpdateEffects`. A standalone session keeps the cabinet settings across IR replacement and rollback. Only adding a cabinet initializes its unity gains and 100% Mix. Removing it clears its settings. The silent demo keeps a separate set of stage edits in each in-memory Rig snapshot.

For an Amp save, `SessionBlocks` describes the retained assets in processing order before streaming. Amp and Library use the same snapshot function to copy the ordered blocks and overlay each stage’s gain, mix, bypass and EQ by index. Keep that order aligned with the processor when adding stages. The save worker checks the original hashes and probes the serialized Rig through Library Save As. The callback never accesses the file or editor.

Loaded Rig cabinet edits prepare a private snapshot through Library and use the same muted restart. A save worker probes a temporary file in the destination directory. Save As uses a new hard link. Overwrite locks the directory for the final version check and rename so cooperating Amp writers cannot both replace the same revision. A successful save returns the published path and hash to the panel. The panel passes that identity along for rollback if the next device open fails.

[The chain](../internal/dsp/chain.go) supports input gain, gate, [pitch](pitch-shift.md), serial NAM and FIR stages, EQ and output gain. Stage Mix blends dry and wet before output gain. Stage bypass skips that gain. Global dry monitoring keeps the wet path warm. Output calibration and normalization are mutually exclusive. A mono chain duplicates output to both sides unless a final stereo IR separates them. Split chains share input, process independent branches and can [mix](branch-mixer.md) before shared post stages. A mono post IR still has separate histories per channel.

Manual stage switches use `UpdateLiveEffects` to crossfade between the stage input and its output including Mix and OUT. A reversal starts at the current blend. At full bypass, clear FIR and EQ tails and advance NAM with silence. When reactivating an oversampled NAM, keep delayed dry at unity for the resampler delay before fading in. Muted switches and bypass changes through `UpdateEffects` take effect immediately.

[EQ transitions](../internal/dsp/eq.go) preserve history through the first unchanged sections of the cascade. This keeps the DC blocker settled during master tone edits. From the first changed section onward, the new filters start with empty history.

## Live guitar processing

The first stage qualifies for automatic trim when it is a serial NAM with `input_level_dbu`, zero manual IN and no explicit calibration. Subtract the model reference from `audio.auto_nam_dbu`. Skip automatic trim for missing or invalid references and when combined positive input and output corrections would exceed 12 dB. Preserve a measured 0 dBu. The stage ramp follows the effective target. PRE, the gate detector, dry Mix and later stages receive no extra input trim. The global INPUT knob remains independent.

The [stereo room](../internal/audio/stereo_room.go) follows guitar output and any crossfade, before rhythm, recording and POST. Four feedback delays give a first reflection at about 15 ms and nominal low-frequency decay of 0.6 s. A mute invalidates the delay history. The live route and isolated timing probes use separate buffers.

## Switching

Library selection reloads and checks content against scanned hashes before editing. Draft changes never directly publish processors. [Transitions](../internal/audio/transition.go) use separate probes and playback instances. Keep both generations until acknowledgement. A live 20 ms fade requires compatible latency and sufficient measured dual-processing budget. Warm up delay lines first. Reject faulty candidates. During a fade, mix the rhythm once after the guitar crossfade. The callback transfers the running beat and voices at handoff. The separate admission probe reads only atomic rhythm settings. Missing measurements or insufficient budget use a stopped swap unless an active rhythm keeps the current Rig playing on a normal Library change. On short blocks or overrun during a fade, mute and fall back to restart. Restart muted. Losing focus never restores sound automatically.

For a 2× to 2× overlap, the Linux preflight samples CPU counters for 100 ms before timing. The worker excludes cores with a fully busy hardware thread, even if that thread lies outside the allowed mask. It prefers CPUs that were at least half idle when those span two or more physical cores. Otherwise it keeps all remaining allowed CPUs available for migration. If placement is unavailable or no CPU qualifies, the probe keeps its original affinity. The worker restores its mask or exits with its OS thread. Only the isolated probe yields between callbacks once per fade duration of audio. Playback scheduling and priority stay unchanged. Each callback still counts wall time including interruptions, and a rejected measurement is final.

## WaveNet inference

The [NAM loader](../internal/dsp/nam.go) validates the whole file with vst3go before selecting a processor. Optional A2 dispatch takes precedence. On amd64 with AVX2, the [WaveNet backend](../internal/wavenet/plan.go) accepts a bounded subset of fixed-width mono models with dense three-tap convolutions, channel counts divisible by four, Tanh or Fasttanh, no gating and no post-stack head. Other models, unsupported CPUs and `-tags=purego` use the existing Go path for these convolutions.

Parsing packs the weights and biases once. Models built from the same plan share these read-only coefficients. Each build binds its own input rows and settles private histories on silence. The [kernel](../internal/wavenet/mac_amd64.s) processes one complete matrix per call. For each 32-frame input window it computes all output channels in pairs, reusing each weight across four eight-frame vectors. The inner loop reads four input columns per iteration in order, then handles any trailing columns individually. It adds bias in the original order and evaluates the activation and head sum eight frames at a time, keeping float32 multiplies and adds separate. Private rows hold the last partial vector. Only actual frames advance history, so a short block requires no extra buffering.

The [model](../internal/wavenet/model.go) splits larger callbacks into chunks of up to 128 frames. Each phase owns its history. Each stack writes residuals directly into the current input rows. Layers whose full delay fits in one chunk reuse the space before each row to join their own saved samples to the current input. Each such layer saves the next history before the residual can overwrite the input. Longer delays use rings for the two delayed taps. A tap crossing a ring boundary needs only the part of the current window beyond that boundary copied into contiguous storage. This bounds the copy cost when both phases of both Rigs run during a fade. The final layer can omit its residual projection because only the accumulated head reaches the output. [Stack](../internal/wavenet/model_test.go) and [2× overlap](../internal/audio/wavenet_amd64_test.go) tests compare float32 bits against the pinned Go engine. The saved Core waveform below covers a separate one-channel model.

<a id="nam-2x"></a>
## NAM oversampling

Live tui and nam accept `--oversample 2`, `--oversample 4` or `--oversample auto` after any Rig, library and MIDI arguments and before block size or diagnostics. Default is 1×. Check requested and applied factors separately. Processing and latency limits can prevent use. In addition to the regular timing checks, two consecutive measured blocks above 80% of a period reject an oversampled candidate to reserve scheduling headroom. Auto retries at 2× only if 4× exceeds budget. Fixed requests fall back directly to 1×. A DSP error stops preparation. Each phase advances a private 48 kHz model. Blackman FIR interpolation and decimation (97 taps at 2×, 193 at 4×) add 48 frames per stage, including dry and bypass paths. The selected factor stays fixed during playback. Library changes require equal factors and delays for overlap. Version 3 diagnostics use requested=4 and auto=true for Auto. Version 4 library reports add quality (4 or auto) and nam_factor per stream for these modes. A rejected overlap follows the usual switching rules. Riff comparison renders two synchronized signals offline. It defaults to common attenuation when the maximum exceeds unity. Optional [AC RMS matching](playing.md#compare) also runs before playback.

The [2× filters](../internal/dsp/oversample.go) and the direct part of [IR convolution](../internal/dsp/ir.go) share a [16-output AVX2 kernel](../internal/dsp/fir_amd64.s) on amd64. Smaller groups and portable builds use Go. Each output accumulates taps in the original order in float64. The decimator inserts the even phase between the two halves of the odd filter. No partial group waits for another callback.

## Reference waveforms

Use unmodified [NeuralAmpModelerCore v0.6.2](https://github.com/sdatkinson/NeuralAmpModelerCore/tree/c52bc01c510fefeb466b674a6f4441719f690177) render with pinned submodules. [Oracle tests](../internal/nam/oracle_test.go) verify hashes. The hand-written Fasttanh WaveNet and synthetic DI are project fixtures. core.wav is the independent render of that pair. No third-party capture or performance is included.

Compare all 9,233 mono float32 samples at 48 kHz, unity gain, reset state, no alignment or trimming. Compare at 64 frames and check identical Go output at 1, 17, 128, 256 and 512 including tails. Reject nonfinite values or length mismatch. Maximum absolute error / RMSE limits are 1e-5 / 1e-6 for Fasttanh, 1e-3 / 3e-4 for the external Core Tanh example and 1e-4 / 1e-5 for the full-size [Princeton comparison](history-architecture.md#キャビネット込みの実モデル). These comparisons do not establish general compatibility.

## Historical evidence

[Original engineering log](history-architecture.md) preserves revision-specific contracts, dependency reviews, measurements and plans in Japanese. [Records index](records.md) separates experiments from current instructions.

## Terminal components

The TUI uses `charm.land/bubbles/v2` v2.2.2 (MIT, minimum Go 1.26.0) with Bubble Tea v2.3.0 and Go 1.27.5. The [shared controls](../internal/tui/widgets.go) display filtered snapshots. Only navigation reaches the one-line list delegate. The panel owns cancellation and transport. Text fields accept terminal input without invoking the system clipboard. Details use viewport scrolling, and the existing meter tick advances the waiting spinner.

The [Amp dashboard](../internal/tui/dashboard.go) uses Bubbles help and Lip Gloss v2.0.6 (MIT, minimum Go 1.25.0) for the load actions, section rules and shortcuts. It reserves space for transport, meters and warnings before adding optional rows. Stage summaries read the existing controls snapshot. Rendering requires no device access.

Lip Gloss was already in the [module graph](../go.mod) through Bubbles. Importing it directly adds no transitive dependencies. Bubbles also uses sahilm/fuzzy v0.1.3 (MIT) and atotto/clipboard v0.1.4 (BSD-3-Clause). Bubbles filtering is disabled. The width dependencies move from go-runewidth v0.0.30 to v0.0.31 and uniseg v0.4.7 to v0.4.8-0.20261110175422-3a370411ca06 (both MIT). The additional go-udiff, x/exp/golden, godebug and golang.org/x/exp checksums are for dependency tests.
