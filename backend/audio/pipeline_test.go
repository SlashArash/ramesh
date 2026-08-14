package audio

import (
	"math"
	"testing"

	"github.com/gopxl/beep/v2"
)

// mockStreamer implements beep.StreamSeekCloser in memory for unit tests.
type mockStreamer struct {
	samples      [][2]float64
	pos          int
	err          error
	closed       bool
	customSampleRate beep.SampleRate
}

func newMockStreamer(numSamples int, sampleRate beep.SampleRate) *mockStreamer {
	s := make([][2]float64, numSamples)
	for i := 0; i < numSamples; i++ {
		val := math.Sin(float64(i) * 0.1)
		s[i] = [2]float64{val, val}
	}
	return &mockStreamer{
		samples:          s,
		customSampleRate: sampleRate,
	}
}

func (m *mockStreamer) Stream(samples [][2]float64) (int, bool) {
	if m.pos >= len(m.samples) {
		return 0, false
	}
	n := copy(samples, m.samples[m.pos:])
	m.pos += n
	return n, true
}

func (m *mockStreamer) Err() error {
	return m.err
}

func (m *mockStreamer) Len() int {
	return len(m.samples)
}

func (m *mockStreamer) Position() int {
	return m.pos
}

func (m *mockStreamer) Seek(p int) error {
	if p < 0 {
		p = 0
	}
	if p > len(m.samples) {
		p = len(m.samples)
	}
	m.pos = p
	return nil
}

func (m *mockStreamer) Close() error {
	m.closed = true
	return nil
}

func TestPositionTrackingStreamer(t *testing.T) {
	mock := newMockStreamer(1000, 48000)
	tracker := NewPositionTrackingStreamer(mock)

	buf := make([][2]float64, 250)
	n, ok := tracker.Stream(buf)
	if !ok || n != 250 {
		t.Fatalf("expected to stream 250 samples, got %d (ok=%v)", n, ok)
	}

	if tracker.Samples() != 250 {
		t.Fatalf("expected atomic samples counter 250, got %d", tracker.Samples())
	}

	// Stream another chunk
	n, ok = tracker.Stream(buf)
	if !ok || n != 250 {
		t.Fatalf("expected second chunk 250 samples, got %d", n)
	}
	if tracker.Samples() != 500 {
		t.Fatalf("expected atomic samples counter 500, got %d", tracker.Samples())
	}

	// Test SetSamples / Reset
	tracker.SetSamples(100)
	if tracker.Samples() != 100 {
		t.Fatalf("expected 100 after SetSamples, got %d", tracker.Samples())
	}

	tracker.Reset()
	if tracker.Samples() != 0 {
		t.Fatalf("expected 0 after Reset, got %d", tracker.Samples())
	}
}

func TestLinearToVolumeGain(t *testing.T) {
	tests := []struct {
		linear      float64
		expectGain  float64
		expectSilent bool
	}{
		{linear: 1.0, expectGain: 0.0, expectSilent: false},
		{linear: 0.5, expectGain: -1.0, expectSilent: false},
		{linear: 0.25, expectGain: -2.0, expectSilent: false},
		{linear: 0.0, expectGain: -100.0, expectSilent: true},
		{linear: -0.5, expectGain: -100.0, expectSilent: true},
		{linear: 1.5, expectGain: 0.0, expectSilent: false},
	}

	for _, tc := range tests {
		gain, silent := LinearToVolumeGain(tc.linear)
		if silent != tc.expectSilent {
			t.Errorf("LinearToVolumeGain(%f) silent = %v; want %v", tc.linear, silent, tc.expectSilent)
		}
		if !silent && math.Abs(gain-tc.expectGain) > 0.001 {
			t.Errorf("LinearToVolumeGain(%f) gain = %f; want %f", tc.linear, gain, tc.expectGain)
		}
	}
}

func TestBuildPipelineAndSeek(t *testing.T) {
	// 44.1kHz audio with 44100 samples (1.0 second duration)
	format := beep.Format{
		SampleRate:  44100,
		NumChannels: 2,
		Precision:   2,
	}
	mock := newMockStreamer(44100, format.SampleRate)

	ended := false
	onEnd := func() {
		ended = true
	}

	pipeline := BuildPipeline(mock, format, 0.8, onEnd)
	_ = ended
	if pipeline.Resampler == nil {
		t.Fatal("expected resampler to be active for 44.1kHz input")
	}

	if pipeline.TotalSamples != 48000 {
		t.Fatalf("expected total target samples 48000 at 48kHz, got %d", pipeline.TotalSamples)
	}

	// Seek to 0.5s
	err := pipeline.Seek(0.5)
	if err != nil {
		t.Fatalf("unexpected seek error: %v", err)
	}
	if mock.pos != 22050 {
		t.Fatalf("expected mock position 22050 for 0.5s seek, got %d", mock.pos)
	}
	if pipeline.Tracker.Samples() != 24000 {
		t.Fatalf("expected tracker samples 24000 at 48kHz for 0.5s, got %d", pipeline.Tracker.Samples())
	}

	// Seek clamped bounds: negative
	err = pipeline.Seek(-1.0)
	if err != nil || mock.pos != 0 {
		t.Fatalf("expected mock position 0 for negative seek, got %d", mock.pos)
	}

	// Seek clamped bounds: past duration
	err = pipeline.Seek(10.0)
	if err != nil || mock.pos != 44100 {
		t.Fatalf("expected mock position 44100 for over-duration seek, got %d", mock.pos)
	}
}
