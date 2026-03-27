package test

import (
	"os"
	"path/filepath"
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/assert"
)

// Test_NewAudioWriter_Success_With_Ogg
func Test_NewAudioWriter_Success_With_Ogg(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "2",
		"clockRate": "48000",
	}

	// Ensure directory exists
	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err, "Failed to create directory")

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err, "Expected no error creating AudioWriter")
	assert.NotNil(t, writer, "Expected non-nil AudioWriter")

	// Verify file exists
	fullPath := filepath.Join(dir, "test-file.ogg")
	_, err = os.Stat(fullPath)
	assert.NoError(t, err, "Expected file to be created")

}

// Test_NewAudioWriter_Success_Without_Ogg
func Test_NewAudioWriter_Success_Without_Ogg(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "rtp",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec": "audio/opus",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err, "Failed to create directory")

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err, "Expected no error creating AudioWriter")
	assert.NotNil(t, writer, "Expected non-nil AudioWriter")

	fullPath := filepath.Join(dir, "test-file.dump")
	_, err = os.Stat(fullPath)
	assert.NoError(t, err, "Expected file to be created")

	err = writer.Close()
	assert.NoError(t, err, "Expected no error closing writer")
}

// Test_NewAudioWriter_Invalid_Metadata
func Test_NewAudioWriter_Invalid_Metadata(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "invalid",
		"clockRate": "48000",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.Error(t, err, "Expected error with invalid channels")
	assert.Nil(t, writer, "Expected nil AudioWriter")
}

// Test_NewAudioWriter_File_Open_Failure
func Test_NewAudioWriter_File_Open_Failure(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: "/invalid/path",
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec": "audio/opus",
	}

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.Error(t, err, "Expected error with invalid path")
	assert.Nil(t, writer, "Expected nil AudioWriter")
}

// Test_AudioWriter_Close
func Test_AudioWriter_Close(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "2",
		"clockRate": "48000",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err)
	assert.NotNil(t, writer)
}

// Test_AudioWriter_WriteRTP_With_Ogg
func Test_AudioWriter_WriteRTP_With_Ogg(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "2",
		"clockRate": "48000",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err)
	assert.NotNil(t, writer)

	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	err = writer.WriteRTP(pkt)
	assert.NoError(t, err, "Expected no error writing RTP packet")
}

// Test_AudioWriter_WriteRTP_Without_Ogg
func Test_AudioWriter_WriteRTP_Without_Ogg(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "rtp",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec": "audio/opus",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err)
	assert.NotNil(t, writer)

	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	err = writer.WriteRTP(pkt)
	assert.NoError(t, err, "Expected no error writing RTP packet (noop)")
}

// Test_AudioWriter_WriteRTCP
func Test_AudioWriter_WriteRTCP(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "2",     // Required for audio mode
		"clockRate": "48000", // Required for audio mode
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err, "Expected no error creating AudioWriter")
	assert.NotNil(t, writer, "Expected non-nil AudioWriter")

	pkt := &rtcp.SenderReport{SSRC: 12345}
	err = writer.WriteRTCP(pkt)
	assert.NoError(t, err, "Expected no error writing RTCP (noop)")

}

// Test_AudioWriter_WriteSDP
func Test_AudioWriter_WriteSDP(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	metadata := map[string]string{
		"codec":     "audio/opus",
		"channels":  "2",
		"clockRate": "48000",
	}

	dir := filepath.Join(cfg.Output.Path, "test-room", "test-session")
	err := os.MkdirAll(dir, 0755)
	assert.NoError(t, err)

	writer, err := file.NewAudioWriter("test-room", "test-session", "test-file", metadata, log, cfg)
	assert.NoError(t, err)
	assert.NotNil(t, writer)

	err = writer.WriteSDP("test-sdp")
	assert.NoError(t, err, "Expected no error writing SDP (noop)")
}
