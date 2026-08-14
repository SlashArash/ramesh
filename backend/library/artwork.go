package library

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

var (
	validHashRegex = regexp.MustCompile(`^[a-fA-F0-9]{64}$`)
	folderArtNames = []string{
		"cover.jpg", "cover.png", "cover.jpeg", "cover.webp",
		"folder.jpg", "folder.png", "folder.jpeg",
		"front.jpg", "front.png", "front.jpeg",
		"album.jpg", "album.png", "album.jpeg",
		"artwork.jpg", "artwork.png",
	}
)

// ArtworkCache handles on-disk deduplication, extraction, and HTTP streaming of album artwork.
type ArtworkCache struct {
	cacheDir string
	mu       sync.RWMutex
}

// NewArtworkCache initializes the cache directory under os.UserCacheDir()/ramesh/artwork.
func NewArtworkCache(customDir string) (*ArtworkCache, error) {
	cacheDir := customDir
	if cacheDir == "" {
		userCache, err := os.UserCacheDir()
		if err != nil {
			userCache = os.TempDir()
		}
		cacheDir = filepath.Join(userCache, "ramesh", "artwork")
	}

	if err := os.MkdirAll(cacheDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create artwork cache directory: %w", err)
	}

	return &ArtworkCache{
		cacheDir: cacheDir,
	}, nil
}

// GetCacheDir returns the current artwork cache directory path.
func (c *ArtworkCache) GetCacheDir() string {
	return c.cacheDir
}

// StoreImage saves image bytes to disk keyed by their SHA-256 hash. Returns the hash string.
func (c *ArtworkCache) StoreImage(data []byte) (string, error) {
	if len(data) == 0 {
		return "", nil
	}

	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:])
	destPath := filepath.Join(c.cacheDir, hash+".jpg")

	// Fast existence check
	if _, err := os.Stat(destPath); err == nil {
		return hash, nil
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	// Double-check after acquiring write lock
	if _, err := os.Stat(destPath); err == nil {
		return hash, nil
	}

	// Write atomically via temporary file
	tmpPath := destPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return "", fmt.Errorf("failed to write artwork cache temp file: %w", err)
	}

	if err := os.Rename(tmpPath, destPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", fmt.Errorf("failed to finalize artwork cache file: %w", err)
	}

	return hash, nil
}

// FindFolderArtwork inspects a directory for standard cover image filenames and caches it if found.
func (c *ArtworkCache) FindFolderArtwork(dirPath string) (string, error) {
	for _, name := range folderArtNames {
		candidate := filepath.Join(dirPath, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() && info.Size() > 0 && info.Size() < 30*1024*1024 {
			data, err := os.ReadFile(candidate)
			if err == nil && len(data) > 0 {
				return c.StoreImage(data)
			}
		}
	}
	return "", nil
}

// Middleware creates an HTTP middleware for Wails v3 AssetOptions to stream cached artwork.
func (c *ArtworkCache) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/artwork/") {
			hash := strings.TrimPrefix(r.URL.Path, "/api/artwork/")
			hash = strings.TrimSuffix(hash, ".jpg")

			if !validHashRegex.MatchString(hash) {
				http.Error(w, "Invalid artwork hash", http.StatusBadRequest)
				return
			}

			filePath := filepath.Join(c.cacheDir, hash+".jpg")
			if _, err := os.Stat(filePath); os.IsNotExist(err) {
				http.NotFound(w, r)
				return
			}

			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			http.ServeFile(w, r, filePath)
			return
		}

		if next != nil {
			next.ServeHTTP(w, r)
		}
	})
}
