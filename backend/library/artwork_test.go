package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestArtworkCache_StoreImageAndDeduplicate(t *testing.T) {
	tempDir := t.TempDir()
	cache, err := NewArtworkCache(tempDir)
	if err != nil {
		t.Fatalf("NewArtworkCache failed: %v", err)
	}

	imageData := []byte("mock-image-binary-content-12345")
	sum := sha256.Sum256(imageData)
	expectedHash := hex.EncodeToString(sum[:])

	// First store
	hash1, err := cache.StoreImage(imageData)
	if err != nil {
		t.Fatalf("StoreImage failed: %v", err)
	}
	if hash1 != expectedHash {
		t.Errorf("hash = %s, want %s", hash1, expectedHash)
	}

	// Verify file exists on disk
	filePath := filepath.Join(tempDir, expectedHash+".jpg")
	if _, err := os.Stat(filePath); err != nil {
		t.Fatalf("expected artwork file to exist on disk: %v", err)
	}

	// Second store with same bytes (deduplication check)
	hash2, err := cache.StoreImage(imageData)
	if err != nil {
		t.Fatalf("StoreImage deduplication failed: %v", err)
	}
	if hash2 != hash1 {
		t.Errorf("hash2 = %s, want %s", hash2, hash1)
	}
}

func TestArtworkCache_FindFolderArtwork(t *testing.T) {
	tempDir := t.TempDir()
	cache, err := NewArtworkCache(filepath.Join(tempDir, "cache"))
	if err != nil {
		t.Fatalf("NewArtworkCache failed: %v", err)
	}

	musicFolder := filepath.Join(tempDir, "album_folder")
	if err := os.MkdirAll(musicFolder, 0755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	coverBytes := []byte("fake-cover-image-bytes")
	coverPath := filepath.Join(musicFolder, "cover.jpg")
	if err := os.WriteFile(coverPath, coverBytes, 0644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	hash, err := cache.FindFolderArtwork(musicFolder)
	if err != nil {
		t.Fatalf("FindFolderArtwork failed: %v", err)
	}
	if hash == "" {
		t.Errorf("expected non-empty hash for cover.jpg")
	}
}

func TestArtworkCache_Middleware(t *testing.T) {
	tempDir := t.TempDir()
	cache, err := NewArtworkCache(tempDir)
	if err != nil {
		t.Fatalf("NewArtworkCache failed: %v", err)
	}

	imageData := []byte("image-data-for-middleware-test")
	hash, err := cache.StoreImage(imageData)
	if err != nil {
		t.Fatalf("StoreImage failed: %v", err)
	}

	handler := cache.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("fallback handler"))
	}))

	// 1. Test valid artwork request
	req1 := httptest.NewRequest("GET", "/api/artwork/"+hash, nil)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusOK {
		t.Errorf("valid artwork request status = %d, want 200", rec1.Code)
	}
	if !bytes.Equal(rec1.Body.Bytes(), imageData) {
		t.Errorf("body does not match original image bytes")
	}
	if cacheControl := rec1.Header().Get("Cache-Control"); cacheControl != "public, max-age=31536000, immutable" {
		t.Errorf("Cache-Control = %q, want immutable header", cacheControl)
	}

	// 2. Test nonexistent hash
	nonexistent := "0000000000000000000000000000000000000000000000000000000000000000"
	req2 := httptest.NewRequest("GET", "/api/artwork/"+nonexistent, nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusNotFound {
		t.Errorf("nonexistent artwork status = %d, want 404", rec2.Code)
	}

	// 3. Test invalid hash formatting
	req3 := httptest.NewRequest("GET", "/api/artwork/invalid_hash", nil)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusBadRequest {
		t.Errorf("invalid hash format status = %d, want 400", rec3.Code)
	}

	// 4. Test non-artwork pass-through request
	req4 := httptest.NewRequest("GET", "/index.html", nil)
	rec4 := httptest.NewRecorder()
	handler.ServeHTTP(rec4, req4)

	if rec4.Code != http.StatusOK || rec4.Body.String() != "fallback handler" {
		t.Errorf("pass-through handler failed: status=%d, body=%s", rec4.Code, rec4.Body.String())
	}
}
