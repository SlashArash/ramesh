package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func createMockWavFile(t *testing.T, path string, durationSec float64) {
	buf := new(bytes.Buffer)
	sampleRate := uint32(44100)
	channels := uint16(2)
	bitDepth := uint16(16)
	bytesPerSample := (bitDepth / 8) * channels
	dataSize := uint32(float64(sampleRate*uint32(bytesPerSample)) * durationSec)

	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, channels)
	_ = binary.Write(buf, binary.LittleEndian, sampleRate)
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*uint32(bytesPerSample)))
	_ = binary.Write(buf, binary.LittleEndian, bytesPerSample)
	_ = binary.Write(buf, binary.LittleEndian, bitDepth)
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, dataSize)
	buf.Write(make([]byte, dataSize))

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatalf("failed to create directory for mock wav: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0644); err != nil {
		t.Fatalf("failed to write mock wav file: %v", err)
	}
}

func TestScanner_FullAndIncrementalScan(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "scanner_test.db")
	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	defer db.Close()

	artCache, err := NewArtworkCache(filepath.Join(tempDir, "artwork"))
	if err != nil {
		t.Fatalf("NewArtworkCache failed: %v", err)
	}

	musicFolder := filepath.Join(tempDir, "music")
	if err := os.MkdirAll(musicFolder, 0755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	// Create 3 mock tracks
	track1 := filepath.Join(musicFolder, "Pink Floyd", "The Wall", "01 - In the Flesh.wav")
	track2 := filepath.Join(musicFolder, "Pink Floyd", "The Wall", "02 - The Thin Ice.wav")
	track3 := filepath.Join(musicFolder, "Queen", "A Night at the Opera", "01 - Death on Two Legs.wav")

	createMockWavFile(t, track1, 1.0)
	createMockWavFile(t, track2, 1.5)
	createMockWavFile(t, track3, 2.0)

	folder, err := db.AddFolder(musicFolder)
	if err != nil {
		t.Fatalf("AddFolder failed: %v", err)
	}

	var progressCount atomic.Int64
	var completedSummary atomic.Value

	scanner := NewScanner(
		db,
		artCache,
		func(p ScanProgressPayload) {
			progressCount.Add(1)
		},
		func(s ScanSummary) {
			completedSummary.Store(s)
		},
	)

	// 1. First full scan
	ctx := context.Background()
	summary, err := scanner.ScanFolder(ctx, folder.ID, folder.Path)
	if err != nil {
		t.Fatalf("First ScanFolder failed: %v", err)
	}

	if summary.TotalFiles != 3 {
		t.Errorf("summary.TotalFiles = %d, want 3", summary.TotalFiles)
	}
	if summary.AddedTracks != 3 {
		t.Errorf("summary.AddedTracks = %d, want 3", summary.AddedTracks)
	}
	if summary.DeletedTracks != 0 {
		t.Errorf("summary.DeletedTracks = %d, want 0", summary.DeletedTracks)
	}

	tracks, totalCount, err := db.GetTracks(TrackQuery{})
	if err != nil {
		t.Fatalf("GetTracks failed: %v", err)
	}
	if totalCount != 3 || len(tracks) != 3 {
		t.Errorf("totalCount = %d, len(tracks) = %d, want 3", totalCount, len(tracks))
	}

	// 2. Incremental Re-scan without modifications (should skip all files)
	summary2, err := scanner.ScanFolder(ctx, folder.ID, folder.Path)
	if err != nil {
		t.Fatalf("Second ScanFolder failed: %v", err)
	}
	if summary2.TotalFiles != 3 {
		t.Errorf("summary2.TotalFiles = %d, want 3", summary2.TotalFiles)
	}
	if summary2.AddedTracks != 0 {
		t.Errorf("summary2.AddedTracks = %d, want 0 (incremental skip)", summary2.AddedTracks)
	}

	// 3. Delete a file and re-scan (reconciliation check)
	if err := os.Remove(track3); err != nil {
		t.Fatalf("failed to remove track3: %v", err)
	}

	summary3, err := scanner.ScanFolder(ctx, folder.ID, folder.Path)
	if err != nil {
		t.Fatalf("Third ScanFolder failed: %v", err)
	}
	if summary3.TotalFiles != 2 {
		t.Errorf("summary3.TotalFiles = %d, want 2", summary3.TotalFiles)
	}
	if summary3.DeletedTracks != 1 {
		t.Errorf("summary3.DeletedTracks = %d, want 1", summary3.DeletedTracks)
	}

	_, newTotal, err := db.GetTracks(TrackQuery{})
	if err != nil {
		t.Fatalf("GetTracks failed: %v", err)
	}
	if newTotal != 2 {
		t.Errorf("newTotal = %d, want 2", newTotal)
	}
}

func TestLibraryService_ScanAndQueryWorkflow(t *testing.T) {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "service_test.db")
	artworkDir := filepath.Join(tempDir, "artwork")

	service, err := NewLibraryService(dbPath, artworkDir)
	if err != nil {
		t.Fatalf("NewLibraryService failed: %v", err)
	}
	defer service.Close()

	musicFolder := filepath.Join(tempDir, "music")
	trackPath := filepath.Join(musicFolder, "01 - Pink Floyd - Time.wav")
	createMockWavFile(t, trackPath, 0.5)

	folder, err := service.AddFolder(musicFolder)
	if err != nil {
		t.Fatalf("AddFolder failed: %v", err)
	}
	if folder.Path != musicFolder {
		t.Errorf("folder.Path = %s, want %s", folder.Path, musicFolder)
	}

	// Wait briefly for background scan to finish
	time.Sleep(200 * time.Millisecond)

	// Rescan synchronously to ensure completion
	if err := service.RescanFolder(folder.ID); err != nil {
		t.Fatalf("RescanFolder failed: %v", err)
	}

	res, err := service.GetTracks(TrackQuery{SortBy: "title"})
	if err != nil {
		t.Fatalf("GetTracks failed: %v", err)
	}
	if res.TotalCount != 1 {
		t.Errorf("res.TotalCount = %d, want 1", res.TotalCount)
	}
	if len(res.Items) != 1 || res.Items[0].Title != "Time" {
		t.Errorf("unexpected track title: %+v", res.Items)
	}

	searchRes, err := service.Search("floyd", 10)
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(searchRes.Tracks) != 1 {
		t.Errorf("searchRes.Tracks = %d, want 1", len(searchRes.Tracks))
	}
}
