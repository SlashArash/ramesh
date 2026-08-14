package library

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/dhowden/tag"
)

var (
	// Regex patterns for fallback metadata extraction from filenames
	reTrackArtistTitle = regexp.MustCompile(`^(\d+)[\s\.\-_]+(.+?)\s*-\s*(.+)$`)
	reArtistTitle      = regexp.MustCompile(`^(.+?)\s*-\s*(.+)$`)
	reTrackTitle       = regexp.MustCompile(`^(\d+)[\s\.\-_]+(.+)$`)
)

// ParseAudioFile reads and extracts metadata, technical specs, and artwork bytes from an audio file.
func ParseAudioFile(filePath string, folderID int64) (*ParsedTrack, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open audio file: %w", err)
	}
	defer file.Close()

	stat, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(filePath))
	format := strings.ToUpper(strings.TrimPrefix(ext, "."))
	if format == "MP4" || format == "M4A" || format == "ALAC" {
		format = "M4A"
	}

	parsed := &ParsedTrack{
		Path:     filePath,
		FolderID: folderID,
		Format:   format,
		FileSize: stat.Size(),
		MTime:    stat.ModTime().Unix(),
		Channels: 2,
	}

	// 1. Tag extraction using dhowden/tag
	tags, err := tag.ReadFrom(file)
	if err == nil && tags != nil {
		parsed.Title = strings.TrimSpace(tags.Title())
		parsed.Artist = strings.TrimSpace(tags.Artist())
		parsed.AlbumArtist = strings.TrimSpace(tags.AlbumArtist())
		parsed.Album = strings.TrimSpace(tags.Album())
		parsed.Genre = strings.TrimSpace(tags.Genre())
		parsed.Year = tags.Year()

		trackNum, _ := tags.Track()
		parsed.TrackNumber = trackNum

		discNum, _ := tags.Disc()
		if discNum > 0 {
			parsed.DiscNumber = discNum
		} else {
			parsed.DiscNumber = 1
		}

		if pic := tags.Picture(); pic != nil && len(pic.Data) > 0 {
			parsed.ArtworkBytes = pic.Data
		}
	}

	// 2. Fast technical header parsing (duration, sample rate, bit depth, bit rate, channels)
	_, _ = file.Seek(0, io.SeekStart)
	tech, err := parseTechnicalHeaders(file, ext, stat.Size())
	if err == nil && tech != nil {
		if tech.Duration > 0 {
			parsed.Duration = tech.Duration
		}
		if tech.SampleRate > 0 {
			parsed.SampleRate = tech.SampleRate
		}
		if tech.BitRate > 0 {
			parsed.BitRate = tech.BitRate
		}
		if tech.BitDepth > 0 {
			parsed.BitDepth = tech.BitDepth
		}
		if tech.Channels > 0 {
			parsed.Channels = tech.Channels
		}
	}

	// 3. Heuristic Fallbacks for missing tags
	applyHeuristicFallbacks(parsed, filePath)

	return parsed, nil
}

type techInfo struct {
	Duration   float64
	SampleRate int
	BitRate    int
	BitDepth   int
	Channels   int
}

// parseTechnicalHeaders inspects container headers for exact sample rate, bit depth, channels, and duration.
func parseTechnicalHeaders(r io.ReadSeeker, ext string, fileSize int64) (*techInfo, error) {
	switch ext {
	case ".flac":
		return parseFLACHeader(r)
	case ".wav":
		return parseWAVHeader(r, fileSize)
	case ".mp3":
		return parseMP3Header(r, fileSize)
	default:
		return &techInfo{SampleRate: 44100, Channels: 2, BitDepth: 16}, nil
	}
}

// parseFLACHeader extracts STREAMINFO block from FLAC file (first 42 bytes).
func parseFLACHeader(r io.ReadSeeker) (*techInfo, error) {
	var header [42]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}

	if string(header[0:4]) != "fLaC" {
		return nil, fmt.Errorf("not a valid flac file")
	}

	// STREAMINFO is block type 0 (byte 4 & 0x7F == 0)
	streamInfo := header[8:42]

	// Sample rate (20 bits): streamInfo[10..12]
	sampleRate := (int(streamInfo[10]) << 12) | (int(streamInfo[11]) << 4) | (int(streamInfo[12]) >> 4)

	// Channels (3 bits): (streamInfo[12] >> 1) & 0x07 + 1
	channels := int((streamInfo[12]>>1)&0x07) + 1

	// Bits per sample (5 bits): ((streamInfo[12] & 0x01) << 4) | (streamInfo[13] >> 4) + 1
	bitDepth := (int(streamInfo[12]&0x01) << 4) | int(streamInfo[13]>>4) + 1

	// Total samples in stream (36 bits): ((streamInfo[13] & 0x0F) << 32) | (streamInfo[14..17])
	totalSamplesHigh := int64(streamInfo[13] & 0x0F)
	totalSamplesLow := int64(binary.BigEndian.Uint32(streamInfo[14:18]))
	totalSamples := (totalSamplesHigh << 32) | totalSamplesLow

	var duration float64
	if sampleRate > 0 {
		duration = float64(totalSamples) / float64(sampleRate)
	}

	return &techInfo{
		Duration:   duration,
		SampleRate: sampleRate,
		BitDepth:   bitDepth,
		Channels:   channels,
	}, nil
}

