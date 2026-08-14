package audio

import "errors"

// Common audio engine errors
var (
	ErrNoTrackLoaded     = errors.New("no track currently loaded")
	ErrUnsupportedFormat = errors.New("unsupported audio format")
	ErrInvalidSeek       = errors.New("seek offset is out of bounds")
	ErrPlaybackFailed    = errors.New("audio playback error")
)

// PlaybackState represents the transport state of the audio engine.
type PlaybackState string

const (
	StateIdle    PlaybackState = "idle"
	StatePlaying PlaybackState = "playing"
	StatePaused  PlaybackState = "paused"
	StateStopped PlaybackState = "stopped"
)

// TrackInfo encapsulates technical audio metadata for a loaded file.
type TrackInfo struct {
	FilePath   string  `json:"filePath"`
	Format     string  `json:"format"`
	SampleRate int     `json:"sampleRate"`
	Channels   int     `json:"channels"`
	Precision  int     `json:"precision"`
	Duration   float64 `json:"duration"` // in seconds
	TotalSamples int64 `json:"totalSamples"`
}

// PlaybackTimePayload represents the periodic telemetry emitted to Wails v3.
type PlaybackTimePayload struct {
	CurrentSeconds float64       `json:"currentSeconds"`
	TotalSeconds   float64       `json:"totalSeconds"`
	Progress       float64       `json:"progress"` // 0.0 to 1.0
	State          PlaybackState `json:"state"`
}
