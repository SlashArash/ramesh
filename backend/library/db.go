package library

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// DB wraps the SQLite database connection, prepared statements, and write batching.
type DB struct {
	db        *sql.DB
	mu        sync.RWMutex
	closeOnce sync.Once
	closed    bool
}

// NewDB opens or creates the SQLite database at dbPath and initializes the schema and pragmas.
func NewDB(dbPath string) (*DB, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create database directory: %w", err)
	}

	dsn := fmt.Sprintf("%s?_pragma=busy_timeout(5000)", dbPath)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	// SQLite connection pool configuration
	// For WAL mode, single writer and multiple readers work best with MaxOpenConns
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(0)

	db := &DB{
		db: sqlDB,
	}

	if err := db.applyPragmas(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to apply sqlite pragmas: %w", err)
	}

	if err := db.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("failed to run database migrations: %w", err)
	}

	return db, nil
}

// Close closes the database connection cleanly.
func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()

	var err error
	d.closeOnce.Do(func() {
		d.closed = true
		err = d.db.Close()
	})
	return err
}

// applyPragmas sets high-performance SQLite runtime pragmas.
func (d *DB) applyPragmas() error {
	pragmas := []string{
		"PRAGMA journal_mode = WAL;",
		"PRAGMA synchronous = NORMAL;",
		"PRAGMA cache_size = -64000;", // 64MB memory cache
		"PRAGMA temp_store = MEMORY;",
		"PRAGMA mmap_size = 268435456;", // 256MB mmap
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}

	for _, pragma := range pragmas {
		if _, err := d.db.Exec(pragma); err != nil {
			return fmt.Errorf("failed pragma '%s': %w", pragma, err)
		}
	}
	return nil
}

// migrate creates tables, indices, and FTS5 search structures.
func (d *DB) migrate() error {
	schema := `
	CREATE TABLE IF NOT EXISTS folders (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT UNIQUE NOT NULL,
		last_scanned_at INTEGER DEFAULT 0,
		track_count INTEGER DEFAULT 0,
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS artists (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT UNIQUE NOT NULL,
		normalized_name TEXT NOT NULL,
		artwork_hash TEXT DEFAULT '',
		track_count INTEGER DEFAULT 0,
		album_count INTEGER DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS albums (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		title TEXT NOT NULL,
		normalized_title TEXT NOT NULL,
		artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL,
		album_artist TEXT DEFAULT '',
		year INTEGER DEFAULT 0,
		genre TEXT DEFAULT '',
		artwork_hash TEXT DEFAULT '',
		track_count INTEGER DEFAULT 0,
		disc_count INTEGER DEFAULT 1,
		UNIQUE(title, album_artist)
	);

	CREATE TABLE IF NOT EXISTS tracks (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		path TEXT UNIQUE NOT NULL,
		folder_id INTEGER REFERENCES folders(id) ON DELETE CASCADE,
		artist_id INTEGER REFERENCES artists(id) ON DELETE SET NULL,
		album_id INTEGER REFERENCES albums(id) ON DELETE SET NULL,
		title TEXT NOT NULL,
		artist TEXT NOT NULL,
		album_artist TEXT DEFAULT '',
		album TEXT NOT NULL,
		track_number INTEGER DEFAULT 0,
		disc_number INTEGER DEFAULT 1,
		year INTEGER DEFAULT 0,
		genre TEXT DEFAULT '',
		duration REAL NOT NULL,
		sample_rate INTEGER DEFAULT 0,
		bit_rate INTEGER DEFAULT 0,
		bit_depth INTEGER DEFAULT 0,
		channels INTEGER DEFAULT 2,
		format TEXT NOT NULL,
		file_size INTEGER NOT NULL,
		mtime INTEGER NOT NULL,
		artwork_hash TEXT DEFAULT '',
		date_added INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_tracks_folder_id ON tracks(folder_id);
	CREATE INDEX IF NOT EXISTS idx_tracks_artist_id ON tracks(artist_id);
	CREATE INDEX IF NOT EXISTS idx_tracks_album_id ON tracks(album_id);
	CREATE INDEX IF NOT EXISTS idx_tracks_title ON tracks(title);
	CREATE INDEX IF NOT EXISTS idx_tracks_artist ON tracks(artist);
	CREATE INDEX IF NOT EXISTS idx_tracks_album ON tracks(album);
	CREATE INDEX IF NOT EXISTS idx_tracks_date_added ON tracks(date_added);
	CREATE INDEX IF NOT EXISTS idx_albums_artist_id ON albums(artist_id);
	CREATE INDEX IF NOT EXISTS idx_albums_title ON albums(title);

	-- FTS5 Full-Text Search Virtual Table
	CREATE VIRTUAL TABLE IF NOT EXISTS tracks_fts USING fts5(
		title,
		artist,
		album,
		genre,
		content='tracks',
		content_rowid='id',
		tokenize='unicode61 remove_diacritics 2'
	);

	-- FTS5 Synchronization Triggers
	CREATE TRIGGER IF NOT EXISTS tracks_ai AFTER INSERT ON tracks BEGIN
		INSERT INTO tracks_fts(rowid, title, artist, album, genre)
		VALUES (new.id, new.title, new.artist, new.album, new.genre);
	END;

	CREATE TRIGGER IF NOT EXISTS tracks_ad AFTER DELETE ON tracks BEGIN
		INSERT INTO tracks_fts(tracks_fts, rowid, title, artist, album, genre)
		VALUES ('delete', old.id, old.title, old.artist, old.album, old.genre);
	END;

	CREATE TRIGGER IF NOT EXISTS tracks_au AFTER UPDATE ON tracks BEGIN
		INSERT INTO tracks_fts(tracks_fts, rowid, title, artist, album, genre)
		VALUES ('delete', old.id, old.title, old.artist, old.album, old.genre);
		INSERT INTO tracks_fts(rowid, title, artist, album, genre)
		VALUES (new.id, new.title, new.artist, new.album, new.genre);
	END;
	`

	_, err := d.db.Exec(schema)
	return err
}