// parseWAVHeader extracts fmt and data chunks from WAV RIFF structure.
func parseWAVHeader(r io.ReadSeeker, fileSize int64) (*techInfo, error) {
	var header [12]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}

	if string(header[0:4]) != "RIFF" || string(header[8:12]) != "WAVE" {
		return nil, fmt.Errorf("not a valid wav file")
	}

	info := &techInfo{
		SampleRate: 44100,
		Channels:   2,
		BitDepth:   16,
	}

	var dataSize int64

	// Read chunks until fmt and data are found or EOF
	for {
		var chunkHeader [8]byte
		if _, err := io.ReadFull(r, chunkHeader[:]); err != nil {
			break
		}

		chunkID := string(chunkHeader[0:4])
		chunkSize := int64(binary.LittleEndian.Uint32(chunkHeader[4:8]))

		if chunkID == "fmt " {
			var fmtData [16]byte
			toRead := chunkSize
			if toRead > 16 {
				toRead = 16
			}
			if _, err := io.ReadFull(r, fmtData[:toRead]); err != nil {
				return nil, err
			}

			info.Channels = int(binary.LittleEndian.Uint16(fmtData[2:4]))
			info.SampleRate = int(binary.LittleEndian.Uint32(fmtData[4:8]))
			info.BitRate = int(binary.LittleEndian.Uint32(fmtData[8:12])) * 8
			info.BitDepth = int(binary.LittleEndian.Uint16(fmtData[14:16]))

			if chunkSize > toRead {
				if _, err := r.Seek(chunkSize-toRead, io.SeekCurrent); err != nil {
					return nil, err
				}
			}
		} else if chunkID == "data" {
			dataSize = chunkSize
			break
		} else {
			// Skip other chunks
			if _, err := r.Seek(chunkSize, io.SeekCurrent); err != nil {
				break
			}
		}
	}

	if dataSize > 0 && info.SampleRate > 0 && info.Channels > 0 && info.BitDepth > 0 {
		bytesPerSample := (info.BitDepth / 8) * info.Channels
		if bytesPerSample > 0 {
			totalSamples := dataSize / int64(bytesPerSample)
			info.Duration = float64(totalSamples) / float64(info.SampleRate)
		}
	} else if dataSize == 0 && info.BitRate > 0 {
		// Fallback from file size
		info.Duration = float64(fileSize*8) / float64(info.BitRate)
	}

	return info, nil
}

