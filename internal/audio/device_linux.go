//go:build cgo

package audio

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	logdata "github.com/mopemope/fretty/internal/diagnostics"
	"github.com/mopemope/fretty/internal/dsp"
)

// miniaudio's PulseAudio ID is a NUL-terminated char[256], not the
// human-readable description. Reject aliases and monitor sources.
func pulseID(name string) (malgo.DeviceID, error) {
	var id malgo.DeviceID
	if err := config.ValidatePulseName(name); err != nil {
		return id, err
	}
	copy(id[:], name)
	return id, nil
}

func endpoint(ctx malgo.Context, kind malgo.DeviceType, id malgo.DeviceID) (malgo.DataFormat, error) {
	info, err := ctx.DeviceInfo(kind, id, malgo.Shared)
	if err != nil {
		return malgo.DataFormat{}, err
	}
	if info.ID != id || len(info.Formats) != 1 {
		return malgo.DataFormat{}, errors.New("Cannot verify device name or format. Check pactl list sources and pactl list sinks")
	}
	return info.Formats[0], nil
}

func duplex(a config.Audio, in, out *malgo.DeviceID, channels uint32) malgo.DeviceConfig {
	cfg := malgo.DefaultDeviceConfig(malgo.Duplex)
	cfg.SampleRate = uint32(a.SampleRateHz)
	cfg.PeriodSizeInFrames = uint32(a.BlockFrames)
	// malgo v0.11.28 copies both IDs during InitDevice. DeviceID.Pointer
	// would allocate separate C buffers that the caller would need to free.
	cfg.Capture.DeviceID = unsafe.Pointer(in)
	cfg.Playback.DeviceID = unsafe.Pointer(out)
	cfg.Capture.Format = malgo.FormatF32
	cfg.Capture.Channels = channels
	cfg.Playback.Format = malgo.FormatF32
	cfg.Playback.Channels = 2
	return cfg
}

// malgo exposes internal rates but no period getters. Only inspect the pinned
// backend's initialization messages, never the running data callback.
type periods struct {
	capture, playback atomic.Uint32
	input, output     atomic.Pointer[logdata.BufferAttributes]
}

// The pinned backend prints unsigned pa_buffer_attr values with %d.
// Decode the signed representation (including -1) without saving log text.
func parseAttributes(s string) *logdata.BufferAttributes {
	var a logdata.BufferAttributes
	for i, dest := range []*uint32{&a.MaxLength, &a.TLength, &a.Prebuf, &a.MinReq, &a.FragSize} {
		key := [...]string{"maxlength", "tlength", "prebuf", "minreq", "fragsize"}[i]
		field, rest, more := strings.Cut(s, ", ")
		value, found := strings.CutPrefix(field, key+"=")
		if !found || more != (i < 4) {
			return nil
		}
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil {
			return nil
		}
		*dest = uint32(n)
		s = rest
	}
	return &a
}

func (p *periods) observe(msg string) {
	var dest *atomic.Uint32
	var attr *atomic.Pointer[logdata.BufferAttributes]
	switch {
	case strings.HasPrefix(msg, "[PulseAudio] Capture actual attr:"):
		dest, attr = &p.capture, &p.input
	case strings.HasPrefix(msg, "[PulseAudio] Playback actual attr:"):
		dest, attr = &p.playback, &p.output
	default:
		return
	}
	prefix, value, ok := strings.Cut(msg, "; ")
	if !ok {
		return
	}
	key, number, ok := strings.Cut(value, "=")
	if !ok || (key != "periodSizeInFrames" && key != "internalPeriodSizeInFrames") {
		return
	}
	if n, err := strconv.ParseUint(strings.TrimSpace(number), 10, 32); err == nil {
		dest.Store(uint32(n))
		_, fields, _ := strings.Cut(prefix, ": ")
		attr.Store(parseAttributes(fields))
	}
}

func reportPeriod(w io.Writer, name string, actual, want uint32) {
	switch actual {
	case 0:
		fmt.Fprintf(w, "%s period unavailable (requested %d frames)\n", name, want)
	case want:
		fmt.Fprintf(w, "%s period %d frames\n", name, actual)
	default:
		fmt.Fprintf(w, "%s period %d frames (requested %d)\n", name, actual, want)
	}
}

