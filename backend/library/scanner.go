package library

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var supportedAudioExtensions = map[string]bool{
	".mp3":  true,
	".flac": true,
	".wav":  true,
	".ogg":  true,
	".m4a":  true,
	".aac":  true,
	".alac": true,
	".aiff": true,
	".aif":  true,
	".opus": true,
}

// Scanner orchestrates concurrent folder discovery, metadata parsing, and database synchronization.
type Scanner struct {
	db           *DB
	artworkCache *ArtworkCache
	onProgress   func(ScanProgressPayload)
	onComplete   func(ScanSummary)
}

// NewScanner creates a new Scanner instance.
func NewScanner(db *DB, artworkCache *ArtworkCache, onProgress func(ScanProgressPayload), onComplete func(ScanSummary)) *Scanner {
	return &Scanner{
		db:           db,
		artworkCache: artworkCache,
		onProgress:   onProgress,
		onComplete:   onComplete,
	}
}

// ScanFolder performs an incremental, concurrent scan of a given directory.
func (s *Scanner) ScanFolder(ctx context.Context, folderID int64, folderPath string) (*ScanSummary, error) {
	startTime := time.Now()

	// Verify folder exists
	info, err := os.Stat(folderPath)
	if err != nil {
		return nil, fmt.Errorf("folder path inaccessible: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("path is not a directory: %s", folderPath)
	}

	// 1. Fetch existing file stamps for change detection
	existingStamps, err := s.db.GetFolderFileStamps(folderID)
	if err != nil {
		return nil, fmt.Errorf("failed to load existing file stamps: %w", err)
	}

	// Stats counters
	var totalDiscovered atomic.Int64
	var totalScanned atomic.Int64
	var totalAdded atomic.Int64
	var currentFilePath atomic.Value
	currentFilePath.Store("")

	// Track all valid paths on disk for deleted reconciliation
	var validPathsMu sync.Mutex
	validPaths := make([]string, 0, len(existingStamps))

	// Channels
	workerCount := runtime.NumCPU() * 2
	if workerCount < 4 {
		workerCount = 4
	}

	tasksChan := make(chan string, 2000)
	parsedChan := make(chan ParsedTrack, 2000)

	// Start Progress Ticker (150ms)
	stopProgress := make(chan struct{})
	go func() {
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()

		var lastScanned int64 = 0
		var lastTime = time.Now()

		for {
			select {
			case <-stopProgress:
				return
			case <-ticker.C:
				if s.onProgress != nil {
					scanned := totalScanned.Load()
					total := totalDiscovered.Load()
					now := time.Now()
					elapsed := now.Sub(lastTime).Seconds()

					speed := 0
					if elapsed > 0 {
						speed = int(float64(scanned-lastScanned) / elapsed)
					}
					lastScanned = scanned
					lastTime = now

					pct := 0.0
					if total > 0 {
						pct = (float64(scanned) / float64(total)) * 100.0
						if pct > 100.0 {
							pct = 100.0
						}
					}

					curFile, _ := currentFilePath.Load().(string)
					s.onProgress(ScanProgressPayload{
						Status:        "indexing",
						CurrentFolder: folderPath,
						CurrentFile:   curFile,
						ScannedFiles:  scanned,
						TotalFiles:    total,
						Percentage:    pct,
						SpeedFPS:      speed,
					})
				}
			}
		}
	}()

	// 2. Start Single-Writer DB Batcher Goroutine
	var writerErr error
	var writerWg sync.WaitGroup
	writerWg.Add(1)

	go func() {
		defer writerWg.Done()
		batch := make([]ParsedTrack, 0, 500)
		flushTimer := time.NewTicker(100 * time.Millisecond)
		defer flushTimer.Stop()

		flush := func() {
			if len(batch) > 0 {
				if err := s.db.BatchUpsertTracks(ctx, batch); err != nil {
					writerErr = err
				}
				totalAdded.Add(int64(len(batch)))
				batch = batch[:0]
			}
		}

		for {
			select {
			case pt, ok := <-parsedChan:
				if !ok {
					flush()
					return
				}
				batch = append(batch, pt)
				if len(batch) >= 500 {
					flush()
				}
			case <-flushTimer.C:
				flush()
			}
		}
	}()

	// 3. Start Worker Pool
	var workersWg sync.WaitGroup
	for i := 0; i < workerCount; i++ {
		workersWg.Add(1)
		go func() {
			defer workersWg.Done()
			for path := range tasksChan {
				select {
				case <-ctx.Done():
					return
				default:
				}

				currentFilePath.Store(path)
				pt, err := ParseAudioFile(path, folderID)
				if err == nil && pt != nil {
					// Artwork handling
					if len(pt.ArtworkBytes) > 0 && s.artworkCache != nil {
						hash, _ := s.artworkCache.StoreImage(pt.ArtworkBytes)
						pt.ArtworkHash = hash
						pt.ArtworkBytes = nil // Free memory
					} else if pt.ArtworkHash == "" && s.artworkCache != nil {
						// Folder art fallback
						dir := filepath.Dir(path)
						hash, _ := s.artworkCache.FindFolderArtwork(dir)
						pt.ArtworkHash = hash
					}

					parsedChan <- *pt
				}
				totalScanned.Add(1)
			}
		}()
	}

	// 4. Discover Files with filepath.WalkDir
	err = filepath.WalkDir(folderPath, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil // Skip unreadable items
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if d.IsDir() {
			name := d.Name()
			if strings.HasPrefix(name, ".") && name != "." {
				return filepath.SkipDir
			}
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if !supportedAudioExtensions[ext] {
			return nil
		}

		totalDiscovered.Add(1)

		info, err := d.Info()
		if err != nil {
			return nil
		}

		validPathsMu.Lock()
		validPaths = append(validPaths, path)
		validPathsMu.Unlock()

		// Incremental Check: mtime and file_size match
		if stamp, exists := existingStamps[path]; exists {
			if stamp.MTime == info.ModTime().Unix() && stamp.Size == info.Size() {
				totalScanned.Add(1)
				return nil // Skip unchanged file!
			}
		}

		// Queue task for parsing
		tasksChan <- path
		return nil
	})

	close(tasksChan)
	workersWg.Wait()
	close(parsedChan)
	writerWg.Wait()
	close(stopProgress)

	if err != nil && err != context.Canceled {
		return nil, fmt.Errorf("walk directory error: %w", err)
	}
	if writerErr != nil {
		return nil, fmt.Errorf("writer batch error: %w", writerErr)
	}

	// 5. Post-scan Reconciliation: Purge deleted tracks and refresh aggregates
	deletedCount, err := s.db.DeleteMissingTracks(folderID, validPaths)
	if err != nil {
		return nil, fmt.Errorf("failed to reconcile deleted tracks: %w", err)
	}

	if err := s.db.RefreshAggregates(ctx); err != nil {
		return nil, fmt.Errorf("failed to refresh library aggregates: %w", err)
	}

	if err := s.db.UpdateFolderScanTimestamp(folderID); err != nil {
		return nil, fmt.Errorf("failed to update scan timestamp: %w", err)
	}

	durationSec := time.Since(startTime).Seconds()
	summary := &ScanSummary{
		FolderID:      folderID,
		FolderPath:    folderPath,
		TotalFiles:    totalDiscovered.Load(),
		AddedTracks:   totalAdded.Load(),
		UpdatedTracks: 0,
		DeletedTracks: deletedCount,
		DurationSec:   durationSec,
	}

	if s.onComplete != nil {
		s.onComplete(*summary)
	}

	return summary, nil
}
