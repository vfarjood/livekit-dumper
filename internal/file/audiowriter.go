package file

import (
	"os"
	"strconv"
	"sync"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v3/pkg/media/oggwriter"
)

// AudioWriter writes dump data to a file
type AudioWriter struct {
	file      *os.File
	roomId    string
	path      string
	mu        sync.Mutex
	log       logger.Logger
	oggWriter *oggwriter.OggWriter
}

// NewAudioWriter creates a new Writer instance.
func NewAudioWriter(roomId string, sessionId string, fileName string, metadata map[string]string, l logger.Logger, cfg *config.Config) (*AudioWriter, error) {
	l.Debugw("Creating audio writer", "room", roomId, "fileName", fileName, "sessionId", sessionId)

	// Determine file extension based on mode and codec
	ext := determineFileExtension(fileName, cfg.Output.Mode, metadata["codec"])
	fullPath, err := createFullPath(cfg.Output.Path, roomId, sessionId, fileName, ext, l)
	if err != nil {
		return nil, err
	}

	// Open the file
	f, err := os.OpenFile(fullPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		l.Errorw("Failed to open file", err, "path", fullPath, "room", roomId)
		return nil, err
	}

	w := &AudioWriter{
		file:   f,
		roomId: roomId,
		path:   fullPath,
		log:    l,
	}

	// Initialize OggWriter only for audio/opus mode
	if cfg.Output.Mode == "audio" && metadata["codec"] == "audio/opus" {
		channels, err := strconv.Atoi(metadata["channels"])
		if err != nil {
			if e := f.Close(); e != nil {
				l.Errorw("Failed to close file after invalid channels", e, "path", fullPath, "room", roomId)
			}
			l.Warnw("Invalid channels in metadata", err, "room", roomId, "path", fullPath)
			return nil, err
		}
		clockRate, err := strconv.Atoi(metadata["clockRate"])
		if err != nil {
			if e := f.Close(); e != nil {
				l.Errorw("Failed to close file after invalid clockRate", e, "path", fullPath, "room", roomId)
			}
			l.Warnw("Invalid clockRate in metadata", err, "room", roomId, "path", fullPath)
			return nil, err
		}

		w.oggWriter, err = oggwriter.NewWith(f, uint32(clockRate), uint16(channels))
		if err != nil {
			if e := f.Close(); e != nil {
				l.Errorw("Failed to close file after OggWriter creation failure", e, "path", fullPath, "room", roomId)
			}
			l.Errorw("Failed to create OggWriter", err, "room", roomId, "path", fullPath)
			return nil, err
		}
	} else {
		l.Warnw("OggWriter not initialized due to unsupported mode or codec", nil, "room", roomId, "mode", cfg.Output.Mode, "codec", metadata["codec"])
	}

	l.Infow("Audio writer initialized", "path", fullPath, "room", roomId)
	return w, nil
}

// Close writes EOF and closes the file
func (w *AudioWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.log.Debugw("Closing audio writer", "room", w.roomId, "path", w.path)

	// Close OggWriter if it exists
	if w.oggWriter != nil {
		if err := w.oggWriter.Close(); err != nil {
			w.log.Errorw("Failed to close OggWriter", err, "room", w.roomId, "path", w.path)
			return err
		}
		w.log.Debugw("OggWriter closed", "room", w.roomId, "path", w.path)
	}

	if err := w.file.Close(); err != nil {
		w.log.Errorw("Failed to close file", err, "path", w.path, "room", w.roomId)
		return err
	}

	w.log.Infow("File closed successfully", "path", w.path, "room", w.roomId)
	return nil
}

func (w *AudioWriter) WriteRTP(packet *rtp.Packet) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.oggWriter != nil {
		// w.log.Debugw("Writing RTP packet to Ogg", "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
		err := w.oggWriter.WriteRTP(packet)
		if err != nil {
			w.log.Errorw("Failed to write Opus packet to Ogg", err, "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
			return err
		}
		// w.log.Debugw("RTP packet written to Ogg", "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
	}
	return nil
}

func (w *AudioWriter) WriteRTCP(packet rtcp.Packet) error {
	return nil
}

func (w *AudioWriter) WriteSDP(sdp string) error {
	return nil
}