// Only opt in for live duplex. miniaudio creates the worker before
// playback and retries with normal scheduling on Linux EPERM.
func duplexContext(riff bool) malgo.ContextConfig {
	var cfg malgo.ContextConfig
	if !riff && os.Getenv("FRETTY_AUDIO_RT") == "1" {
		cfg.ThreadPriority = malgo.ThreadPriorityRealtime
	}
	return cfg
}

// Only diagnostic line sessions have neither live switching nor block-sized
// recording and analysis queues. Keep one transport snapshot, meter update
// and timing observation per outer callback, even for a multi-chunk render.
func (r *route) configureVariable(cfg *malgo.DeviceConfig, d *diagnostics) {
	if d == nil || d.live != nil ||
		d.UI != "line" || d.Source != "input" || r.analysis != nil || r.recording != nil {
		return
	}
	if os.Getenv("FRETTY_VARIABLE_CALLBACK") != "1" {
		d.byFrames = make([][2]frameHistogram, len(r.scratch))
		return
	}
	d.byFrames = make([][2]frameHistogram, logdata.MaxVariableFrames)
	cfg.NoFixedSizedCallback = 1
	d.Variable = true
	// Cover a full period at the largest block, plus a separate overflow bin.
	bins := (budget(logdata.MaxVariableFrames)+bucketWidth-1)/bucketWidth + 1
	d.histogram.wide = make([]uint64, bins)
	for i := range d.byState {
		d.byState[i].histogram.wide = make([]uint64, bins)
	}
	r.scratch = make([]float32, logdata.MaxVariableFrames)
	r.right = make([]float32, logdata.MaxVariableFrames)
}

