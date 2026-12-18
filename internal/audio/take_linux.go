//go:build cgo

package audio

import (
	"errors"
	"sync/atomic"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/recording"
)

// PlayTake never resolves a source or constructs a live route.
func PlayTake(a config.Audio, p *recording.Player, controls func() error) (err error) {
	id, err := pulseID(a.OutputDevice)
	if err != nil {
		return err
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendPulseaudio}, malgo.ContextConfig{}, nil)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, ctx.Uninit()); ctx.Free() }()
	sink, err := endpoint(ctx.Context, malgo.Playback, id)
	if err != nil {
		return err
	}
	if sink.Channels != 2 || sink.SampleRate != recording.Rate {
		return errors.New("Expected a 48 kHz stereo output")
	}
	return runTake(ctx.Context, riffDevice(a, &id), p, controls)
}

func runTake(ctx malgo.Context, cfg malgo.DeviceConfig, p *recording.Player, controls func() error) (err error) {
	var fault, closing atomic.Bool
	fail := func() { p.Stop(); fault.Store(true) }
	dev, err := malgo.InitDevice(ctx, cfg, malgo.DeviceCallbacks{
		Data: func(out, _ []byte, frames uint32) {
			if frames == 0 || frames > cfg.PeriodSizeInFrames || len(out) != int(frames)*8 {
				clear(out)
				fail()
				return
			}
			p.Render(out)
		},
		Stop: func() {
			if !closing.Load() {
				fail()
			}
		},
	})
	if err != nil {
		return err
	}
	defer dev.Uninit()
	if dev.SampleRate() != recording.Rate || dev.PlaybackInternalSampleRate() != recording.Rate ||
		dev.PlaybackFormat() != malgo.FormatF32 || dev.PlaybackChannels() != 2 || dev.PlaybackInternalChannels() != 2 {
		return errors.New("Expected a 48 kHz F32 stereo stream")
	}
	if err = dev.Start(); err != nil {
		return err
	}
	defer func() {
		p.Stop()
		closing.Store(true)
		err = errors.Join(err, dev.Stop())
		if fault.Load() {
			err = errors.Join(err, errors.New("Recording playback device failed"))
		}
	}()
	err = controls()
	// Keep feeding silence while the last submitted period leaves the queue.
	if p.Finished() {
		time.Sleep(100 * time.Millisecond)
	}
	return err
}
