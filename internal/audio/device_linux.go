//go:build cgo

package audio

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync/atomic"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// miniaudio's PulseAudio ID is a NUL-terminated char[256], not the
// human-readable description. Reject aliases and monitor sources.
func pulseID(name string) (malgo.DeviceID, error) {
	var id malgo.DeviceID
	if len(name) == 0 || len(name) >= 256 || strings.ContainsAny(name, "\x00@") ||
		strings.TrimSpace(name) != name || name == "default" || strings.HasSuffix(name, ".monitor") ||
		name == "YOUR_INPUT" || name == "YOUR_OUTPUT" {
		return id, errors.New("固定機材の PulseAudio source / sink 名を指定してください")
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
		return malgo.DataFormat{}, errors.New("指定した名前と機材の形式を確認できません")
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
type periods struct{ capture, playback atomic.Uint32 }

func (p *periods) observe(msg string) {
	var dest *atomic.Uint32
	switch {
	case strings.HasPrefix(msg, "[PulseAudio] Capture actual attr:"):
		dest = &p.capture
	case strings.HasPrefix(msg, "[PulseAudio] Playback actual attr:"):
		dest = &p.playback
	default:
		return
	}
	_, value, ok := strings.Cut(msg, "; ")
	if !ok {
		return
	}
	key, number, ok := strings.Cut(value, "=")
	if !ok || (key != "periodSizeInFrames" && key != "internalPeriodSizeInFrames") {
		return
	}
	if n, err := strconv.ParseUint(strings.TrimSpace(number), 10, 32); err == nil {
		dest.Store(uint32(n))
	}
}

func reportPeriod(w io.Writer, name string, actual, want uint32) {
	switch actual {
	case 0:
		fmt.Fprintf(w, "%s period は取得不可（希望 %d frames）\n", name, want)
	case want:
		fmt.Fprintf(w, "%s period %d frames\n", name, actual)
	default:
		fmt.Fprintf(w, "%s period %d frames（希望 %d と異なります）\n", name, actual, want)
	}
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
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendPulseaudio}, malgo.ContextConfig{}, nil)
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
		return nil, fmt.Errorf("ステレオ出力が必要です（%d ch）", sink.Channels)
	}
	channels, channel := int(src.Channels), a.InputChannel
	if riff {
		channels, channel = 1, 0
	}
	r, err := newRoute(channels, channel, a.BlockFrames, mono)
	if err != nil {
		return nil, err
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
	}
	var p periods
	ctx.SetLogProc(p.observe)
	dev, err := malgo.InitDevice(ctx.Context, cfg, callbacks)
	ctx.SetLogProc(nil)
	if d != nil {
		d.InputPeriod = periodValue(p.capture.Load())
		d.OutputPeriod = periodValue(p.playback.Load())
	}
	if err != nil {
		return nil, fmt.Errorf("audio device: %w", err)
	}
	s.dev = dev
	if riff {
		fmt.Fprintf(w, "自動演奏 → NAM → L/R、出力 %d Hz / %d frames（希望）\n", a.SampleRateHz, a.BlockFrames)
	} else {
		fmt.Fprintf(w, "希望 %d Hz / %d frames、入力 %d ch の index %d → L/R\n", a.SampleRateHz, a.BlockFrames, src.Channels, a.InputChannel)
		fmt.Fprintf(w, "PulseAudio source/sink %d/%d Hz、入出力ストリーム %d/%d Hz\n", src.SampleRate, sink.SampleRate, dev.CaptureInternalSampleRate(), dev.PlaybackInternalSampleRate())
		reportPeriod(w, "入力", p.capture.Load(), cfg.PeriodSizeInFrames)
	}
	if (!riff && src.SampleRate != cfg.SampleRate) || sink.SampleRate != cfg.SampleRate {
		fmt.Fprintln(w, "source / sink のレートが希望値と異なります。サーバー側で変換される可能性があります")
	}
	reportPeriod(w, "出力", p.playback.Load(), cfg.PeriodSizeInFrames)
	badCapture := !riff && (dev.CaptureInternalSampleRate() != cfg.SampleRate || dev.CaptureFormat() != malgo.FormatF32 ||
		dev.CaptureChannels() != src.Channels || dev.CaptureInternalChannels() != src.Channels)
	if badCapture || dev.SampleRate() != cfg.SampleRate || dev.PlaybackInternalSampleRate() != cfg.SampleRate ||
		dev.PlaybackFormat() != malgo.FormatF32 || dev.PlaybackChannels() != 2 || dev.PlaybackInternalChannels() != 2 {
		return nil, errors.New("交渉後の形式が 48 kHz / F32 / 指定チャンネル数と一致しません")
	}
	if err := dev.Start(); err != nil {
		return nil, fmt.Errorf("開始: %w", err)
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
