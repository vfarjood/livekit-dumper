package file

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
)

// Writer writes dump data to a file
type RTPWriter struct {
	file           *os.File
	roomId         string
	path           string
	startTs        time.Time
	startSessionTs time.Time
	mu             sync.Mutex
	log            logger.Logger
	closed         bool
}

// NewRTPWriter creates a new Writer instance.
func NewRTPWriter(roomId string, sessionId string, fileName string, metadata map[string]string, startTime time.Time, l logger.Logger, cfg *config.Config) (*RTPWriter, error) {
	if cfg.Output.Mode != "rtp" {
		l.Warnw("Output mode is not set to 'rtp'", nil, "room", roomId, "mode", cfg.Output.Mode) // Changed to WARN, added context
		return nil, errors.New("output mode is not set to 'rtp'")
	}

	l.Debugw("Creating RTP writer", "room", roomId, "fileName", fileName, "sessionId", sessionId)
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

	w := &RTPWriter{
		file:           f,
		roomId:         roomId,
		path:           fullPath,
		startTs:        time.Now(),
		startSessionTs: startTime,
		log:            l,
	}

	if err := w.writeInitialMetadata(metadata); err != nil {
		if e := f.Close(); e != nil {
			l.Errorw("Failed to close file after metadata write failure", e, "path", fullPath, "room", roomId)
		}
		return nil, err
	}

	l.Infow("RTP writer initialized", "path", fullPath, "room", roomId)
	return w, nil
}

// writeInitialMetadata writes startup metadata
func (w *RTPWriter) writeInitialMetadata(metadata map[string]string) error {
	w.log.Debugw("Writing initial metadata", "room", w.roomId, "path", w.path)
	absStartTsMs := w.startTs.UnixMilli()

	// Write absolute start timestamp packet
	absStartData := map[string]string{
		"abs_start_ts_ms": fmt.Sprintf("%d", absStartTsMs),
	}
	if err := w.writeJSONPacket(PacketTypeAbsStartTs, absStartData); err != nil {
		w.log.Errorw("Failed to write absolute start timestamp", err, "room", w.roomId, "path", w.path)
		return err
	}

	// Calculate track start time relative to session start
	sessionStartMs := w.startSessionTs.UnixMilli()

	// Write metadata parameters packet with "LIVEKIT" and "STARTTS"
	metaParams := map[string]string{
		"LIVEKIT":        "RTCDumper Recording",
		"STARTTS":        fmt.Sprintf("%d", absStartTsMs),
		"sessionStartMs": fmt.Sprintf("%d", sessionStartMs),
	}
	for k, v := range metadata {
		metaParams[k] = v
	}
	if err := w.writeJSONPacket(PacketTypeMetaParams, metaParams); err != nil {
		w.log.Errorw("Failed to write metadata parameters", err, "room", w.roomId, "path", w.path)
		return err
	}
	w.log.Debugw("Initial metadata written", "room", w.roomId, "path", w.path)
	return nil
}

// WriteSDP writes an SDP packet
func (w *RTPWriter) WriteSDP(sdp string) error {
	w.log.Debugw("Writing SDP packet", "room", w.roomId, "path", w.path)
	err := w.WritePacket(PacketTypeSdpString, DirectionIn, []byte(sdp), w.CurrentTimestampUs())
	if err == nil {
		w.log.Debugw("SDP packet written", "room", w.roomId, "path", w.path)
	}
	return err
}

