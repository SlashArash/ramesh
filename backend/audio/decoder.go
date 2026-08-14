package audio

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gopxl/beep/v2"
	"github.com/gopxl/beep/v2/flac"
	"github.com/gopxl/beep/v2/mp3"
	"github.com/gopxl/beep/v2/vorbis"
	"github.com/gopxl/beep/v2/wav"
)

// DecodedAudio holds the decoded audio stream, format metadata, and underlying file handle.
type DecodedAudio struct {
	File     *os.File
	Streamer beep.StreamSeekCloser
	Format   beep.Format
	Info     TrackInfo
}

// DecodeFile inspects the file extension and opens/decodes the audio file into a StreamSeekCloser.
func DecodeFile(path string) (*DecodedAudio, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open audio file: %w", err)
	}

	ext := strings.ToLower(filepath.Ext(path))
	var streamer beep.StreamSeekCloser
	var format beep.Format
	var formatName string

	switch ext {
	case ".flac":
		streamer, format, err = flac.Decode(file)
		formatName = "FLAC"
	case ".mp3":
		streamer, format, err = mp3.Decode(file)
		formatName = "MP3"
	case ".wav":
		streamer, format, err = wav.Decode(file)
		formatName = "WAV"
	case ".ogg":
		streamer, format, err = vorbis.Decode(file)
		formatName = "OGG"
	default:
		_ = file.Close()
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFormat, ext)
	}

	if err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("failed to decode %s audio: %w", formatName, err)
	}

	totalSamples := int64(streamer.Len())
	durationSec := 0.0
	if format.SampleRate > 0 {
		durationSec = float64(totalSamples) / float64(format.SampleRate)
	}

	info := TrackInfo{
		FilePath:     path,
		Format:       formatName,
		SampleRate:   int(format.SampleRate),
		Channels:     format.NumChannels,
		Precision:    format.Precision,
		Duration:     durationSec,
		TotalSamples: totalSamples,
	}

	return &DecodedAudio{
		File:     file,
		Streamer: streamer,
		Format:   format,
		Info:     info,
	}, nil
}

// DecodeReader decodes from an io.ReadSeekCloser with an explicit format name (useful for in-memory or testing).
func DecodeReader(r io.ReadSeekCloser, formatExt string) (beep.StreamSeekCloser, beep.Format, error) {
	ext := strings.ToLower(formatExt)
	switch ext {
	case ".flac", "flac":
		return flac.Decode(r)
	case ".mp3", "mp3":
		return mp3.Decode(r)
	case ".wav", "wav":
		return wav.Decode(r)
	case ".ogg", "ogg", "vorbis":
		return vorbis.Decode(r)
	default:
		return nil, beep.Format{}, fmt.Errorf("%w: %s", ErrUnsupportedFormat, formatExt)
	}
}
