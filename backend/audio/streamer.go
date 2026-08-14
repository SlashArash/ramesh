package audio

import (
	"sync/atomic"

	"github.com/gopxl/beep/v2"
)

// PositionTrackingStreamer wraps a beep.Streamer and atomically tracks
// the number of output samples read from the stream.
type PositionTrackingStreamer struct {
	streamer    beep.Streamer
	samplesRead atomic.Int64
}

// NewPositionTrackingStreamer creates a new position tracker around the given streamer.
func NewPositionTrackingStreamer(streamer beep.Streamer) *PositionTrackingStreamer {
	return &PositionTrackingStreamer{
		streamer: streamer,
	}
}

// Stream reads audio samples from the underlying streamer and updates the atomic counter.
func (p *PositionTrackingStreamer) Stream(samples [][2]float64) (int, bool) {
	if p.streamer == nil {
		return 0, false
	}
	n, ok := p.streamer.Stream(samples)
	if n > 0 {
		p.samplesRead.Add(int64(n))
	}
	return n, ok
}

// Err returns any error from the underlying streamer.
func (p *PositionTrackingStreamer) Err() error {
	if p.streamer == nil {
		return nil
	}
	return p.streamer.Err()
}

// Samples returns the total number of samples streamed so far.
func (p *PositionTrackingStreamer) Samples() int64 {
	return p.samplesRead.Load()
}

// SetSamples overrides the atomic sample count (e.g. after seeking).
func (p *PositionTrackingStreamer) SetSamples(samples int64) {
	p.samplesRead.Store(samples)
}

// Reset zeroes the sample counter.
func (p *PositionTrackingStreamer) Reset() {
	p.samplesRead.Store(0)
}