// DumpRTP writes RTP data
func (w *RTPWriter) WriteRTP(packet *rtp.Packet) error {
	// w.log.Debugw("Writing RTP packet", "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
	raw, err := packet.Marshal()
	if err != nil {
		w.log.Errorw("Failed to marshal RTP packet", err, "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
		return err
	}
	err = w.WritePacket(PacketTypeRtpRtcp, DirectionIn, raw, w.CurrentTimestampUs())
	if err == nil {
		// w.log.Debugw("RTP packet written", "ssrc", packet.SSRC, "room", w.roomId, "path", w.path)
		return nil
	}
	return err
}

// DumpRTCP writes RTCP data
func (w *RTPWriter) WriteRTCP(packet rtcp.Packet) error {
	// w.log.Debugw("Writing RTCP packet", "room", w.roomId, "path", w.path)
	raw, err := packet.Marshal()
	if err != nil {
		w.log.Errorw("Failed to marshal RTCP packet", err, "type", fmt.Sprintf("%T", packet), "room", w.roomId, "path", w.path)
		return err
	}
	err = w.WritePacket(PacketTypeRtpRtcp, DirectionIn, raw, w.CurrentTimestampUs())
	if err == nil {
		// w.log.Debugw("RTCP packet written", "type", fmt.Sprintf("%T", packet), "room", w.roomId, "path", w.path)
		return nil
	}
	return err
}

// WritePacket writes a structured packet with header
func (w *RTPWriter) WritePacket(packetType, direction uint32, payload []byte, timestampUs uint64) error {
	header := w.createHeader(packetType, direction, uint32(len(payload)), timestampUs)

	w.mu.Lock()
	defer w.mu.Unlock()

	if err := binary.Write(w.file, binary.LittleEndian, header); err != nil {
		w.log.Errorw("Failed to write packet header", err, "type", packetType, "room", w.roomId, "path", w.path)
		return err
	}

	_, err := w.file.Write(payload)
	if err != nil {
		w.log.Errorw("Failed to write packet payload", err, "type", packetType, "room", w.roomId, "path", w.path)
	}
	return err
}

// CloseWithEOF writes EOF and closes the file
func (w *RTPWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		w.log.Debugw("RTP writer already closed", "room", w.roomId, "path", w.path)
		return nil
	}

	w.log.Debugw("Closing RTP writer", "room", w.roomId, "path", w.path)
	header := w.createHeader(PacketTypeEof, DirectionIn, 0, w.CurrentTimestampUs())
	if err := binary.Write(w.file, binary.LittleEndian, header); err != nil {
		w.log.Errorw("Failed to write EOF header", err, "room", w.roomId, "path", w.path)
		if w.file != nil {
			if err := w.file.Close(); err != nil {
				w.log.Errorw("Failed to close file", err, "path", w.path, "room", w.roomId)
			}
			w.file = nil
		}
		return err
	}

	if w.file != nil {
		if err := w.file.Close(); err != nil {
			w.log.Errorw("Failed to close file", err, "path", w.path, "room", w.roomId)
		}
		w.file = nil
	}
	w.closed = true
	w.log.Infow("File closed successfully", "path", w.path, "room", w.roomId)
	return nil
}

// CurrentTimestampUs returns microseconds since creation
func (w *RTPWriter) CurrentTimestampUs() uint64 {
	return uint64(time.Since(w.startTs).Microseconds())
}

// writeJSONPacket writes a JSON map as a structured packet
func (w *RTPWriter) writeJSONPacket(packetType uint32, dataMap map[string]string) error {
	w.log.Debugw("Writing JSON packet", "type", packetType, "room", w.roomId, "path", w.path)
	payload, err := json.Marshal(dataMap)
	if err != nil {
		w.log.Errorw("Failed to marshal JSON packet", err, "type", packetType, "room", w.roomId, "path", w.path)
		return err
	}
	return w.WritePacket(packetType, DirectionIn, payload, w.CurrentTimestampUs())
}

// createHeader constructs a FileDumpHeader
func (w *RTPWriter) createHeader(packetType, direction, payloadLength uint32, timestampUs uint64) RTCDumpHeader {
	return RTCDumpHeader{
		Version:       0,
		PayloadLength: payloadLength,
		TimeStampUs:   timestampUs,
		Type:          packetType,
		Direction:     direction,
	}
}