// parseMP3Header finds the first MPEG audio frame and parses Xing/Info VBR headers or calculates CBR duration.
func parseMP3Header(r io.ReadSeeker, fileSize int64) (*techInfo, error) {
	var id3Header [10]byte
	var audioStart int64 = 0

	if _, err := io.ReadFull(r, id3Header[:]); err == nil {
		if string(id3Header[0:3]) == "ID3" {
			// Calculate ID3v2 tag length from 4 syncsafe bytes
			tagSize := (int64(id3Header[6]&0x7F) << 21) |
				(int64(id3Header[7]&0x7F) << 14) |
				(int64(id3Header[8]&0x7F) << 7) |
				int64(id3Header[9]&0x7F)
			audioStart = 10 + tagSize
		}
	}

	if _, err := r.Seek(audioStart, io.SeekStart); err != nil {
		return nil, err
	}

	// Read buffer to locate first sync word (0xFFE or 0xFFF)
	buf := make([]byte, 8192)
	n, err := r.Read(buf)
	if err != nil && err != io.EOF {
		return nil, err
	}

	syncIdx := -1
	for i := 0; i < n-4; i++ {
		if buf[i] == 0xFF && (buf[i+1]&0xE0) == 0xE0 {
			syncIdx = i
			break
		}
	}

	if syncIdx == -1 {
		return &techInfo{SampleRate: 44100, Channels: 2, BitDepth: 16}, nil
	}

	// Parse MPEG header
	b1 := buf[syncIdx+1]
	b2 := buf[syncIdx+2]
	b3 := buf[syncIdx+3]

	versionBits := (b1 >> 3) & 0x03
	layerBits := (b1 >> 1) & 0x03
	bitrateIdx := int((b2 >> 4) & 0x0F)
	sampleRateIdx := int((b2 >> 2) & 0x03)
	channelMode := int((b3 >> 6) & 0x03)

	channels := 2
	if channelMode == 3 { // Single channel (mono)
		channels = 1
	}

	// MPEG-1 Layer 3 sample rate table
	sampleRates := []int{44100, 48000, 32000}
	sampleRate := 44100
	if sampleRateIdx < len(sampleRates) {
		sampleRate = sampleRates[sampleRateIdx]
	}

	// MPEG-1 Layer 3 bitrate table (kbps)
	bitrates := []int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitrateKbps := 128
	if bitrateIdx < len(bitrates) && bitrates[bitrateIdx] > 0 {
		bitrateKbps = bitrates[bitrateIdx]
	}

	// Check for Xing / Info / VBRI header
	// In MPEG-1 Layer 3, Xing header is located at offset 36 (stereo) or 21 (mono) from syncIdx
	xingOffset := syncIdx + 36
	if channels == 1 {
		xingOffset = syncIdx + 21
	}

	audioBytes := fileSize - audioStart
	var duration float64

	if xingOffset+8 < n {
		magic := string(buf[xingOffset : xingOffset+4])
		if magic == "Xing" || magic == "Info" {
			flags := binary.BigEndian.Uint32(buf[xingOffset+4 : xingOffset+8])
			if (flags&0x0001) != 0 && xingOffset+12 <= n { // FRAMES flag present
				frames := binary.BigEndian.Uint32(buf[xingOffset+8 : xingOffset+12])
				if sampleRate > 0 && frames > 0 {
					duration = float64(frames*1152) / float64(sampleRate)
				}
			}
		}
	}

	// Fallback to CBR calculation if VBR Xing not present
	if duration <= 0 && bitrateKbps > 0 {
		duration = float64(audioBytes*8) / float64(bitrateKbps*1000)
	}

	_ = versionBits
	_ = layerBits

	return &techInfo{
		Duration:   duration,
		SampleRate: sampleRate,
		BitRate:    bitrateKbps * 1000,
		BitDepth:   16,
		Channels:   channels,
	}, nil
}

// applyHeuristicFallbacks infers missing tags from filename regex and directory paths.
func applyHeuristicFallbacks(pt *ParsedTrack, filePath string) {
	fileName := filepath.Base(filePath)
	nameWithoutExt := strings.TrimSuffix(fileName, filepath.Ext(fileName))

	// If Title is missing, attempt filename regex
	if pt.Title == "" {
		if match := reTrackArtistTitle.FindStringSubmatch(nameWithoutExt); len(match) == 4 {
			if pt.TrackNumber == 0 {
				if num, err := strconv.Atoi(match[1]); err == nil {
					pt.TrackNumber = num
				}
			}
			if pt.Artist == "" {
				pt.Artist = strings.TrimSpace(match[2])
			}
			pt.Title = strings.TrimSpace(match[3])
		} else if match := reArtistTitle.FindStringSubmatch(nameWithoutExt); len(match) == 3 {
			if pt.Artist == "" {
				pt.Artist = strings.TrimSpace(match[1])
			}
			pt.Title = strings.TrimSpace(match[2])
		} else if match := reTrackTitle.FindStringSubmatch(nameWithoutExt); len(match) == 3 {
			if pt.TrackNumber == 0 {
				if num, err := strconv.Atoi(match[1]); err == nil {
					pt.TrackNumber = num
				}
			}
			pt.Title = strings.TrimSpace(match[2])
		} else {
			pt.Title = nameWithoutExt
		}
	}

	// Clean up title (remove leading track number if left)
	pt.Title = cleanTitle(pt.Title)

	// If Album or Artist is still missing, infer from folder hierarchy
	dir := filepath.Dir(filePath)
	parentDir := filepath.Base(dir)
	grandParentDir := filepath.Base(filepath.Dir(dir))

	if pt.Album == "" && parentDir != "" && parentDir != "." && parentDir != "/" {
		pt.Album = parentDir
	}
	if pt.Artist == "" && grandParentDir != "" && grandParentDir != "." && grandParentDir != "/" {
		pt.Artist = grandParentDir
	}

	if pt.Artist == "" {
		pt.Artist = "Unknown Artist"
	}
	if pt.Album == "" {
		pt.Album = "Unknown Album"
	}
	if pt.AlbumArtist == "" {
		pt.AlbumArtist = pt.Artist
	}
	if pt.DiscNumber <= 0 {
		pt.DiscNumber = 1
	}
}

// cleanTitle removes formatting artifacts like "01. Title" or leading dashes.
func cleanTitle(title string) string {
	cleaned := strings.TrimSpace(title)
	if match := reTrackTitle.FindStringSubmatch(cleaned); len(match) == 3 {
		return strings.TrimSpace(match[2])
	}
	return cleaned
}
