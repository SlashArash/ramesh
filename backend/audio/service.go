package audio

import (
	"fmt"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gopxl/beep/v2/speaker"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// AudioService is the central audio playback engine exposed to Wails v3.
type AudioService struct {
	mu                 sync.RWMutex
	app                *application.App
	speakerInitialized bool

	currentAudio *DecodedAudio
	pipeline     *AudioPipeline
	state        PlaybackState
	volume       float64 // 0.0 to 1.0

	trackEndChan chan struct{}
	stopChan     chan struct{}
	tickerDone   chan struct{}
	closed       atomic.Bool
}

// NewAudioService initializes a new AudioService instance.
func NewAudioService() *AudioService {
	s := &AudioService{
		state:        StateIdle,
		volume:       1.0,
		trackEndChan: make(chan struct{}, 8),
		stopChan:     make(chan struct{}),
		tickerDone:   make(chan struct{}),
	}
	go s.trackEndWorker()
	go s.progressTickerWorker()
	return s
}

// SetApp binds the Wails v3 application instance.
func (s *AudioService) SetApp(app *application.App) {
	s.mu.Lock()
	s.app = app
	s.mu.Unlock()
}

// initSpeaker ensures the hardware speaker is initialized at the standard 48kHz output rate.
// Caller must NOT hold speaker.Lock().
func (s *AudioService) initSpeaker() error {
	if s.speakerInitialized {
		return nil
	}
	err := speaker.Init(OutputSampleRate, DefaultBufferSize)
	if err != nil {
		return fmt.Errorf("failed to initialize speaker driver: %w", err)
	}
	s.speakerInitialized = true
	return nil
}

// LoadTrack decodes the specified file and prepares the audio pipeline for playback.
func (s *AudioService) LoadTrack(filePath string) (*TrackInfo, error) {
	decoded, err := DecodeFile(filePath)
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if err := s.initSpeaker(); err != nil {
		_ = decoded.File.Close()
		return nil, err
	}

	// Safely detach previous track and drain file handles asynchronously
	if s.pipeline != nil {
		speaker.Lock()
		if s.pipeline.Ctrl != nil {
			s.pipeline.Ctrl.Paused = true
		}
		speaker.Unlock()
	}
	s.closeAudioAsync(s.currentAudio)

	onEnd := func() {
		select {
		case s.trackEndChan <- struct{}{}:
		default:
		}
	}

	pipeline := BuildPipeline(decoded.Streamer, decoded.Format, s.volume, onEnd)

	speaker.Lock()
	speaker.Clear()
	speaker.Play(pipeline.Ctrl)
	pipeline.Ctrl.Paused = true
	speaker.Unlock()

	s.currentAudio = decoded
	s.pipeline = pipeline
	s.state = StatePaused

	s.emitEventLocked("playback:state", string(s.state))
	s.emitPlaybackTimeLocked()

	return &decoded.Info, nil
}

// Play begins or resumes playback of the loaded track.
func (s *AudioService) Play() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pipeline == nil {
		return ErrNoTrackLoaded
	}

	if s.speakerInitialized {
		speaker.Lock()
	}
	s.pipeline.Ctrl.Paused = false
	if s.speakerInitialized {
		speaker.Unlock()
	}

	s.state = StatePlaying
	s.emitEventLocked("playback:state", string(s.state))
	return nil
}

// Pause suspends playback while maintaining current position.
func (s *AudioService) Pause() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pipeline == nil {
		return ErrNoTrackLoaded
	}

	if s.speakerInitialized {
		speaker.Lock()
	}
	s.pipeline.Ctrl.Paused = true
	if s.speakerInitialized {
		speaker.Unlock()
	}

	s.state = StatePaused
	s.emitEventLocked("playback:state", string(s.state))
	s.emitPlaybackTimeLocked()
	return nil
}

// TogglePlay toggles between playing and paused states.
func (s *AudioService) TogglePlay() error {
	s.mu.RLock()
	st := s.state
	s.mu.RUnlock()

	if st == StatePlaying {
		return s.Pause()
	}
	return s.Play()
}

// Stop pauses playback and rewinds to the beginning of the track.
func (s *AudioService) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pipeline == nil {
		return ErrNoTrackLoaded
	}

	if s.speakerInitialized {
		speaker.Lock()
	}
	s.pipeline.Ctrl.Paused = true
	_ = s.pipeline.Seek(0)
	if s.speakerInitialized {
		speaker.Unlock()
	}

	s.state = StateStopped
	s.emitEventLocked("playback:state", string(s.state))
	s.emitPlaybackTimeLocked()
	return nil
}

