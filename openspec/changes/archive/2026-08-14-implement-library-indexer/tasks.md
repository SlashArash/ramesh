## 1. Dependencies & SQLite Database Layer

- [x] 1.1 Add `modernc.org/sqlite` and `github.com/dhowden/tag` to `go.mod`
- [x] 1.2 Implement database connection initializer with WAL mode and performance pragmas (`journal_mode=WAL`, `synchronous=NORMAL`, `cache_size=-64000`, `mmap_size=268435456`) in `backend/library/db.go`
- [x] 1.3 Implement schema migrations creating `folders`, `artists`, `albums`, `tracks`, and FTS5 `tracks_fts` virtual table with sync triggers
- [x] 1.4 Implement single-writer transaction batcher with `BEGIN IMMEDIATE` commits (500–1000 items) and error rollback handling

## 2. Metadata Parser & Heuristic Fallbacks

- [x] 2.1 Implement metadata parser using `github.com/dhowden/tag` in `backend/library/parser.go` supporting ID3, Vorbis, and MP4 tags
- [x] 2.2 Implement fast header duration calculation for FLAC (`STREAMINFO`), MP3 (Xing/Info/VBRI headers), and WAV (`fmt `/`data` chunks)
- [x] 2.3 Implement filename regex heuristics fallback (`Track - Artist - Title.ext`) and folder structure inference for untagged audio files
- [x] 2.4 Implement metadata normalization (track/disc number parsing, multi-artist handling, year formatting)

## 3. Artwork Extraction & Caching

- [x] 3.1 Implement artwork extractor and SHA-256 deduplication pipeline in `backend/library/artwork.go`
- [x] 3.2 Implement disk cache storage under `os.UserCacheDir()/ramesh/artwork/`
- [x] 3.3 Implement directory artwork fallback (`cover.jpg`, `folder.jpg`, `front.png`, `album.jpg`)
- [x] 3.4 Implement Wails v3 asset middleware serving `/api/artwork/{hash}` with immutable cache headers

## 4. Concurrent Scanner Engine

- [x] 4.1 Implement recursive file walker using `filepath.WalkDir` filtering supported audio extensions in `backend/library/scanner.go`
- [x] 4.2 Implement incremental scanning using `(mtime, file_size)` pre-filter against existing records
- [x] 4.3 Implement bounded worker pool (`runtime.NumCPU * 2`) dispatching audio parsing tasks
- [x] 4.4 Implement post-scan reconciliation removing orphaned/deleted tracks from database

## 5. Wails v3 LibraryService & Progress Events

- [x] 5.1 Define Go structs, query filters, and paginated response models in `backend/library/models.go`
- [x] 5.2 Implement `LibraryService` query methods: `GetTracks`, `GetAlbums`, `GetArtists`, `GetFolderTracks`
- [x] 5.3 Implement instant multi-field search method `Search` using `tracks_fts` FTS5 index
- [x] 5.4 Implement folder management methods: `AddFolder`, `RemoveFolder`, `RescanFolder`, `CancelScan`
- [x] 5.5 Implement 150ms throttled progress reporting ticker emitting `library:scan-progress` and `library:scan-complete` events
- [x] 5.6 Register `LibraryService` and events in `main.go` and configure Wails v3 AssetMiddleware

## 6. Unit, Benchmark & Integration Tests

- [x] 6.1 Write unit tests for metadata parsing, header duration calculation, and filename heuristics
- [x] 6.2 Write unit and benchmark tests for SQLite batch insertion and FTS5 search query latency (<5ms)
- [x] 6.3 Write unit tests for directory scanner incremental change detection and artwork SHA-256 deduplication
- [x] 6.4 Verify end-to-end Wails v3 compilation and binding generation
