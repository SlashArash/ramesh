# Library Indexer Specification

## Requirements

### Requirement: Database Initialization and Optimization Pragmas
The system SHALL initialize an embedded SQLite database using `modernc.org/sqlite` with WAL mode, normalized tables (`folders`, `artists`, `albums`, `tracks`), an FTS5 full-text search table (`tracks_fts`), and synchronization triggers.

#### Scenario: Database schema created successfully
- **WHEN** the library service starts up on application launch
- **THEN** SQLite executes migrations to create tables and triggers with `journal_mode=WAL`, `synchronous=NORMAL`, `cache_size=-64000`, and `mmap_size=268435456`

#### Scenario: FTS5 search table synchronization
- **WHEN** a new track is inserted, updated, or deleted in `tracks`
- **THEN** SQLite triggers immediately keep `tracks_fts` in sync for `title`, `artist`, `album`, and `genre`

### Requirement: Concurrent Directory Scanner with Worker Pool
The system SHALL scan configured library folders recursively using `filepath.WalkDir` and distribute metadata extraction across a bounded worker pool of `runtime.NumCPU * 2` goroutines.

#### Scenario: Concurrent indexing of audio files
- **WHEN** a folder containing supported audio formats (`.mp3`, `.flac`, `.wav`, `.ogg`, `.m4a`, `.aac`, `.alac`, `.aiff`, `.opus`) is scanned
- **THEN** the scanner queues tasks to worker goroutines without exceeding the bounded worker limit

#### Scenario: Incremental scanning change detection
- **WHEN** a previously indexed file is scanned whose `mtime` and `file_size` match database records
- **THEN** the worker skips metadata re-parsing and retains the existing track record

#### Scenario: Deleted file reconciliation
- **WHEN** a folder scan completes
- **THEN** tracks present in the database for that folder that no longer exist on disk are removed from the database

### Requirement: Audio Metadata Extraction and Heuristic Fallbacks
The system SHALL extract tags and technical audio metadata using `github.com/dhowden/tag` and header parsers, falling back to regex filename and folder heuristics when tags are missing.

#### Scenario: Complete tag extraction from FLAC and MP3 files
- **WHEN** an audio file with valid tags is parsed
- **THEN** the parser extracts title, artist, album, album artist, track number, disc number, year, genre, sample rate, bit rate, bit depth, channels, and duration

#### Scenario: Fast header duration extraction
- **WHEN** a FLAC, WAV, or MP3 with VBR Xing/Info header is parsed
- **THEN** the duration is calculated directly from header structures in microseconds without decoding the full audio stream

#### Scenario: Filename heuristic fallback for missing tags
- **WHEN** an audio file has no ID3/Vorbis tags and is named `01 - Pink Floyd - Time.mp3`
- **THEN** the parser extracts track number `1`, artist `Pink Floyd`, and title `Time` from the filename pattern

### Requirement: Artwork Extraction and Disk Caching
The system SHALL extract embedded artwork or local directory cover images, compute a SHA-256 hash of the image bytes, save deduplicated image files to `os.UserCacheDir()`, and stream artwork to the frontend over HTTP.

#### Scenario: Embedded cover art extraction and deduplication
- **WHEN** multiple tracks in an album contain identical embedded artwork bytes
- **THEN** the image is saved once to `<cacheDir>/ramesh/artwork/<sha256>.jpg` and shared by all corresponding track records

#### Scenario: Directory cover fallback
- **WHEN** an audio file contains no embedded artwork but the folder contains `cover.jpg` or `folder.jpg`
- **THEN** the directory image is hashed, cached, and associated with the album and track records

#### Scenario: Artwork HTTP streaming middleware
- **WHEN** the frontend requests `/api/artwork/<sha256>`
- **THEN** the Wails asset middleware serves the cached image file with `Cache-Control: public, max-age=31536000, immutable`

### Requirement: Single-Writer Batched Persistence
The system SHALL channel all parsed track data to a dedicated writer goroutine that commits insertions in batched `BEGIN IMMEDIATE` transactions of 500 to 1,000 items.

#### Scenario: Batched insertion under high volume
- **WHEN** workers produce thousands of parsed tracks during library indexing
- **THEN** the writer goroutine accumulates items and commits them in batches, preventing database lock contention and maintaining UI responsiveness

### Requirement: Library Service API and Paginated Queries
The system SHALL expose a Wails v3 service struct `LibraryService` providing paginated queries, full-text search, folder management, and throttled scan progress reporting.

#### Scenario: Paginated track listing
- **WHEN** the frontend invokes `GetTracks` with `limit`, `offset`, `sort_by`, and `sort_order`
- **THEN** the service returns the paginated track results and the total count

#### Scenario: Instant full-text search
- **WHEN** the frontend invokes `Search` with a search query string
- **THEN** the service queries `tracks_fts` and returns matching tracks, albums, and artists within 5 milliseconds

#### Scenario: Throttled scan progress events
- **WHEN** a library scan is in progress
- **THEN** the service emits `library:scan-progress` events at an interval of approximately 150ms containing percentage, current path, and indexing speed

#### Scenario: Folder addition and removal
- **WHEN** a user adds a folder via `AddFolder` or removes a folder via `RemoveFolder`
- **THEN** the system updates folder registrations, indexes or purges tracks accordingly, and emits library state updates