// Seek repositions playback to the given timestamp in seconds.
func (s *AudioService) Seek(seconds float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pipeline == nil {
		return ErrNoTrackLoaded
	}

	if s.speakerInitialized {
		speaker.Lock()
	}
	err := s.pipeline.Seek(seconds)
	if s.speakerInitialized {
		speaker.Unlock()
	}

	if err != nil {
		return err
	}

	s.emitPlaybackTimeLocked()
	return nil
}

// SetVolume adjusts output gain smoothly (volume range: [0.0, 1.0]).
func (s *AudioService) SetVolume(volume float64) error {
	if volume < 0.0 {
		volume = 0.0
	} else if volume > 1.0 {
		volume = 1.0
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.volume = volume
	if s.pipeline != nil {
		if s.speakerInitialized {
			speaker.Lock()
		}
		s.pipeline.SetVolume(volume)
		if s.speakerInitialized {
			speaker.Unlock()
		}
	}
	return nil
}

// GetPlaybackState returns current telemetry information.
func (s *AudioService) GetPlaybackState() (*PlaybackTimePayload, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.getPlaybackStateLocked(), nil
}

func (s *AudioService) getPlaybackStateLocked() *PlaybackTimePayload {
	if s.pipeline == nil || s.currentAudio == nil {
		return &PlaybackTimePayload{
			CurrentSeconds: 0,
			TotalSeconds:   0,
			Progress:       0,
			State:          s.state,
		}
	}

	samples := s.pipeline.Tracker.Samples()
	currentSec := float64(samples) / float64(OutputSampleRate)
	totalSec := s.currentAudio.Info.Duration
	progress := 0.0
	if totalSec > 0 {
		progress = math.Min(1.0, math.Max(0.0, currentSec/totalSec))
	}

	return &PlaybackTimePayload{
		CurrentSeconds: currentSec,
		TotalSeconds:   totalSec,
		Progress:       progress,
		State:          s.state,
	}
}

// closeAudioAsync closes the previous audio file and stream in a background goroutine.
func (s *AudioService) closeAudioAsync(audio *DecodedAudio) {
	if audio == nil {
		return
	}
	go func() {
		if audio.Streamer != nil {
			_ = audio.Streamer.Close()
		}
		if audio.File != nil {
			_ = audio.File.Close()
		}
	}()
}

// trackEndWorker listens for track-end events without holding speaker.Lock().
func (s *AudioService) trackEndWorker() {
	for {
		select {
		case <-s.stopChan:
			return
		case <-s.trackEndChan:
			s.handleTrackEnd()
		}
	}
}

func (s *AudioService) handleTrackEnd() {
	s.mu.Lock()
	if s.state == StatePlaying {
		s.state = StateStopped
		if s.pipeline != nil {
			if s.speakerInitialized {
				speaker.Lock()
			}
			s.pipeline.Ctrl.Paused = true
			_ = s.pipeline.Seek(0)
			if s.speakerInitialized {
				speaker.Unlock()
			}
		}
	}
	filePath := ""
	if s.currentAudio != nil {
		filePath = s.currentAudio.Info.FilePath
	}
	s.emitEventLocked("playback:track_end", filePath)
	s.emitEventLocked("playback:state", string(StateStopped))
	s.emitPlaybackTimeLocked()
	s.mu.Unlock()
}

// progressTickerWorker runs a 150ms ticker that broadcasts playback progress to Wails v3.
func (s *AudioService) progressTickerWorker() {
	ticker := time.NewTicker(150 * time.Millisecond)
	defer ticker.Stop()
	defer close(s.tickerDone)

	for {
		select {
		case <-s.stopChan:
			return
		case <-ticker.C:
			s.mu.RLock()
			isPlaying := s.state == StatePlaying && s.pipeline != nil && s.currentAudio != nil
			if isPlaying {
				s.emitPlaybackTimeLocked()
			}
			s.mu.RUnlock()
		}
	}
}

func (s *AudioService) emitPlaybackTimeLocked() {
	payload := s.getPlaybackStateLocked()
	if s.app != nil {
		s.app.Event.Emit("playback:time", payload)
	}
}

func (s *AudioService) emitEventLocked(name string, data any) {
	if s.app != nil {
		s.app.Event.Emit(name, data)
	}
}

// Close gracefully terminates the background worker and releases audio resources.
func (s *AudioService) Close() error {
	if s.closed.Swap(true) {
		return nil
	}

	close(s.stopChan)
	<-s.tickerDone

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pipeline != nil {
		if s.speakerInitialized {
			speaker.Lock()
		}
		if s.pipeline.Ctrl != nil {
			s.pipeline.Ctrl.Paused = true
		}
		if s.speakerInitialized {
			speaker.Clear()
			speaker.Unlock()
		}
	}
	s.closeAudioAsync(s.currentAudio)
	s.currentAudio = nil
	s.pipeline = nil
	s.state = StateIdle
	return nil
}
