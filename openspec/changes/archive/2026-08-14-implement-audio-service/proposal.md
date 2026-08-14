## Why

Ramesh requires a studio-grade, cross-platform audio playback engine to play local audio files (FLAC, MP3, WAV, AAC, OGG) with high fidelity and responsive control. This change establishes the core audio playback backend using Go, `gopxl/beep/v2`, and `ebitengine/oto/v3`, delivering thread-safe controls, dynamic resampling, robust stream lifecycle management, and throttled IPC events to Wails v3.

## What Changes

- Implement core `AudioService` in Go integrated with Wails v3 service binding and runtime event system.
- Provide playback controls: `Play()`, `Pause()`, `TogglePlay()`, `Seek(seconds)`, `SetVolume(volume)`, `LoadTrack(path)`, `GetPlaybackState()`.
- Standardize audio output pipeline on fixed 48,000 Hz sample rate with high-precision sinc interpolation (`beep.Resample` Quality 4) to handle heterogeneous audio formats without driver re-initialization.
- Add downstream `PositionTrackingStreamer` with atomic sample counters for lock-free, zero-overhead playback position tracking.
- Implement a 150ms background progress ticker that emits throttled `playback:time` and `playback:state` events to the frontend bridge without saturating IPC.
- Establish strict lock ordering (`AudioService.mu` -> `speaker.Lock()`) and non-blocking channel signaling for stream-end callbacks to eliminate deadlocks.
- Cleanly drain and close previous `io.ReadCloser` file descriptors during rapid track skips.
- Add unit tests covering state transitions, seek clamping, and volume decibel attenuation math.

## Capabilities

### New Capabilities
- `audio-playback-engine`: Core Go audio decoding, playback controls, format resampling, thread-safe synchronization, and Wails v3 IPC event emissions.

### Modified Capabilities
<!-- No existing capabilities to modify -->

## Impact

- **Backend**: Adds `github.com/gopxl/beep/v2` and `github.com/ebitengine/oto/v3` dependencies in `go.mod`.
- **Services**: Registers `AudioService` in `main.go` under Wails v3 application services.
- **Events**: Introduces `playback:time`, `playback:state`, and `playback:track_end` event topics.
- **Frontend**: Exposes Wails bindings and event listeners for the Obsidian Studio Now Playing dock and visualizers.