func open(a config.Audio, mono *dsp.Mono, w io.Writer, d *diagnostics, source riffSource, analysis *analysis, rec *recorder) (*stream, error) {
	riff := source != nil
	in, err := pulseID(a.InputDevice)
	if err != nil {
		return nil, fmt.Errorf("input_device: %w", err)
	}
	out, err := pulseID(a.OutputDevice)
	if err != nil {
		return nil, fmt.Errorf("output_device: %w", err)
	}
	if !riff {
		if err := a.ValidateInputChannel(); err != nil {
			return nil, err
		}
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendPulseaudio}, duplexContext(riff), nil)
	if err != nil {
		return nil, fmt.Errorf("PulseAudio: %w", err)
	}
	s := &stream{ctx: ctx, diagnostics: d}
	ready := false
	defer func() {
		if !ready {
			s.close()
		}
	}()
	var src malgo.DataFormat
	if !riff {
		src, err = endpoint(ctx.Context, malgo.Capture, in)
		if err != nil {
			return nil, fmt.Errorf("input_device: %w", err)
		}
	}
	sink, err := endpoint(ctx.Context, malgo.Playback, out)
	if err != nil {
		return nil, fmt.Errorf("output_device: %w", err)
	}
	if sink.Channels != 2 {
		return nil, fmt.Errorf("Audio output must be stereo (2 channels). Got %d. Check audio.output_device", sink.Channels)
	}
	channels, channel := int(src.Channels), a.InputChannel
	if riff {
		channels, channel = 1, 0
	}
	r, err := newRoute(channels, channel, a.BlockFrames, mono)
	if err != nil {
		return nil, err
	}
	if !riff && a.AutoNAMDBu != nil {
		r.configureAutoNAM(a.AutoNAMDBu)
		if label := mono.InputTrimLabel(); label != "" {
			fmt.Fprintln(w, "Stage 1 IN", label)
		}
	}
	if !riff && a.RoomPercent > 0 {
		r.configureAmbience(a)
		fmt.Fprintf(w, "Stereo room %d%%\n", a.RoomPercent)
	}
	r.analysis = analysis
	r.recording = rec
	s.route = r
	var cfg malgo.DeviceConfig
	callbacks := r.callbacks(d)
	if riff {
		cfg = riffDevice(a, &out)
		callbacks.Data = source(r)
	} else {
		cfg = duplex(a, &in, &out, src.Channels)
		r.configureVariable(&cfg, d)
		if cfg.NoFixedSizedCallback != 0 {
			fmt.Fprintln(w, "Experimental variable callbacks enabled")
		}
	}
	var p periods
	ctx.SetLogProc(p.observe)
	dev, err := malgo.InitDevice(ctx.Context, cfg, callbacks)
	ctx.SetLogProc(nil)
	if d != nil {
		d.InputPeriod = periodValue(p.capture.Load())
		d.OutputPeriod = periodValue(p.playback.Load())
		d.CaptureBytes, d.PlaybackBytes = p.input.Load(), p.output.Load()
	}
	if err != nil {
		return nil, fmt.Errorf("audio device: %w", err)
	}
	s.dev = dev
	if riff {
		fmt.Fprintf(w, "Playback only → L/R, requested output %d Hz / %d frames\n", a.SampleRateHz, a.BlockFrames)
	} else {
		fmt.Fprintf(w, "Requested %d Hz / %d frames, input %d channels, index %d → L/R\n", a.SampleRateHz, a.BlockFrames, src.Channels, a.InputChannel)
		fmt.Fprintf(w, "PulseAudio source/sink %d/%d Hz, input/output streams %d/%d Hz\n", src.SampleRate, sink.SampleRate, dev.CaptureInternalSampleRate(), dev.PlaybackInternalSampleRate())
		reportPeriod(w, "Input", p.capture.Load(), cfg.PeriodSizeInFrames)
	}
	if (!riff && src.SampleRate != cfg.SampleRate) || sink.SampleRate != cfg.SampleRate {
		fmt.Fprintln(w, "Source or sink rate differs from the request. The server may resample audio")
	}
	reportPeriod(w, "Output", p.playback.Load(), cfg.PeriodSizeInFrames)
	badCapture := !riff && (dev.CaptureInternalSampleRate() != cfg.SampleRate || dev.CaptureFormat() != malgo.FormatF32 ||
		dev.CaptureChannels() != src.Channels || dev.CaptureInternalChannels() != src.Channels)
	if badCapture || dev.SampleRate() != cfg.SampleRate || dev.PlaybackInternalSampleRate() != cfg.SampleRate ||
		dev.PlaybackFormat() != malgo.FormatF32 || dev.PlaybackChannels() != 2 || dev.PlaybackInternalChannels() != 2 {
		return nil, errors.New("Stream format mismatch. Check for 48 kHz, F32 and the configured channel count")
	}
	if err := dev.Start(); err != nil {
		return nil, fmt.Errorf("Cannot start audio: %w", err)
	}
	s.started = true
	ready = true
	return s, nil
}

type stream struct {
	ctx         *malgo.AllocatedContext
	dev         *malgo.Device
	route       *route
	started     bool
	diagnostics *diagnostics
}

func (r *route) callbacks(d *diagnostics) malgo.DeviceCallbacks {
	cb := malgo.DeviceCallbacks{Data: r.data, Stop: func() {
		// A requested stop must silence output without reporting a device fault.
		firstFault := !r.closing.Load() && r.fault.CompareAndSwap(0, faultStopped)
		if firstFault && r.recording != nil {
			r.recording.fail()
		}
		if firstFault && d != nil {
			d.stopAt.Store(int64(d.now()) + 1)
		}
		r.stopped.Store(true)
	}}
	if d != nil {
		cb.Data = d.wrap(r)
	}
	return cb
}

func (s *stream) close() error {
	var err error
	if s.route != nil {
		s.route.closing.Store(true)
	}
	if s.started {
		s.route.active.Load().SetMuted(true)
		err = s.dev.Stop()
	}
	if s.dev != nil {
		s.dev.Uninit()
	}
	err = errors.Join(err, s.ctx.Uninit())
	s.ctx.Free()
	if s.diagnostics != nil {
		s.diagnostics.afterStop()
	}
	return err
}
