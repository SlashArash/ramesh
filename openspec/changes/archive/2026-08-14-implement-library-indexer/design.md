## Context

Ramesh is a cross-platform desktop music player (macOS, Windows, Linux) built with Go (Wails v3) and React. In Phase 1, we implemented the low-latency audio playback engine with Beep. In Phase 2, we must build the local library indexing and persistence subsystem capable of scanning 50,000+ tracks across `.mp3`, `.flac`, `.wav`, `.ogg`, `.m4a`, and `.alac` files with fast change detection, artwork extraction/caching, instant search (<5ms), and non-blocking Wails v3 service bindings.

## Goals / Non-Goals

**Goals:**
- Provide pure-Go, Cgo-free SQLite persistence via `modernc.org/sqlite` with zero C compiler toolchain dependencies.
- Index 50,000+ tracks in seconds using a bounded concurrent worker pool (`runtime.NumCPU * 2`) and fast `filepath.WalkDir` traversal.
- Implement incremental change detection using `(mtime, file_size)` stamps, skipping unchanged files in <0.01ms.
- Deliver sub-5ms multi-field search (title, artist, album, genre) powered by SQLite FTS5 synchronized with database triggers.
- Prevent database lock contention and UI freezing using a dedicated single-writer goroutine with batched `BEGIN IMMEDIATE` transactions (500–1000 items).
- Store album artwork in `os.UserCacheDir()` keyed by SHA-256 with folder art fallback (`cover.jpg`, `folder.jpg`) and stream directly to Wails frontend via `/api/artwork/{hash}` HTTP middleware.
- Expose a clean, strongly typed `LibraryService` with paginated queries and throttled (150ms) scan progress events.

**Non-Goals:**
- Online metadata scraping (e.g. MusicBrainz, Discogs, Last.fm API fetching) — reserved for future phases.
- ID3 tag writing / audio file tag editing on disk (read-only library indexer for Phase 2).
- Cloud storage syncing (e.g., Google Drive / Dropbox music sync).
- Smart/dynamic playlist generation engines.

## Decisions

### 1. Pure Go SQLite (`modernc.org/sqlite`) over Cgo (`mattn/go-sqlite3`)
- **Rationale**: Eliminates external C toolchain requirements (GCC, Clang, MinGW) across macOS, Windows, and Linux. Supports WAL mode and built-in FTS5 out of the box. Cgo trampoline latency is eliminated for in-process query execution.
- **Alternatives Considered**: `mattn/go-sqlite3` (requires cross-compilers for multi-platform builds); pure Go key-value stores like BadgerDB or bbolt (lacks SQL relational query expressions, sorting, pagination, and FTS5).

### 2. Hybrid Schema: Normalized Entities + Denormalized Query Columns
- **Rationale**: Maintain normalized `artists`, `albums`, and `folders` tables for relational integrity, while storing denormalized string columns (`title`, `artist`, `album`, `genre`) in `tracks`. This allows single-table scan and queue queries without multi-table SQL joins on every keystroke.
- **Alternatives Considered**: Fully normalized schema (expensive JOIN operations on 50,000 rows); fully denormalized single flat table (redundant storage, complex album/artist aggregation).

### 3. Producer-Consumer Worker Pool (`filepath.WalkDir` + `runtime.NumCPU * 2`)
- **Rationale**: `filepath.WalkDir` leverages `os.ReadDir` to avoid redundant `os.Lstat` syscalls. Bounding worker goroutines to `runtime.NumCPU * 2` prevents OS file descriptor exhaustion (`EMFILE`) while fully saturating multi-core CPUs.
- **Alternatives Considered**: Unbounded goroutines per file (triggers `EMFILE` on macOS default 256/1024 fd limits); single-threaded walk (underutilizes multi-core NVMe/SSD read bandwidth).

### 4. Fast Header Probing & Tag Fallbacks
- **Rationale**: Audio duration is extracted from container headers (FLAC STREAMINFO, MP3 Xing/Info/VBRI headers, WAV `fmt `/`data` chunks, MP4 `mvhd` atom) in microseconds rather than decoding PCM streams. Missing tags fall back to regex filename heuristics (`Track - Artist - Title.ext`) and parent directory names.
- **Alternatives Considered**: Full audio decoding via Beep (200x slower, would take minutes for 50k files).

### 5. Disk Artwork Cache with SHA-256 Deduplication & Wails Middleware
- **Rationale**: Storing artwork as SQLite BLOBs inflates the database by 15–40 GB and thrashes SQLite page memory. Storing SHA-256 hashed images in `os.UserCacheDir()` keeps the database tiny (<50MB) and allows direct streaming over HTTP with standard browser caching (`Cache-Control: immutable`).
- **Alternatives Considered**: Base64 JSON-RPC transmission over Wails IPC (massive memory and serialization overhead); SQLite BLOB storage (causes severe database bloat and memory pressure).

### 6. Single-Writer Database Channel with Batched Transactions
- **Rationale**: SQLite only supports one active writer at a time. All scanner workers send parsed tracks through a channel to a dedicated writer goroutine that groups writes into batches of 500–1000 tracks wrapped in `BEGIN IMMEDIATE ... COMMIT`.
- **Alternatives Considered**: Workers writing directly to database with mutexes (causes frequent `SQLITE_BUSY` errors and lock contention).

## Risks / Trade-offs

- **[Risk] Corrupt or Missing VBR MP3 Headers**: Some VBR MP3s lack Xing headers, causing estimated duration inaccuracy.
  - **Mitigation**: Implement fallback estimation based on average frame bitrate and file length, with background refinement when played.
- **[Risk] Large Embedded Cover Art (10MB+ PNGs) causing UI Stutter**: Rendering high-res uncompressed images directly in React grids degrades scrolling performance.
  - **Mitigation**: The artwork cache pipeline saves extracted artwork in standard formats and supports future thumbnail generation.
- **[Risk] UI Event Bus Overload during Rapid 50k Indexing**: Emitting an event per file overwhelms Wails IPC.
  - **Mitigation**: Decouple progress emission with a 150ms `time.Ticker` reporting aggregate atomic counters (`scanned`, `total`, `speed_fps`, `current_path`).
- **[Risk] Missing CUE Sheet splitting**: Single large audio files with external `.cue` sheets.
  - **Mitigation**: Index the container file initially as a single track; full CUE sheet parser support can be layered in an upcoming iteration.
