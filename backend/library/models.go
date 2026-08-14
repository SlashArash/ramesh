package library

import "time"

// Folder represents a scanned music library directory.
type Folder struct {
	ID            int64     `json:"id"`
	Path          string    `json:"path"`
	LastScannedAt time.Time `json:"last_scanned_at"`
	TrackCount    int       `json:"track_count"`
	CreatedAt     time.Time `json:"created_at"`
}

// Artist represents an aggregated artist entity.
type Artist struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	NormalizedName string `json:"normalized_name"`
	ArtworkHash    string `json:"artwork_hash,omitempty"`
	TrackCount     int    `json:"track_count"`
	AlbumCount     int    `json:"album_count"`
}

// Album represents an aggregated album entity.
type Album struct {
	ID              int64  `json:"id"`
	Title           string `json:"title"`
	NormalizedTitle string `json:"normalized_title"`
	ArtistID        *int64 `json:"artist_id,omitempty"`
	ArtistName      string `json:"artist_name,omitempty"`
	AlbumArtist     string `json:"album_artist,omitempty"`
	Year            int    `json:"year"`
	Genre           string `json:"genre,omitempty"`
	ArtworkHash     string `json:"artwork_hash,omitempty"`
	TrackCount      int    `json:"track_count"`
	DiscCount       int    `json:"disc_count"`
}

// Track represents an audio track with metadata, tech specs, and file paths.
type Track struct {
	ID          int64     `json:"id"`
	Path        string    `json:"path"`
	FolderID    int64     `json:"folder_id"`
	ArtistID    *int64    `json:"artist_id,omitempty"`
	AlbumID     *int64    `json:"album_id,omitempty"`
	Title       string    `json:"title"`
	Artist      string    `json:"artist"`
	AlbumArtist string    `json:"album_artist,omitempty"`
	Album       string    `json:"album"`
	TrackNumber int       `json:"track_number"`
	DiscNumber  int       `json:"disc_number"`
	Year        int       `json:"year"`
	Genre       string    `json:"genre,omitempty"`
	Duration    float64   `json:"duration"` // Duration in seconds
	SampleRate  int       `json:"sample_rate"`
	BitRate     int       `json:"bit_rate"`
	BitDepth    int       `json:"bit_depth"`
	Channels    int       `json:"channels"`
	Format      string    `json:"format"` // FLAC, MP3, WAV, OGG, M4A, etc.
	FileSize    int64     `json:"file_size"`
	MTime       int64     `json:"mtime"` // Unix timestamp in seconds
	ArtworkHash string    `json:"artwork_hash,omitempty"`
	DateAdded   time.Time `json:"date_added"`
}

// ParsedTrack holds in-flight metadata extracted by workers before DB persistence.
type ParsedTrack struct {
	Path         string
	FolderID     int64
	Title        string
	Artist       string
	AlbumArtist  string
	Album        string
	TrackNumber  int
	DiscNumber   int
	Year         int
	Genre        string
	Duration     float64
	SampleRate   int
	BitRate      int
	BitDepth     int
	Channels     int
	Format       string
	FileSize     int64
	MTime        int64
	ArtworkHash  string
	ArtworkBytes []byte // Raw cover art if newly extracted and needs disk caching
}

// TrackQuery specifies filtering, searching, and pagination options.
type TrackQuery struct {
	FolderID  *int64  `json:"folder_id,omitempty"`
	ArtistID  *int64  `json:"artist_id,omitempty"`
	AlbumID   *int64  `json:"album_id,omitempty"`
	Genre     *string `json:"genre,omitempty"`
	Search    *string `json:"search,omitempty"`
	SortBy    string  `json:"sort_by"`    // "title", "artist", "album", "duration", "track_number", "date_added"
	SortOrder string  `json:"sort_order"` // "asc", "desc"
	Limit     int     `json:"limit"`
	Offset    int     `json:"offset"`
}

// PaginatedResult is a generic wrapper for paginated collections.
type PaginatedResult[T any] struct {
	Items      []T   `json:"items"`
	TotalCount int64 `json:"total_count"`
	Limit      int   `json:"limit"`
	Offset     int   `json:"offset"`
}

// SearchResults aggregates FTS5 search matches across tracks, albums, and artists.
type SearchResults struct {
	Tracks  []Track  `json:"tracks"`
	Albums  []Album  `json:"albums"`
	Artists []Artist `json:"artists"`
}

// ScanProgressPayload contains real-time throttled scanning stats emitted to the UI.
type ScanProgressPayload struct {
	Status        string  `json:"status"` // "discovering", "indexing", "reconciling", "idle"
	CurrentFolder string  `json:"current_folder"`
	CurrentFile   string  `json:"current_file"`
	ScannedFiles  int64   `json:"scanned_files"`
	TotalFiles    int64   `json:"total_files"`
	Percentage    float64 `json:"percentage"`
	SpeedFPS      int     `json:"speed_fps"` // Files processed per second
}

// ScanSummary contains statistics emitted when a library scan finishes.
type ScanSummary struct {
	FolderID      int64   `json:"folder_id"`
	FolderPath    string  `json:"folder_path"`
	TotalFiles    int64   `json:"total_files"`
	AddedTracks   int64   `json:"added_tracks"`
	UpdatedTracks int64   `json:"updated_tracks"`
	DeletedTracks int64   `json:"deleted_tracks"`
	DurationSec   float64 `json:"duration_seconds"`
}

// FileStamp holds lightweight stat information for incremental scanning.
type FileStamp struct {
	MTime int64
	Size  int64
}
