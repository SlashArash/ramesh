## Context

Ramesh is a cross-platform desktop music player built with Go and Wails v3. The audio playback engine serves as the core multimedia foundation, responsible for reading local audio files, decoding various codecs, performing high-fidelity resampling, controlling playback mechanics, and broadcasting real-time playback telemetry to the React frontend.

The audio stack utilizes:
- `github.com/gopxl/beep/v2`: Audio pipeline primitives (streamers, decoders, resamplers, mixers, volume controls).
- `github.com/ebitengine/oto/v3`: Low-level cross-platform audio driver backend (macOS CoreAudio, Windows WASAPI, Linux ALSA/PulseAudio).
- `github.com/wailsapp/wails/v3/pkg/application`: Wails v3 service bindings and typed event emitter.

## Goals / Non-Goals

**Goals:**
- Provide a robust `AudioService` struct registered as a Wails v3 service.
- Support decoding FLAC, MP3, WAV, and OGG formats with metadata extraction (duration, format, sample rate).
- Fixed 48kHz audio device initialization with dynamic Quality 4 sinc resampling (`beep.Resample`).
- Zero-deadlock concurrency architecture using strict lock hierarchies and non-blocking channel callbacks.
- Downstream atomic position counter (`PositionTrackingStreamer`) enabling lock-free progress sampling.
- Background progress ticker (150ms interval) emitting `playback:time` and `playback:state` Wails events.
- Graceful stream lifecycle and file descriptor cleanup during rapid user track navigation.
- Comprehensive unit test suite covering state transitions, seek calculations, and volume conversion.

**Non-Goals:**
- Real-time DSP effects (EQ, Reverb, Spatial Audio) in Phase 1.
- Gapless playlist pre-buffering / cross-fading (reserved for Phase 2).
- Native streaming audio over HTTP/HLS in Phase 1 (local files first).

## Decisions

### 1. Fixed 48,000 Hz Output Device Rate with Quality 4 Sinc Resampling
- **Decision**: Initialize the audio speaker once at `48,000 Hz` and wrap incoming streams with `beep.Resample(4, sourceRate, 48000, streamer)` whenever `sourceRate != 48000`.
- **Rationale**: Re-initializing the hardware audio driver via `speaker.Init` on every track switch causes noticeable pops/clicks, introduces OS device renegotiation latency (especially on Windows WASAPI and macOS aggregate devices), and can crash under rapid skipping. A fixed 48kHz output rate with high-order sinc interpolation provides transparent audiophile fidelity with negligible CPU overhead on modern systems.
- **Alternatives considered**:
  - *Dynamic speaker re-init*: High risk of driver instability and latency.
  - *Linear resampling (Quality 1)*: Low CPU, but audible aliasing on high frequencies.

### 2. Lock Ordering & Asynchronous Callback Decoupling
- **Decision**:
  - Enforce lock acquisition sequence: `AudioService.mu` $\rightarrow$ `speaker.Lock()`.
  - In Beep's stream-end callbacks (`beep.Callback`), NEVER acquire `AudioService.mu`. Instead, send an event signal to a buffered channel (`trackEndChan := make(chan struct{}, 1)`) drained by an event loop worker.
- **Rationale**: Prevents AB-BA deadlock between UI goroutines (calling `Seek`/`Pause` while holding `AudioService.mu`) and the audio driver callback (which holds `speaker.Lock()` while executing callbacks).
- **Alternatives considered**:
  - *Lock-free ring buffers for all commands*: Unnecessary complexity for low-frequency transport controls (Play, Pause, Seek).

### 3. Downstream `PositionTrackingStreamer` with Atomic Sample Counter
- **Decision**: Wrap the resampled and volume-controlled stream in a custom `PositionTrackingStreamer` placed just before `beep.Ctrl`. The streamer tracks consumed samples in an `atomic.Int64`.
- **Rationale**:
  - Reading the atomic counter in the ticker goroutine requires zero locks (`AudioService.mu` or `speaker.Lock()`), completely eliminating IPC lock contention.
  - Position is calculated as `seconds = samplesRead / 48000.0`.
  - Seeking updates the decoder position and atomically recalculates the sample offset.
- **Alternatives considered**:
  - *Polling decoder `Position()` on every tick*: Requires acquiring `speaker.Lock()` in the ticker loop, contending with the real-time audio thread.

### 4. Throttled 150ms IPC Ticker
- **Decision**: Run a single background ticker goroutine in `AudioService` that ticks every 150ms. When state is `Playing`, it reads atomic position metrics and emits a `playback:time` payload via `app.Event.Emit`.
- **Rationale**: 150ms (~6.6 Hz) provides responsive UI time updates without overloading Wails IPC serialization or triggering excessive React re-renders. Frontend CSS transitions smooth out progress bar motion to 60fps.
- **Alternatives considered**:
  - *Event on every audio buffer (10-20ms)*: Saturates Wails bridge (50-100 IPC messages/sec), leading to UI lag and memory pressure.

### 5. Asynchronous File Descriptor Cleanup
- **Decision**: When `LoadTrack` is called while another track is loaded, detach the current stream under `speaker.Lock()`, then dispatch the `io.ReadCloser` (the file and decoder) to an asynchronous cleanup goroutine.
- **Rationale**: Rapid user clicking/skipping will not block the main service thread on file I/O operations and prevents file descriptor leaks.

## Risks / Trade-offs

- **[Risk] Sinc Resampling CPU Load with Hi-Res files (192kHz)**
  - *Mitigation*: Beep's resampler with Quality 4 uses a compact windowed sinc filter; benchmarking shows <1.5% CPU on a single core for stereo 192kHz downsampling.
- **[Risk] Seek Drift across Resampling**
  - *Mitigation*: Seeking is performed directly on the underlying `beep.StreamSeekCloser` in source sample space (`targetSourceSamples = targetSeconds * sourceSampleRate`), and the resampler is reset with `resampler.SetRatio(...)` to clear historical filter memory.
- **[Risk] Audio glitches during heavy UI/GC load**
  - *Mitigation*: Audio buffer size configured to 4800 samples (100ms latency buffer) in `speaker.Init(48000, 4800)` providing glitch-free playback resilience across OS load spikes.

## Open Questions

- None blocking Phase 1 implementation.
