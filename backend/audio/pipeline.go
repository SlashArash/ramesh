package audio

import (
	"math"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/effects"
)

const (
	// OutputSampleRate is the fixed target sample rate for the hardware speaker.
	OutputSampleRate = beep.SampleRate(48000)

	// ResampleQuality defines the sinc filter quality (4 = high-precision sinc interpolation).
	ResampleQuality = 4

	// DefaultBufferSize is 4800 samples = 100ms latency buffer at 48kHz.
	DefaultBufferSize = 4800
)

// LinearToVolumeGain converts a linear volume slider [0.0, 1.0] to an effects.Volume (Base 2) value.
// v = 1.0 -> 0.0 gain (unity / 100%)
// v = 0.5 -> -1.0 gain (50% amplitude)
// v = 0.0 -> silent
func LinearToVolumeGain(v float64) (gain float64, silent bool) {
	if v <= 0.0001 {
		return -100.0, true
	}
	if v >= 1.0 {
		return 0.0, false
	}
	// log2(v) gives exact amplitude scaling when effects.Volume.Base == 2
	return math.Log2(v), false
}

// AudioPipeline encapsulates the complete streamer processing graph for a track.
type AudioPipeline struct {
	RawStreamer   beep.StreamSeekCloser
	Resampler     *beep.Resampler
	VolumeEffect  *effects.Volume
	Tracker       *PositionTrackingStreamer
	Ctrl          *beep.Ctrl
	SourceFormat  beep.Format
	TargetRate    beep.SampleRate
	TotalSamples  int64 // In target sample rate domain
}

// BuildPipeline creates a full audio processing pipeline:
// RawStreamer -> Resample(if needed) -> Volume -> PositionTracker -> Ctrl -> EndCallback
func BuildPipeline(
	streamer beep.StreamSeekCloser,
	format beep.Format,
	initialVolume float64,
	onEnd func(),
) *AudioPipeline {
	var currentStream beep.Streamer = streamer

	var resampler *beep.Resampler
	if format.SampleRate != OutputSampleRate {
		resampler = beep.Resample(ResampleQuality, format.SampleRate, OutputSampleRate, currentStream)
		currentStream = resampler
	}

	gain, silent := LinearToVolumeGain(initialVolume)
	vol := &effects.Volume{
		Streamer: currentStream,
		Base:     2,
		Volume:   gain,
		Silent:   silent,
	}

	tracker := NewPositionTrackingStreamer(vol)

	var finalStream beep.Streamer = tracker
	if onEnd != nil {
		finalStream = beep.Seq(tracker, beep.Callback(onEnd))
	}

	ctrl := &beep.Ctrl{
		Streamer: finalStream,
		Paused:   false,
	}

	// Calculate total output samples in 48kHz space
	sourceSamples := int64(streamer.Len())
	totalTargetSamples := int64(math.Round(float64(sourceSamples) * float64(OutputSampleRate) / float64(format.SampleRate)))

	return &AudioPipeline{
		RawStreamer:  streamer,
		Resampler:    resampler,
		VolumeEffect: vol,
		Tracker:      tracker,
		Ctrl:         ctrl,
		SourceFormat: format,
		TargetRate:   OutputSampleRate,
		TotalSamples: totalTargetSamples,
	}
}

// SetVolume updates the gain on the volume effect.
func (p *AudioPipeline) SetVolume(v float64) {
	if p.VolumeEffect == nil {
		return
	}
	gain, silent := LinearToVolumeGain(v)
	p.VolumeEffect.Volume = gain
	p.VolumeEffect.Silent = silent
}

// Seek moves playback to the target timestamp in seconds.
func (p *AudioPipeline) Seek(seconds float64) error {
	if p.RawStreamer == nil {
		return ErrNoTrackLoaded
	}

	totalDuration := float64(p.RawStreamer.Len()) / float64(p.SourceFormat.SampleRate)
	if seconds < 0 {
		seconds = 0
	}
	if seconds > totalDuration {
		seconds = totalDuration
	}

	targetSourceSample := int(math.Round(seconds * float64(p.SourceFormat.SampleRate)))
	if targetSourceSample > p.RawStreamer.Len() {
		targetSourceSample = p.RawStreamer.Len()
	}

	if err := p.RawStreamer.Seek(targetSourceSample); err != nil {
		return err
	}

	// If resampled, reset resampler ratio to flush internal filter buffers
	if p.Resampler != nil {
		p.Resampler.SetRatio(float64(p.SourceFormat.SampleRate) / float64(p.TargetRate))
	}

	// Update atomic tracker to the target target-rate sample offset
	targetTargetSample := int64(math.Round(seconds * float64(p.TargetRate)))
	p.Tracker.SetSamples(targetTargetSample)

	return nil
}
