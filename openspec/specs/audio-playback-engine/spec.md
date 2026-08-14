# Audio Playback Engine Specification

## Requirements

### Requirement: Audio Decoding and Format Support
The audio playback engine SHALL support loading and decoding local audio files encoded in FLAC, MP3, WAV, and OGG formats using `gopxl/beep/v2`.

#### Scenario: Successfully loading a valid audio file
- **WHEN** the user or frontend invokes `LoadTrack(filePath)` with a valid supported audio file path
- **THEN** the engine decodes the format metadata (sample rate, channel count, duration, precision) and prepares the audio stream for playback.

#### Scenario: Loading an unsupported or non-existent file
- **WHEN** `LoadTrack(filePath)` is called with an invalid path or unsupported format
- **THEN** the engine returns a descriptive error without disrupting current playback or leaking file handles.

---

### Requirement: Playback State Management and Controls
The engine SHALL maintain a deterministic playback state (`Idle`, `Playing`, `Paused`, `Stopped`) and provide standard transport controls (`Play`, `Pause`, `TogglePlay`, `Stop`).

#### Scenario: Starting playback from loaded state
- **WHEN** `Play()` is invoked on a loaded track
- **THEN** the playback state transitions to `Playing`, samples stream to the speaker, and playback progress advances.

#### Scenario: Pausing and resuming playback
- **WHEN** `Pause()` is invoked while `Playing`
- **THEN** the stream pauses cleanly at the current position, the state transitions to `Paused`, and audio output stops without pops.
- **WHEN** `Play()` is subsequently invoked
- **THEN** playback resumes from the exact position where it was paused.

#### Scenario: Toggling playback state
- **WHEN** `TogglePlay()` is invoked while `Playing`
- **THEN** playback is paused; when invoked while `Paused` or `Stopped` (with a loaded track), playback resumes.

---

### Requirement: Output Resampling to Fixed Sample Rate
The audio engine SHALL standardize audio output on a fixed 48,000 Hz sample rate and dynamically resample input streams whose native sample rate differs from 48,000 Hz using high-quality sinc interpolation (Quality 4).

#### Scenario: Playing 44.1kHz audio on 48kHz speaker
- **WHEN** a 44,100 Hz CD-quality audio file is loaded and played
- **THEN** the engine inserts a `beep.Resample` stage with ratio `44100 / 48000` to ensure correct pitch and timing without re-initializing the underlying audio output driver.

#### Scenario: Playing 96kHz or 192kHz Hi-Res audio
- **WHEN** a high-resolution 96,000 Hz or 192,000 Hz FLAC file is played
- **THEN** the engine downsamples to 48,000 Hz using sinc filtering without audible aliasing or distortion.

---

### Requirement: Precise Seeking and Position Tracking
The engine SHALL provide sample-accurate seek capability clamped to `[0, duration]` and track playback position lock-free using atomic sample counters.

#### Scenario: Seeking to a valid timestamp
- **WHEN** `Seek(seconds)` is called with a timestamp within track duration
- **THEN** the underlying `StreamSeekCloser` seeks to the corresponding sample offset, the atomic sample counter is updated, and playback continues from the target timestamp.

#### Scenario: Seeking beyond track duration or negative offset
- **WHEN** `Seek(seconds)` is called with `seconds < 0` or `seconds > totalDuration`
- **THEN** the seek position is clamped to `0` or `totalDuration` respectively without panicking.

---

### Requirement: Volume Attenuation Control
The engine SHALL provide volume control with a range of `[0.0, 1.0]` mapping smoothly to logarithmic gain/attenuation.

#### Scenario: Adjusting volume level
- **WHEN** `SetVolume(volume)` is invoked with a value between 0.0 and 1.0
- **THEN** the engine adjusts the gain stage accordingly; setting 0.0 silences output and 1.0 represents 0 dB unity gain.

#### Scenario: Clamping invalid volume values
- **WHEN** `SetVolume(volume)` is invoked with a value `< 0.0` or `> 1.0`
- **THEN** the value is clamped to `0.0` or `1.0` respectively.

---

### Requirement: Thread Safety and Deadlock Prevention
The audio service SHALL enforce strict lock hierarchy (`AudioService.mu` before `speaker.Lock()`) and isolate audio thread callbacks from service locks via non-blocking channels.

#### Scenario: Track finishes playback naturally
- **WHEN** the audio stream reaches EOF during playback
- **THEN** a `beep.Callback` sends a track-end notification over a non-blocking channel to an internal worker goroutine without acquiring `AudioService.mu` inside the audio callback.

#### Scenario: Concurrent UI requests during playback
- **WHEN** concurrent RPC requests (`Seek`, `GetPlaybackState`, `SetVolume`) are received while audio thread is consuming buffers
- **THEN** operations execute safely without race conditions or deadlock.

---

### Requirement: Throttled IPC Progress Emission
The engine SHALL throttle playback progress events emitted to Wails v3 to approximately 150ms intervals while actively playing.

#### Scenario: Emitting progress ticks during playback
- **WHEN** the engine is in `Playing` state
- **THEN** a background ticker emits `playback:time` payloads containing current seconds, total duration, and progress ratio every ~150ms to the Wails runtime.

#### Scenario: Suppressing progress ticks when idle or paused
- **WHEN** the engine is in `Paused`, `Stopped`, or `Idle` state
- **THEN** the progress ticker ceases emitting events to avoid unnecessary IPC traffic.

---

### Requirement: Clean Stream Lifecycle on Rapid Skipping
The engine SHALL cleanly release file descriptors and previous stream resources when tracks are skipped rapidly.

#### Scenario: Rapid track skip sequence
- **WHEN** multiple `LoadTrack` requests occur in rapid succession
- **THEN** previous audio decoders and `os.File` handles are closed asynchronously in a background cleanup routine, preventing file descriptor leaks or access contention.
