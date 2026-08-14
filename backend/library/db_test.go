package library

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
)

func setupTestDB(t *testing.T) *DB {
	tempDir := t.TempDir()
	dbPath := filepath.Join(tempDir, "test_library.db")
	db, err := NewDB(dbPath)
	if err != nil {
		t.Fatalf("failed to create test db: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})
	return db
}

func TestDB_BatchUpsertAndQuery(t *testing.T) {
	db := setupTestDB(t)
	ctx := context.Background()

	folder, err := db.AddFolder("/Music/Rock")
	if err != nil {
		t.Fatalf("AddFolder error: %v", err)
	}

	tracks := []ParsedTrack{
		{
			Path:        "/Music/Rock/01. Time.flac",
			FolderID:    folder.ID,
			Title:       "Time",
			Artist:      "Pink Floyd",
			AlbumArtist: "Pink Floyd",
			Album:       "The Dark Side of the Moon",
			TrackNumber: 4,
			Year:        1973,
			Genre:       "Progressive Rock",
			Duration:    424.0,
			SampleRate:  96000,
			BitDepth:    24,
			Channels:    2,
			Format:      "FLAC",
			FileSize:    50000000,
			MTime:       1700000000,
			ArtworkHash: "hash123",
		},
		{
			Path:        "/Music/Rock/02. Money.flac",
			FolderID:    folder.ID,
			Title:       "Money",
			Artist:      "Pink Floyd",
			AlbumArtist: "Pink Floyd",
			Album:       "The Dark Side of the Moon",
			TrackNumber: 6,
			Year:        1973,
			Genre:       "Progressive Rock",
			Duration:    382.0,
			SampleRate:  96000,
			BitDepth:    24,
			Channels:    2,
			Format:      "FLAC",
			FileSize:    45000000,
			MTime:       1700000001,
			ArtworkHash: "hash123",
		},
		{
			Path:        "/Music/Rock/03. Bohemian Rhapsody.mp3",
			FolderID:    folder.ID,
			Title:       "Bohemian Rhapsody",
			Artist:      "Queen",
			AlbumArtist: "Queen",
			Album:       "A Night at the Opera",
			TrackNumber: 11,
			Year:        1975,
			Genre:       "Rock",
			Duration:    354.0,
			SampleRate:  44100,
			BitDepth:    16,
			Channels:    2,
			Format:      "MP3",
			FileSize:    12000000,
			MTime:       1700000002,
			ArtworkHash: "hash456",
		},
	}

	if err := db.BatchUpsertTracks(ctx, tracks); err != nil {
		t.Fatalf("BatchUpsertTracks error: %v", err)
	}

	if err := db.RefreshAggregates(ctx); err != nil {
		t.Fatalf("RefreshAggregates error: %v", err)
	}

	// 1. Query Tracks with pagination and sorting
	resTracks, totalCount, err := db.GetTracks(TrackQuery{
		SortBy:    "title",
		SortOrder: "asc",
		Limit:     10,
		Offset:    0,
	})
	if err != nil {
		t.Fatalf("GetTracks error: %v", err)
	}
	if totalCount != 3 {
		t.Errorf("totalCount = %d, want 3", totalCount)
	}
	if len(resTracks) != 3 {
		t.Fatalf("len(resTracks) = %d, want 3", len(resTracks))
	}
	if resTracks[0].Title != "Bohemian Rhapsody" {
		t.Errorf("resTracks[0].Title = %s, want Bohemian Rhapsody", resTracks[0].Title)
	}

	// 2. Query Albums
	albums, albumCount, err := db.GetAlbums(10, 0, "")
	if err != nil {
		t.Fatalf("GetAlbums error: %v", err)
	}
	if albumCount != 2 {
		t.Errorf("albumCount = %d, want 2", albumCount)
	}
	if len(albums) != 2 {
		t.Errorf("len(albums) = %d, want 2", len(albums))
	}

	// 3. Query Artists
	artists, artistCount, err := db.GetArtists(10, 0, "")
	if err != nil {
		t.Fatalf("GetArtists error: %v", err)
	}
	if artistCount != 2 {
		t.Errorf("artistCount = %d, want 2", artistCount)
	}
	if len(artists) != 2 {
		t.Errorf("len(artists) = %d, want 2", len(artists))
	}

	// 4. Test FTS5 Search
	searchRes, err := db.SearchFTS("floyd", 10)
	if err != nil {
		t.Fatalf("SearchFTS error: %v", err)
	}
	if len(searchRes.Tracks) != 2 {
		t.Errorf("SearchFTS tracks match count = %d, want 2", len(searchRes.Tracks))
	}
	if len(searchRes.Artists) != 1 {
		t.Errorf("SearchFTS artists match count = %d, want 1", len(searchRes.Artists))
	}

	// 5. Test Incremental File Stamps
	stamps, err := db.GetFolderFileStamps(folder.ID)
	if err != nil {
		t.Fatalf("GetFolderFileStamps error: %v", err)
	}
	if len(stamps) != 3 {
		t.Errorf("stamps count = %d, want 3", len(stamps))
	}
	if stamp, ok := stamps["/Music/Rock/01. Time.flac"]; !ok || stamp.MTime != 1700000000 {
		t.Errorf("stamp not matched: %+v", stamp)
	}

	// 6. Test Reconciliation / DeleteMissingTracks
	deleted, err := db.DeleteMissingTracks(folder.ID, []string{
		"/Music/Rock/01. Time.flac",
		"/Music/Rock/02. Money.flac",
	})
	if err != nil {
		t.Fatalf("DeleteMissingTracks error: %v", err)
	}
	if deleted != 1 {
		t.Errorf("deleted count = %d, want 1", deleted)
	}

	_, newCount, err := db.GetTracks(TrackQuery{})
	if err != nil {
		t.Fatalf("GetTracks after delete error: %v", err)
	}
	if newCount != 2 {
		t.Errorf("newCount = %d, want 2", newCount)
	}
}

func BenchmarkBatchInsert(b *testing.B) {
	tempDir := b.TempDir()
	dbPath := filepath.Join(tempDir, "bench.db")
	db, err := NewDB(dbPath)
	if err != nil {
		b.Fatalf("NewDB failed: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	folder, err := db.AddFolder("/bench/music")
	if err != nil {
		b.Fatalf("AddFolder failed: %v", err)
	}

	const batchSize = 1000
	tracks := make([]ParsedTrack, batchSize)
	for i := 0; i < batchSize; i++ {
		tracks[i] = ParsedTrack{
			Path:        fmt.Sprintf("/bench/music/artist_%d/album_%d/track_%d.flac", i/50, i/10, i),
			FolderID:    folder.ID,
			Title:       fmt.Sprintf("Track Title %d", i),
			Artist:      fmt.Sprintf("Artist Name %d", i/50),
			AlbumArtist: fmt.Sprintf("Artist Name %d", i/50),
			Album:       fmt.Sprintf("Album Title %d", i/10),
			TrackNumber: (i % 10) + 1,
			Year:        2020 + (i % 4),
			Genre:       "Electronic",
			Duration:    240.0,
			SampleRate:  44100,
			BitDepth:    16,
			Channels:    2,
			Format:      "FLAC",
			FileSize:    25000000,
			MTime:       1700000000 + int64(i),
			ArtworkHash: "bench_hash",
		}
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := db.BatchUpsertTracks(ctx, tracks); err != nil {
			b.Fatalf("BatchUpsertTracks failed: %v", err)
		}
	}
}

func BenchmarkFTS5Search(b *testing.B) {
	tempDir := b.TempDir()
	dbPath := filepath.Join(tempDir, "bench_fts.db")
	db, err := NewDB(dbPath)
	if err != nil {
		b.Fatalf("NewDB failed: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	folder, _ := db.AddFolder("/bench/music")

	// Pre-populate 5,000 tracks
	const totalTracks = 5000
	tracks := make([]ParsedTrack, totalTracks)
	for i := 0; i < totalTracks; i++ {
		tracks[i] = ParsedTrack{
			Path:        fmt.Sprintf("/bench/music/track_%d.mp3", i),
			FolderID:    folder.ID,
			Title:       fmt.Sprintf("Symphony Number %d in C Major", i),
			Artist:      fmt.Sprintf("Ludwig van Beethoven %d", i%100),
			Album:       fmt.Sprintf("Complete Symphonies Collection Vol %d", i%50),
			TrackNumber: (i % 12) + 1,
			Year:        1800 + (i % 30),
			Genre:       "Classical",
			Duration:    600.0,
			SampleRate:  44100,
			BitDepth:    16,
			Channels:    2,
			Format:      "MP3",
			FileSize:    15000000,
			MTime:       1700000000,
		}
	}
	_ = db.BatchUpsertTracks(ctx, tracks)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		results, err := db.SearchFTS("Beethoven*", 20)
		if err != nil {
			b.Fatalf("SearchFTS failed: %v", err)
		}
		if len(results.Tracks) == 0 {
			b.Fatalf("expected non-empty search results")
		}
	}
}