// GetFolderFileStamps returns a map of existing file paths to their (mtime, size) for incremental scanning.
func (d *DB) GetFolderFileStamps(folderID int64) (map[string]FileStamp, error) {
	rows, err := d.db.Query("SELECT path, mtime, file_size FROM tracks WHERE folder_id = ?", folderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stamps := make(map[string]FileStamp)
	for rows.Next() {
		var path string
		var mtime, size int64
		if err := rows.Scan(&path, &mtime, &size); err != nil {
			return nil, err
		}
		stamps[path] = FileStamp{MTime: mtime, Size: size}
	}
	return stamps, rows.Err()
}

// BatchUpsertTracks writes parsed tracks using a batched BEGIN IMMEDIATE transaction.
func (d *DB) BatchUpsertTracks(ctx context.Context, tracks []ParsedTrack) error {
	if len(tracks) == 0 {
		return nil
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	tx, err := d.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelDefault})
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	nowUnix := time.Now().Unix()

	// Prepared statements within transaction
	stmtArtist, err := tx.PrepareContext(ctx, `
		INSERT INTO artists (name, normalized_name, artwork_hash)
		VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET
			artwork_hash = CASE WHEN artists.artwork_hash = '' THEN excluded.artwork_hash ELSE artists.artwork_hash END
		RETURNING id;
	`)
	if err != nil {
		return fmt.Errorf("prepare artist stmt: %w", err)
	}
	defer stmtArtist.Close()

	stmtAlbum, err := tx.PrepareContext(ctx, `
		INSERT INTO albums (title, normalized_title, artist_id, album_artist, year, genre, artwork_hash)
		VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(title, album_artist) DO UPDATE SET
			artwork_hash = CASE WHEN albums.artwork_hash = '' THEN excluded.artwork_hash ELSE albums.artwork_hash END,
			year = CASE WHEN albums.year = 0 THEN excluded.year ELSE albums.year END,
			genre = CASE WHEN albums.genre = '' THEN excluded.genre ELSE albums.genre END
		RETURNING id;
	`)
	if err != nil {
		return fmt.Errorf("prepare album stmt: %w", err)
	}
	defer stmtAlbum.Close()

	stmtTrack, err := tx.PrepareContext(ctx, `
		INSERT INTO tracks (
			path, folder_id, artist_id, album_id, title, artist, album_artist, album,
			track_number, disc_number, year, genre, duration, sample_rate, bit_rate,
			bit_depth, channels, format, file_size, mtime, artwork_hash, date_added
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(path) DO UPDATE SET
			artist_id = excluded.artist_id,
			album_id = excluded.album_id,
			title = excluded.title,
			artist = excluded.artist,
			album_artist = excluded.album_artist,
			album = excluded.album,
			track_number = excluded.track_number,
			disc_number = excluded.disc_number,
			year = excluded.year,
			genre = excluded.genre,
			duration = excluded.duration,
			sample_rate = excluded.sample_rate,
			bit_rate = excluded.bit_rate,
			bit_depth = excluded.bit_depth,
			channels = excluded.channels,
			format = excluded.format,
			file_size = excluded.file_size,
			mtime = excluded.mtime,
			artwork_hash = excluded.artwork_hash;
	`)
	if err != nil {
		return fmt.Errorf("prepare track stmt: %w", err)
	}
	defer stmtTrack.Close()

	// In-transaction artist and album ID caches
	artistCache := make(map[string]int64)
	albumCache := make(map[string]int64)

	for _, pt := range tracks {
		artistName := pt.Artist
		if artistName == "" {
			artistName = "Unknown Artist"
		}
		normArtist := strings.ToLower(strings.TrimSpace(artistName))

		var artistID int64
		if id, ok := artistCache[artistName]; ok {
			artistID = id
		} else {
			row := stmtArtist.QueryRowContext(ctx, artistName, normArtist, pt.ArtworkHash)
			if err := row.Scan(&artistID); err != nil {
				return fmt.Errorf("artist scan for '%s': %w", artistName, err)
			}
			artistCache[artistName] = artistID
		}

		albumTitle := pt.Album
		if albumTitle == "" {
			albumTitle = "Unknown Album"
		}
		albumArtist := pt.AlbumArtist
		if albumArtist == "" {
			albumArtist = artistName
		}
		normAlbum := strings.ToLower(strings.TrimSpace(albumTitle))
		albumKey := albumTitle + "||" + albumArtist

		var albumID int64
		if id, ok := albumCache[albumKey]; ok {
			albumID = id
		} else {
			row := stmtAlbum.QueryRowContext(ctx, albumTitle, normAlbum, artistID, albumArtist, pt.Year, pt.Genre, pt.ArtworkHash)
			if err := row.Scan(&albumID); err != nil {
				return fmt.Errorf("album scan for '%s': %w", albumTitle, err)
			}
			albumCache[albumKey] = albumID
		}

		_, err = stmtTrack.ExecContext(ctx,
			pt.Path, pt.FolderID, artistID, albumID, pt.Title, artistName, albumArtist, albumTitle,
			pt.TrackNumber, pt.DiscNumber, pt.Year, pt.Genre, pt.Duration, pt.SampleRate, pt.BitRate,
			pt.BitDepth, pt.Channels, pt.Format, pt.FileSize, pt.MTime, pt.ArtworkHash, nowUnix,
		)
		if err != nil {
			return fmt.Errorf("insert track for '%s': %w", pt.Path, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit batch transaction: %w", err)
	}

	return nil
}

// RefreshAggregates updates track counts and album counts for artists, albums, and folders.
func (d *DB) RefreshAggregates(ctx context.Context) error {
	queries := []string{
		`UPDATE folders SET track_count = (SELECT COUNT(*) FROM tracks WHERE tracks.folder_id = folders.id);`,
		`UPDATE albums SET track_count = (SELECT COUNT(*) FROM tracks WHERE tracks.album_id = albums.id);`,
		`UPDATE artists SET 
			track_count = (SELECT COUNT(*) FROM tracks WHERE tracks.artist_id = artists.id),
			album_count = (SELECT COUNT(DISTINCT album_id) FROM tracks WHERE tracks.artist_id = artists.id);`,
		`DELETE FROM albums WHERE track_count = 0;`,
		`DELETE FROM artists WHERE track_count = 0;`,
	}

	for _, q := range queries {
		if _, err := d.db.ExecContext(ctx, q); err != nil {
			return err
		}
	}
	return nil
}

// DeleteMissingTracks removes tracks for a folder that no longer exist on disk.
func (d *DB) DeleteMissingTracks(folderID int64, validPaths []string) (int64, error) {
	if len(validPaths) == 0 {
		res, err := d.db.Exec("DELETE FROM tracks WHERE folder_id = ?", folderID)
		if err != nil {
			return 0, err
		}
		return res.RowsAffected()
	}

	// Create temporary table for valid paths to avoid parameter limit issues in large libraries
	tx, err := d.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("CREATE TEMP TABLE IF NOT EXISTS temp_valid_paths (path TEXT PRIMARY KEY);"); err != nil {
		return 0, err
	}
	if _, err := tx.Exec("DELETE FROM temp_valid_paths;"); err != nil {
		return 0, err
	}

	stmt, err := tx.Prepare("INSERT OR IGNORE INTO temp_valid_paths (path) VALUES (?);")
	if err != nil {
		return 0, err
	}
	defer stmt.Close()

	for _, p := range validPaths {
		if _, err := stmt.Exec(p); err != nil {
			return 0, err
		}
	}

	res, err := tx.Exec(`
		DELETE FROM tracks 
		WHERE folder_id = ? 
		  AND path NOT IN (SELECT path FROM temp_valid_paths);
	`, folderID)
	if err != nil {
		return 0, err
	}

	rowsAffected, _ := res.RowsAffected()

	if _, err := tx.Exec("DROP TABLE temp_valid_paths;"); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return rowsAffected, nil
}

// Folder Methods

// AddFolder inserts a new folder or returns the existing folder.
func (d *DB) AddFolder(path string) (*Folder, error) {
	cleanPath := filepath.Clean(path)
	now := time.Now().Unix()

	res, err := d.db.Exec(`
		INSERT INTO folders (path, created_at) VALUES (?, ?)
		ON CONFLICT(path) DO NOTHING;
	`, cleanPath, now)
	if err != nil {
		return nil, err
	}

	var folder Folder
	var lastScanned, createdAt int64

	row := d.db.QueryRow("SELECT id, path, last_scanned_at, track_count, created_at FROM folders WHERE path = ?", cleanPath)
	if err := row.Scan(&folder.ID, &folder.Path, &lastScanned, &folder.TrackCount, &createdAt); err != nil {
		return nil, err
	}
	folder.LastScannedAt = time.Unix(lastScanned, 0)
	folder.CreatedAt = time.Unix(createdAt, 0)

	_ = res
	return &folder, nil
}

// GetFolders returns all configured library folders.
func (d *DB) GetFolders() ([]Folder, error) {
	rows, err := d.db.Query("SELECT id, path, last_scanned_at, track_count, created_at FROM folders ORDER BY path ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var folders []Folder
	for rows.Next() {
		var f Folder
		var lastScanned, createdAt int64
		if err := rows.Scan(&f.ID, &f.Path, &lastScanned, &f.TrackCount, &createdAt); err != nil {
			return nil, err
		}
		f.LastScannedAt = time.Unix(lastScanned, 0)
		f.CreatedAt = time.Unix(createdAt, 0)
		folders = append(folders, f)
	}
	return folders, rows.Err()
}

// RemoveFolder removes a folder record and optionally deletes associated tracks.
func (d *DB) RemoveFolder(folderID int64, deleteTracks bool) error {
	if deleteTracks {
		if _, err := d.db.Exec("DELETE FROM tracks WHERE folder_id = ?", folderID); err != nil {
			return err
		}
	}
	_, err := d.db.Exec("DELETE FROM folders WHERE id = ?", folderID)
	return err
}

// UpdateFolderScanTimestamp updates the last_scanned_at field for a folder.
func (d *DB) UpdateFolderScanTimestamp(folderID int64) error {
	_, err := d.db.Exec("UPDATE folders SET last_scanned_at = ? WHERE id = ?", time.Now().Unix(), folderID)
	return err
}

// Query Methods

// GetTracks executes a paginated query for tracks with filtering and sorting.
func (d *DB) GetTracks(q TrackQuery) ([]Track, int64, error) {
	var whereClauses []string
	var args []interface{}

	if q.FolderID != nil {
		whereClauses = append(whereClauses, "t.folder_id = ?")
		args = append(args, *q.FolderID)
	}
	if q.ArtistID != nil {
		whereClauses = append(whereClauses, "t.artist_id = ?")
		args = append(args, *q.ArtistID)
	}
	if q.AlbumID != nil {
		whereClauses = append(whereClauses, "t.album_id = ?")
		args = append(args, *q.AlbumID)
	}
	if q.Genre != nil && *q.Genre != "" {
		whereClauses = append(whereClauses, "t.genre = ?")
		args = append(args, *q.Genre)
	}
	if q.Search != nil && *q.Search != "" {
		ftsQ := formatFTS5Query(*q.Search)
		if ftsQ != "" {
			whereClauses = append(whereClauses, "t.id IN (SELECT rowid FROM tracks_fts WHERE tracks_fts MATCH ?)")
			args = append(args, ftsQ)
		}
	}

	whereSQL := ""
	if len(whereClauses) > 0 {
		whereSQL = "WHERE " + strings.Join(whereClauses, " AND ")
	}

	// Count query
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM tracks t %s", whereSQL)
	var totalCount int64
	if err := d.db.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, err
	}

	// Order by sanitation
	sortBy := "t.title"
	switch q.SortBy {
	case "artist":
		sortBy = "t.artist"
	case "album":
		sortBy = "t.album"
	case "duration":
		sortBy = "t.duration"
	case "track_number":
		sortBy = "t.disc_number ASC, t.track_number"
	case "date_added":
		sortBy = "t.date_added"
	case "year":
		sortBy = "t.year"
	}

	sortOrder := "ASC"
	if strings.EqualFold(q.SortOrder, "desc") {
		sortOrder = "DESC"
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	querySQL := fmt.Sprintf(`
		SELECT 
			t.id, t.path, t.folder_id, t.artist_id, t.album_id, t.title, t.artist, t.album_artist,
			t.album, t.track_number, t.disc_number, t.year, t.genre, t.duration, t.sample_rate,
			t.bit_rate, t.bit_depth, t.channels, t.format, t.file_size, t.mtime, t.artwork_hash, t.date_added
		FROM tracks t
		%s
		ORDER BY %s %s
		LIMIT ? OFFSET ?
	`, whereSQL, sortBy, sortOrder)

	queryArgs := append(args, limit, offset)
	rows, err := d.db.Query(querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var tracks []Track
	for rows.Next() {
		var tr Track
		var dateAdded int64
		err := rows.Scan(
			&tr.ID, &tr.Path, &tr.FolderID, &tr.ArtistID, &tr.AlbumID, &tr.Title, &tr.Artist, &tr.AlbumArtist,
			&tr.Album, &tr.TrackNumber, &tr.DiscNumber, &tr.Year, &tr.Genre, &tr.Duration, &tr.SampleRate,
			&tr.BitRate, &tr.BitDepth, &tr.Channels, &tr.Format, &tr.FileSize, &tr.MTime, &tr.ArtworkHash, &dateAdded,
		)
		if err != nil {
			return nil, 0, err
		}
		tr.DateAdded = time.Unix(dateAdded, 0)
		tracks = append(tracks, tr)
	}

	return tracks, totalCount, rows.Err()
}

// GetAlbums returns paginated albums with optional search filter.
func (d *DB) GetAlbums(limit, offset int, search string) ([]Album, int64, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var whereSQL string
	var args []interface{}

	if search != "" {
		whereSQL = "WHERE a.title LIKE ? OR a.album_artist LIKE ?"
		args = append(args, "%"+search+"%", "%"+search+"%")
	}

	var totalCount int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM albums a %s", whereSQL)
	if err := d.db.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, err
	}

	querySQL := fmt.Sprintf(`
		SELECT 
			a.id, a.title, a.normalized_title, a.artist_id, COALESCE(ar.name, '') as artist_name,
			a.album_artist, a.year, a.genre, a.artwork_hash, a.track_count, a.disc_count
		FROM albums a
		LEFT JOIN artists ar ON a.artist_id = ar.id
		%s
		ORDER BY a.title ASC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := d.db.Query(querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var albums []Album
	for rows.Next() {
		var al Album
		err := rows.Scan(
			&al.ID, &al.Title, &al.NormalizedTitle, &al.ArtistID, &al.ArtistName,
			&al.AlbumArtist, &al.Year, &al.Genre, &al.ArtworkHash, &al.TrackCount, &al.DiscCount,
		)
		if err != nil {
			return nil, 0, err
		}
		albums = append(albums, al)
	}

	return albums, totalCount, rows.Err()
}

// GetArtists returns paginated artists with optional search filter.
func (d *DB) GetArtists(limit, offset int, search string) ([]Artist, int64, error) {
	if limit <= 0 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	var whereSQL string
	var args []interface{}

	if search != "" {
		whereSQL = "WHERE name LIKE ?"
		args = append(args, "%"+search+"%")
	}

	var totalCount int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM artists %s", whereSQL)
	if err := d.db.QueryRow(countSQL, args...).Scan(&totalCount); err != nil {
		return nil, 0, err
	}

	querySQL := fmt.Sprintf(`
		SELECT id, name, normalized_name, artwork_hash, track_count, album_count
		FROM artists
		%s
		ORDER BY name ASC
		LIMIT ? OFFSET ?
	`, whereSQL)

	queryArgs := append(args, limit, offset)
	rows, err := d.db.Query(querySQL, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var artists []Artist
	for rows.Next() {
		var ar Artist
		if err := rows.Scan(&ar.ID, &ar.Name, &ar.NormalizedName, &ar.ArtworkHash, &ar.TrackCount, &ar.AlbumCount); err != nil {
			return nil, 0, err
		}
		artists = append(artists, ar)
	}

	return artists, totalCount, rows.Err()
}

// formatFTS5Query sanitizes and formats a search query into safe FTS5 prefix tokens.
func formatFTS5Query(rawQuery string) string {
	rawQuery = strings.TrimSpace(rawQuery)
	if rawQuery == "" {
		return ""
	}

	var sb strings.Builder
	for _, r := range rawQuery {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r > 127 {
			sb.WriteRune(r)
		} else {
			sb.WriteRune(' ')
		}
	}

	words := strings.Fields(sb.String())
	if len(words) == 0 {
		return ""
	}

	var tokens []string
	for _, w := range words {
		tokens = append(tokens, `"`+w+`"*`)
	}
	return strings.Join(tokens, " ")
}

// SearchFTS executes an instant multi-entity search using FTS5 for tracks and prefix filters for albums and artists.
func (d *DB) SearchFTS(query string, limit int) (*SearchResults, error) {
	if limit <= 0 {
		limit = 20
	}

	cleanQuery := strings.TrimSpace(query)
	if cleanQuery == "" {
		return &SearchResults{
			Tracks:  []Track{},
			Albums:  []Album{},
			Artists: []Artist{},
		}, nil
	}

	ftsQuery := formatFTS5Query(cleanQuery)

	// 1. Search Tracks with FTS5
	var tracks []Track
	if ftsQuery != "" {
		trackSQL := `
			SELECT 
				t.id, t.path, t.folder_id, t.artist_id, t.album_id, t.title, t.artist, t.album_artist,
				t.album, t.track_number, t.disc_number, t.year, t.genre, t.duration, t.sample_rate,
				t.bit_rate, t.bit_depth, t.channels, t.format, t.file_size, t.mtime, t.artwork_hash, t.date_added
			FROM tracks_fts f
			JOIN tracks t ON t.id = f.rowid
			WHERE tracks_fts MATCH ?
			ORDER BY rank
			LIMIT ?
		`
		tRows, err := d.db.Query(trackSQL, ftsQuery, limit)
		if err != nil {
			return nil, fmt.Errorf("search tracks fts: %w", err)
		}
		defer tRows.Close()

		for tRows.Next() {
			var tr Track
			var dateAdded int64
			if err := tRows.Scan(
				&tr.ID, &tr.Path, &tr.FolderID, &tr.ArtistID, &tr.AlbumID, &tr.Title, &tr.Artist, &tr.AlbumArtist,
				&tr.Album, &tr.TrackNumber, &tr.DiscNumber, &tr.Year, &tr.Genre, &tr.Duration, &tr.SampleRate,
				&tr.BitRate, &tr.BitDepth, &tr.Channels, &tr.Format, &tr.FileSize, &tr.MTime, &tr.ArtworkHash, &dateAdded,
			); err != nil {
				return nil, err
			}
			tr.DateAdded = time.Unix(dateAdded, 0)
			tracks = append(tracks, tr)
		}
	}
	if tracks == nil {
		tracks = []Track{}
	}

	// 2. Search Albums
	albumSQL := `
		SELECT 
			a.id, a.title, a.normalized_title, a.artist_id, COALESCE(ar.name, '') as artist_name,
			a.album_artist, a.year, a.genre, a.artwork_hash, a.track_count, a.disc_count
		FROM albums a
		LEFT JOIN artists ar ON a.artist_id = ar.id
		WHERE a.title LIKE ? OR a.album_artist LIKE ?
		ORDER BY a.title ASC
		LIMIT ?
	`
	likePattern := "%" + cleanQuery + "%"
	aRows, err := d.db.Query(albumSQL, likePattern, likePattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search albums: %w", err)
	}
	defer aRows.Close()

	var albums []Album
	for aRows.Next() {
		var al Album
		if err := aRows.Scan(
			&al.ID, &al.Title, &al.NormalizedTitle, &al.ArtistID, &al.ArtistName,
			&al.AlbumArtist, &al.Year, &al.Genre, &al.ArtworkHash, &al.TrackCount, &al.DiscCount,
		); err != nil {
			return nil, err
		}
		albums = append(albums, al)
	}

	// 3. Search Artists
	artistSQL := `
		SELECT id, name, normalized_name, artwork_hash, track_count, album_count
		FROM artists
		WHERE name LIKE ?
		ORDER BY name ASC
		LIMIT ?
	`
	arRows, err := d.db.Query(artistSQL, likePattern, limit)
	if err != nil {
		return nil, fmt.Errorf("search artists: %w", err)
	}
	defer arRows.Close()

	var artists []Artist
	for arRows.Next() {
		var ar Artist
		if err := arRows.Scan(&ar.ID, &ar.Name, &ar.NormalizedName, &ar.ArtworkHash, &ar.TrackCount, &ar.AlbumCount); err != nil {
			return nil, err
		}
		artists = append(artists, ar)
	}

	return &SearchResults{
		Tracks:  tracks,
		Albums:  albums,
		Artists: artists,
	}, nil
}
