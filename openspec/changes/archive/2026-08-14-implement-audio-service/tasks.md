## 1. Dependencies & Foundation

- [x] 1.1 Add `github.com/gopxl/beep/v2` and `github.com/ebitengine/oto/v3` to `go.mod`
- [x] 1.2 Create `backend/audio` package with models (`PlaybackState`, `TrackInfo`, `PlaybackTimePayload`) and error definitions

## 2. Audio Pipeline & Resampling

- [x] 2.1 Implement `PositionTrackingStreamer` wrapping resampled streams with downstream `atomic.Int64` sample counting
- [x] 2.2 Implement format decoders for FLAC, MP3, WAV, and OGG with duration and sample rate inspection
- [x] 2.3 Construct processing pipeline with Quality 4 sinc resampling (`beep.Resample`), volume control, and `beep.Ctrl`

## 3. Core AudioService Implementation

- [x] 3.1 Implement speaker initialization at 48kHz and non-blocking channel worker for track-end callbacks
- [x] 3.2 Implement transport controls (`LoadTrack`, `Play`, `Pause`, `TogglePlay`, `Stop`) with strict lock hierarchy (`AudioService.mu` -> `speaker.Lock()`)
- [x] 3.3 Implement sample-accurate `Seek` with duration clamping and `SetVolume` with gain calculation
- [x] 3.4 Implement asynchronous file descriptor cleanup to safely drain prior audio streams during rapid skips
- [x] 3.5 Implement 150ms background progress ticker emitting `playback:time` and `playback:state` Wails events

## 4. Wails Integration & Lifecycle

- [x] 4.1 Register `AudioService` and runtime event topics (`playback:time`, `playback:state`) in `main.go`
- [x] 4.2 Generate Wails v3 bindings and verify build integrity

## 5. Verification & Testing

- [x] 5.1 Write unit tests for state machine transitions, seek clamping, and atomic position tracking
- [x] 5.2 Write unit tests for volume attenuation math and decoder format selection
- [x] 5.3 Write concurrency tests simulating rapid track loading and seeking to verify deadlock freedom
