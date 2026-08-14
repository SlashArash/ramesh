package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// LibraryService provides music library indexing, querying, and folder management for Wails v3.
type LibraryService struct {
	app          *application.App
	db           *DB
	artworkCache *ArtworkCache
	scanner      *Scanner

	scanMu     sync.Mutex
	scanCancel context.CancelFunc
	isScanning atomic.Bool
}

// NewLibraryService initializes the database, artwork cache, and directory scanner.
func NewLibraryService(dbPath string, artworkDir string) (*LibraryService, error) {
	if dbPath == "" {
		userDataDir, err := os.UserConfigDir()
		if err != nil {
			userDataDir = os.TempDir()
		}
		dbPath = filepath.Join(userDataDir, "ramesh", "library.db")
	}

	db, err := NewDB(dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to init library database: %w", err)
	}

	artCache, err := NewArtworkCache(artworkDir)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("failed to init artwork cache: %w", err)
	}

	svc := &LibraryService{
		db:           db,
		artworkCache: artCache,
	}

	scanner := NewScanner(
		db,
		artCache,
		svc.handleScanProgress,
		svc.handleScanComplete,
	)
	svc.scanner = scanner

	return svc, nil
}

// SetApp binds the Wails v3 application instance.
func (s *LibraryService) SetApp(app *application.App) {
	s.app = app
}

// GetArtworkCache returns the associated ArtworkCache.
func (s *LibraryService) GetArtworkCache() *ArtworkCache {
	return s.artworkCache
}

// Close cleans up database and active resources.
func (s *LibraryService) Close() error {
	s.CancelScan()
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

// Progress Event Handlers

func (s *LibraryService) handleScanProgress(payload ScanProgressPayload) {
	if s.app != nil {
		s.app.Event.Emit("library:scan-progress", payload)
	}
}

func (s *LibraryService) handleScanComplete(summary ScanSummary) {
	if s.app != nil {
		s.app.Event.Emit("library:scan-complete", summary)
	}
}

// Wails Service Methods

// GetTracks retrieves paginated tracks matching filters and sorting.
func (s *LibraryService) GetTracks(q TrackQuery) (*PaginatedResult[Track], error) {
	tracks, totalCount, err := s.db.GetTracks(q)
	if err != nil {
		return nil, fmt.Errorf("failed to query tracks: %w", err)
	}
	if tracks == nil {
		tracks = []Track{}
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}

	return &PaginatedResult[Track]{
		Items:      tracks,
		TotalCount: totalCount,
		Limit:      limit,
		Offset:     q.Offset,
	}, nil
}

// GetAlbums retrieves paginated albums.
func (s *LibraryService) GetAlbums(limit, offset int, search string) (*PaginatedResult[Album], error) {
	albums, totalCount, err := s.db.GetAlbums(limit, offset, search)
	if err != nil {
		return nil, fmt.Errorf("failed to query albums: %w", err)
	}
	if albums == nil {
		albums = []Album{}
	}

	if limit <= 0 {
		limit = 50
	}

	return &PaginatedResult[Album]{
		Items:      albums,
		TotalCount: totalCount,
		Limit:      limit,
		Offset:     offset,
	}, nil
}

// GetArtists retrieves paginated artists.
func (s *LibraryService) GetArtists(limit, offset int, search string) (*PaginatedResult[Artist], error) {
	artists, totalCount, err := s.db.GetArtists(limit, offset, search)
	if err != nil {
		return nil, fmt.Errorf("failed to query artists: %w", err)
	}
	if artists == nil {
		artists = []Artist{}
	}

	if limit <= 0 {
		limit = 50
	}

	return &PaginatedResult[Artist]{
		Items:      artists,
		TotalCount: totalCount,
		Limit:      limit,
		Offset:     offset,
	}, nil
}

// Search executes an instant multi-field search across tracks, albums, and artists.
func (s *LibraryService) Search(query string, limit int) (*SearchResults, error) {
	return s.db.SearchFTS(query, limit)
}

// GetFolders returns all configured library folders.
func (s *LibraryService) GetFolders() ([]Folder, error) {
	folders, err := s.db.GetFolders()
	if err != nil {
		return nil, err
	}
	if folders == nil {
		folders = []Folder{}
	}
	return folders, nil
}

// AddFolder registers a directory and initiates a background scan.
func (s *LibraryService) AddFolder(path string) (*Folder, error) {
	folder, err := s.db.AddFolder(path)
	if err != nil {
		return nil, fmt.Errorf("failed to register folder: %w", err)
	}

	// Trigger async scan
	go func() {
		_ = s.RescanFolder(folder.ID)
	}()

	return folder, nil
}

// RemoveFolder removes a folder from the library and optionally purges its indexed tracks.
func (s *LibraryService) RemoveFolder(folderID int64, removeTracks bool) error {
	return s.db.RemoveFolder(folderID, removeTracks)
}

// RescanFolder triggers an incremental scan on a specific folder ID.
func (s *LibraryService) RescanFolder(folderID int64) error {
	folders, err := s.db.GetFolders()
	if err != nil {
		return err
	}

	var targetFolder *Folder
	for _, f := range folders {
		if f.ID == folderID {
			targetFolder = &f
			break
		}
	}
	if targetFolder == nil {
		return fmt.Errorf("folder with id %d not found", folderID)
	}

	s.scanMu.Lock()
	if s.isScanning.Load() {
		s.scanMu.Unlock()
		return fmt.Errorf("a scan is already in progress")
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.scanCancel = cancel
	s.isScanning.Store(true)
	s.scanMu.Unlock()

	defer func() {
		s.scanMu.Lock()
		s.isScanning.Store(false)
		s.scanCancel = nil
		s.scanMu.Unlock()
	}()

	_, err = s.scanner.ScanFolder(ctx, targetFolder.ID, targetFolder.Path)
	return err
}

// RescanAllFolders triggers an incremental scan on all registered library folders.
func (s *LibraryService) RescanAllFolders() error {
	folders, err := s.db.GetFolders()
	if err != nil {
		return err
	}

	s.scanMu.Lock()
	if s.isScanning.Load() {
		s.scanMu.Unlock()
		return fmt.Errorf("a scan is already in progress")
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.scanCancel = cancel
	s.isScanning.Store(true)
	s.scanMu.Unlock()

	defer func() {
		s.scanMu.Lock()
		s.isScanning.Store(false)
		s.scanCancel = nil
		s.scanMu.Unlock()
	}()

	for _, f := range folders {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		_, _ = s.scanner.ScanFolder(ctx, f.ID, f.Path)
	}

	return nil
}

// CancelScan cancels any running library scanning process.
func (s *LibraryService) CancelScan() error {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()

	if s.scanCancel != nil {
		s.scanCancel()
	}
	s.isScanning.Store(false)
	return nil
}

// IsScanning returns whether a library scan is currently active.
func (s *LibraryService) IsScanning() bool {
	return s.isScanning.Load()
}
