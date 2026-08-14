## Why

Ramesh currently features an audio playback engine but lacks a local music indexing and data persistence layer. To deliver a studio-grade desktop experience capable of managing 50,000+ local tracks with instantaneous cold-start querying, real-time search (<5ms), and live folder synchronization, we need a high-throughput, Cgo-free local indexing engine and SQLite-backed library service.

## What Changes

- Introduce a pure-Go, cross-platform persistence layer using `modernc.org/sqlite` configured with WAL mode, memory pragmas, and FTS5 full-text indexing.
- Implement a concurrent directory scanner utilizing `filepath.WalkDir`, `(mtime, file_size)` incremental change detection, and a bounded worker pool (`runtime.NumCPU * 2`).
- Implement robust audio metadata extraction (`github.com/dhowden/tag`) supporting ID3v1/v2, Vorbis, and MP4 tags with fast header duration extraction (FLAC STREAMINFO, MP3 Xing/Info VBR headers, WAV chunks) and filename/folder heuristic fallbacks.
- Implement an on-disk album artwork cache in `os.UserCacheDir()` keyed by SHA-256 with folder artwork fallback (`cover.jpg`, `folder.jpg`) and Wails v3 asset middleware streaming (`/api/artwork/{hash}`).
- Implement a single-writer database channel with batched `BEGIN IMMEDIATE` transactions (500–1000 tracks per commit) to prevent UI/read locking.
- Expose a strongly typed `LibraryService` struct in Wails v3 with paginated queries (`GetTracks`, `GetAlbums`, `GetArtists`, `Search`), folder management (`AddFolder`, `RemoveFolder`, `RescanFolder`), and 150ms throttled `library:scan-progress` event streaming.

## Capabilities

### New Capabilities
- `library-indexer`: Local directory scanning, audio metadata parsing, artwork caching, SQLite persistence, FTS5 search, and Wails v3 `LibraryService` bindings.

### Modified Capabilities
<!-- None: Audio playback engine requirements remain unchanged -->

## Impact

- **Backend**: New packages under `backend/library/` (database, scanner, parser, cache, service) registered into Wails v3 application in `main.go`.
- **Dependencies**: Adds `modernc.org/sqlite` and `github.com/dhowden/tag` to `go.mod`.
- **Wails Configuration**: Updates `application.AssetOptions` in `main.go` with HTTP middleware for `/api/artwork/{hash}` streaming.
- **Frontend Bindings**: Generates Wails v3 TypeScript bindings for `LibraryService` and events `library:scan-progress` and `library:scan-complete`.
