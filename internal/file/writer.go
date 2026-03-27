package file

import (
	"os"
	"path/filepath"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger" // Updated import
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

type Writer interface {
	WriteRTP(packet *rtp.Packet) error
	WriteRTCP(packet rtcp.Packet) error
	WriteSDP(sdp string) error
	Close() error
}

// determineFileExtension decides the file extension based on mode and codec
func determineFileExtension(fileName, mode, codec string) string {
	if ext := filepath.Ext(fileName); ext != "" {
		return ext // Use provided extension if present
	}

	switch mode {
	case ModeAudio:
		return ExtOpus
	case ModeVideo:
		switch codec {
		case "video/h264":
			return ExtH264
		case "video/vp8":
			return ExtVP8
		case "video/vp9":
			return ExtVP9
		case "video/av1":
			return ExtAV1
		default:
			return ExtRTP // Default for unknown video codecs
		}
	}
	return ExtRTP // Default to .dump for RTP or unknown modes
}

// createFullPath constructs the full file path and ensures the directory exists
func createFullPath(basePath, roomName, sessionId string, fileName, ext string, log logger.Logger) (string, error) {
	baseName := fileName
	if filepath.Ext(fileName) != "" {
		baseName = fileName[:len(fileName)-len(filepath.Ext(fileName))]
	}
	fullPath := filepath.Join(basePath, roomName, sessionId, baseName+ext)
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		log.Errorw("Failed to create output directory", err, "path", filepath.Dir(fullPath))
		return "", err
	}
	return fullPath, nil
}
