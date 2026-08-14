package audio

import (
	"sync"
	"testing"
	"time"

	"github.com/gopxl/beep/v2"
)

func TestAudioServiceStateTransitions(t *testing.T) {
	service := NewAudioService()
	defer func() {
		_ = service.Close()
	}()

	// Initial state should be Idle
	payload, err := service.GetPlaybackState()
	if err != nil {
		t.Fatalf("unexpected error getting initial state: %v", err)
	}
	if payload.State != StateIdle {
		t.Fatalf("expected state Idle, got %s", payload.State)
	}

	// Playing without track should return ErrNoTrackLoaded
	if err := service.Play(); err != ErrNoTrackLoaded {
		t.Fatalf("expected ErrNoTrackLoaded, got %v", err)
	}
	if err := service.Pause(); err != ErrNoTrackLoaded {
		t.Fatalf("expected ErrNoTrackLoaded, got %v", err)
	}
	if err := service.Seek(10); err != ErrNoTrackLoaded {
		t.Fatalf("expected ErrNoTrackLoaded, got %v", err)
	}

	// Manually inject a mock pipeline for testing without disk file dependencies
	format := beep.Format{
		SampleRate:  48000,
		NumChannels: 2,
		Precision:   2,
	}
	mock := newMockStreamer(96000, 48000) // 2.0s track
	pipeline := BuildPipeline(mock, format, 1.0, nil)

	service.mu.Lock()
	service.pipeline = pipeline
	service.currentAudio = &DecodedAudio{
		Streamer: mock,
		Format:   format,
		Info: TrackInfo{
			FilePath:     "/test/track.flac",
			Format:       "FLAC",
			SampleRate:   48000,
			Channels:     2,
			Precision:    2,
			Duration:     2.0,
			TotalSamples: 96000,
		},
	}
	service.state = StatePaused
	service.mu.Unlock()

	// Play
	t.Log("Testing Play()")
	if err := service.Play(); err != nil {
		t.Fatalf("failed to play: %v", err)
	}
	if service.state != StatePlaying {
		t.Fatalf("expected state Playing, got %s", service.state)
	}

	// Pause
	t.Log("Testing Pause()")
	if err := service.Pause(); err != nil {
		t.Fatalf("failed to pause: %v", err)
	}
	if service.state != StatePaused {
		t.Fatalf("expected state Paused, got %s", service.state)
	}

	// TogglePlay
	t.Log("Testing TogglePlay()")
	if err := service.TogglePlay(); err != nil {
		t.Fatalf("failed to toggle play: %v", err)
	}
	if service.state != StatePlaying {
		t.Fatalf("expected state Playing, got %s", service.state)
	}

	// Stop
	t.Log("Testing Stop()")
	if err := service.Stop(); err != nil {
		t.Fatalf("failed to stop: %v", err)
	}
	if service.state != StateStopped {
		t.Fatalf("expected state Stopped, got %s", service.state)
	}

	// Seek
	t.Log("Testing Seek()")
	if err := service.Seek(1.0); err != nil {
		t.Fatalf("failed to seek: %v", err)
	}
	payload, _ = service.GetPlaybackState()
	if payload.CurrentSeconds != 1.0 {
		t.Fatalf("expected current seconds 1.0, got %f", payload.CurrentSeconds)
	}
	if payload.Progress != 0.5 {
		t.Fatalf("expected progress 0.5, got %f", payload.Progress)
	}

	// SetVolume bounds
	t.Log("Testing SetVolume()")
	if err := service.SetVolume(0.75); err != nil {
		t.Fatalf("failed to set volume: %v", err)
	}
	if service.volume != 0.75 {
		t.Fatalf("expected volume 0.75, got %f", service.volume)
	}
	t.Log("Done with transitions")
}

func TestAudioServiceConcurrency(t *testing.T) {
	service := NewAudioService()
	defer func() {
		_ = service.Close()
	}()

	format := beep.Format{
		SampleRate:  48000,
		NumChannels: 2,
		Precision:   2,
	}

	mock := newMockStreamer(96000, 48000)
	service.mu.Lock()
	service.pipeline = BuildPipeline(mock, format, 1.0, nil)
	service.currentAudio = &DecodedAudio{
		Streamer: mock,
		Format:   format,
		Info: TrackInfo{
			Duration: 2.0,
		},
	}
	service.state = StatePlaying
	service.mu.Unlock()

	var wg sync.WaitGroup
	// Run 20 concurrent goroutines executing transport controls simultaneously
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				switch j % 5 {
				case 0:
					_ = service.Play()
				case 1:
					_ = service.Pause()
				case 2:
					_ = service.Seek(float64(j % 3))
				case 3:
					_ = service.SetVolume(0.5)
				case 4:
					_, _ = service.GetPlaybackState()
				}
				time.Sleep(time.Millisecond)
			}
		}(i)
	}

	wg.Wait()
}
