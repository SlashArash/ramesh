package library

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestApplyHeuristicFallbacks(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		initial     ParsedTrack
		wantTitle   string
		wantArtist  string
		wantAlbum   string
		wantTrack   int
		wantDiscNum int
	}{
		{
			name:        "Full track artist title pattern",
			path:        "/Music/Rock/01 - Pink Floyd - Time.mp3",
			initial:     ParsedTrack{},
			wantTitle:   "Time",
			wantArtist:  "Pink Floyd",
			wantAlbum:   "Rock",
			wantTrack:   1,
			wantDiscNum: 1,
		},
		{
			name:        "Artist - Title pattern",
			path:        "/Music/Led Zeppelin - Stairway to Heaven.flac",
			initial:     ParsedTrack{},
			wantTitle:   "Stairway to Heaven",
			wantArtist:  "Led Zeppelin",
			wantAlbum:   "Music",
			wantTrack:   0,
			wantDiscNum: 1,
		},
		{
			name:        "Track Number Title pattern",
			path:        "/Music/Queen/A Night at the Opera/04. You're My Best Friend.wav",
			initial:     ParsedTrack{},
			wantTitle:   "You're My Best Friend",
			wantArtist:  "Queen",
			wantAlbum:   "A Night at the Opera",
			wantTrack:   4,
			wantDiscNum: 1,
		},
		{
			name: "Preserve already extracted tags",
			path: "/Music/Track.mp3",
			initial: ParsedTrack{
				Title:       "Custom Title",
				Artist:      "Custom Artist",
				Album:       "Custom Album",
				TrackNumber: 7,
				DiscNumber:  2,
			},
			wantTitle:   "Custom Title",
			wantArtist:  "Custom Artist",
			wantAlbum:   "Custom Album",
			wantTrack:   7,
			wantDiscNum: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pt := tt.initial
			applyHeuristicFallbacks(&pt, tt.path)

			if pt.Title != tt.wantTitle {
				t.Errorf("Title = %q, want %q", pt.Title, tt.wantTitle)
			}
			if pt.Artist != tt.wantArtist {
				t.Errorf("Artist = %q, want %q", pt.Artist, tt.wantArtist)
			}
			if pt.Album != tt.wantAlbum {
				t.Errorf("Album = %q, want %q", pt.Album, tt.wantAlbum)
			}
			if pt.TrackNumber != tt.wantTrack {
				t.Errorf("TrackNumber = %d, want %d", pt.TrackNumber, tt.wantTrack)
			}
			if pt.DiscNumber != tt.wantDiscNum {
				t.Errorf("DiscNumber = %d, want %d", pt.DiscNumber, tt.wantDiscNum)
			}
		})
	}
}

func TestParseFLACHeader(t *testing.T) {
	// Build a valid 42-byte FLAC header
	buf := make([]byte, 42)
	copy(buf[0:4], "fLaC")
	// Block type 0 (STREAMINFO), length 34
	buf[4] = 0x00
	buf[5] = 0x00
	buf[6] = 0x00
	buf[7] = 34

	// STREAMINFO starts at offset 8
	// Sample rate: 96000 (0x17700), 20 bits
	// Channels: 2 (value 1 in 3 bits)
	// Bits per sample: 24 (value 23 in 5 bits = 0x17)
	// Total samples: 960,000 (0xEA600) -> 10.0 seconds
	streamInfo := buf[8:42]
	// byte 10..12: sample rate (96000 = 0x17700 -> (0x17 << 12) | (0x70 << 4) | (0x0 << 4))
	streamInfo[10] = 0x17
	streamInfo[11] = 0x70
	streamInfo[12] = 0x00 | (1 << 1) | (0x17 >> 4) // sample rate low (4 bits=0), channels-1 (3 bits=1), bps high (1 bit)
	streamInfo[13] = ((0x17 & 0x0F) << 4) | 0x00   // bps low (4 bits), total samples high (4 bits)
	binary.BigEndian.PutUint32(streamInfo[14:18], 960000)

	reader := bytes.NewReader(buf)
	info, err := parseFLACHeader(reader)
	if err != nil {
		t.Fatalf("parseFLACHeader error: %v", err)
	}

	if info.SampleRate != 96000 {
		t.Errorf("SampleRate = %d, want 96000", info.SampleRate)
	}
	if info.Channels != 2 {
		t.Errorf("Channels = %d, want 2", info.Channels)
	}
	if info.BitDepth != 24 {
		t.Errorf("BitDepth = %d, want 24", info.BitDepth)
	}
	if info.Duration < 9.99 || info.Duration > 10.01 {
		t.Errorf("Duration = %f, want 10.0", info.Duration)
	}
}

func TestParseWAVHeader(t *testing.T) {
	// Build a valid WAV header
	buf := new(bytes.Buffer)
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+176400)) // file size - 8
	buf.WriteString("WAVE")

	// fmt chunk
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))     // chunk size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))      // PCM format
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))      // 2 channels
	_ = binary.Write(buf, binary.LittleEndian, uint32(44100))  // sample rate
	_ = binary.Write(buf, binary.LittleEndian, uint32(176400)) // byte rate
	_ = binary.Write(buf, binary.LittleEndian, uint16(4))      // block align
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))     // 16 bits per sample

	// data chunk (176400 bytes = 1 second at 44100Hz 16-bit stereo)
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(176400))

	reader := bytes.NewReader(buf.Bytes())
	info, err := parseWAVHeader(reader, int64(buf.Len()))
	if err != nil {
		t.Fatalf("parseWAVHeader error: %v", err)
	}

	if info.SampleRate != 44100 {
		t.Errorf("SampleRate = %d, want 44100", info.SampleRate)
	}
	if info.Channels != 2 {
		t.Errorf("Channels = %d, want 2", info.Channels)
	}
	if info.BitDepth != 16 {
		t.Errorf("BitDepth = %d, want 16", info.BitDepth)
	}
	if info.Duration < 0.99 || info.Duration > 1.01 {
		t.Errorf("Duration = %f, want 1.0", info.Duration)
	}
}

func TestParseAudioFileIntegration(t *testing.T) {
	tempDir := t.TempDir()
	filePath := filepath.Join(tempDir, "01 - Pink Floyd - Comfortably Numb.wav")

	// Write mock WAV file
	buf := new(bytes.Buffer)
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+88200))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))
	_ = binary.Write(buf, binary.LittleEndian, uint32(44100))
	_ = binary.Write(buf, binary.LittleEndian, uint32(176400))
	_ = binary.Write(buf, binary.LittleEndian, uint16(4))
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(88200)) // 0.5s duration
	buf.Write(make([]byte, 88200))

	if err := os.WriteFile(filePath, buf.Bytes(), 0644); err != nil {
		t.Fatalf("failed to write test audio file: %v", err)
	}

	pt, err := ParseAudioFile(filePath, 1)
	if err != nil {
		t.Fatalf("ParseAudioFile error: %v", err)
	}

	if pt.Title != "Comfortably Numb" {
		t.Errorf("Title = %q, want 'Comfortably Numb'", pt.Title)
	}
	if pt.Artist != "Pink Floyd" {
		t.Errorf("Artist = %q, want 'Pink Floyd'", pt.Artist)
	}
	if pt.TrackNumber != 1 {
		t.Errorf("TrackNumber = %d, want 1", pt.TrackNumber)
	}
	if pt.Format != "WAV" {
		t.Errorf("Format = %q, want 'WAV'", pt.Format)
	}
	if pt.Duration < 0.49 || pt.Duration > 0.51 {
		t.Errorf("Duration = %f, want ~0.5s", pt.Duration)
	}
}
