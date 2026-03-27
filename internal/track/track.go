package track

import (
	"context"
	"errors"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

type Track interface {
	ID() string
	Kind() webrtc.RTPCodecType
	SSRC() uint32
	Stop() error
	OnReadRTP()
	OnReceivedRTCP(packet rtcp.Packet) error
}

// NewTrack initializes a new track receiver based on the given configuration.
func NewTrack(
	pc *webrtc.PeerConnection,
	track *webrtc.TrackRemote,
	rp *lksdk.RemoteParticipant,
	roomId string,
	sessionId string,
	fileName string,
	metadata map[string]string,
	sessionStart time.Time,
	log logger.Logger,
	cfg *config.Config,
) (Track, error) {
	// Validate required inputs
	if err := validateInputs(pc, track); err != nil {
		log.Warnw("Invalid track inputs", err, "room", roomId)
		return nil, err
	}

	log.Debugw("Creating new track", "trackID", track.ID(), "mode", cfg.Output.Mode, "codec", track.Codec().MimeType)
	// Determine the appropriate track receiver based on mode and codec
	switch {
	case cfg.Output.Mode == "rtp":
		return NewRTPTrackReceiver(pc, track, rp, roomId, sessionId, fileName, metadata, sessionStart, log, cfg)
	case cfg.Output.Mode == "audio" && track.Codec().MimeType == "audio/opus":
		return NewAudioTrackReceiver(track, rp, roomId, sessionId, fileName, metadata, sessionStart, log, cfg)
		// case cfg.Output.Mode == "video" && track.Codec().MimeType == "video/VP8":
		// 	return NewVideoTrackReceiver(track, rp, roomId, fileName, metadata, sessionStart, log, cfg)
		// default:
		// 	// log.Infow("unsupported mode '%s' or codec '%s'", cfg.Output.Mode, track.Codec().MimeType)
		// 	return nil, nil
	}
	log.Infow("Track not created due to unsupported mode or codec", "mode", cfg.Output.Mode, "codec", track.Codec().MimeType)
	return nil, nil
}

// validateInputs checks for nil values in required parameters.
func validateInputs(pc *webrtc.PeerConnection, track *webrtc.TrackRemote) error {
	switch {
	case track == nil:
		return errors.New("track cannot be nil")
	case pc == nil:
		return errors.New("peer connection cannot be nil")
	default:
		return nil
	}
}

type TrackReceiver struct {
	id        string
	kind      webrtc.RTPCodecType
	track     *webrtc.TrackRemote
	writer    file.Writer
	rtpReader rtc.RTPReader
	closeWg   sync.WaitGroup
	log       logger.Logger
	errChan   chan error
	ctx       context.Context
	cancel    context.CancelFunc
}

func (t *TrackReceiver) Start() {
	if t.errChan == nil {
		t.errChan = make(chan error, 1)
	}
	t.log.Debugw("Starting track receiver", "trackID", t.ID())
	t.closeWg.Add(1)
	go t.OnReadRTP()
	go func() {
		t.closeWg.Wait()
		if err := t.Stop(); err != nil {
			t.log.Errorw("Failed to stop track", err, "trackID", t.ID())
		}
	}()
}

func (t *TrackReceiver) Stop() error {
	t.log.Debugw("Stopping track receiver", "trackID", t.ID())
	t.cancel() // Signal OnReadRTP to exit

	// Ensure errChan is closed
	if t.errChan != nil {
		close(t.errChan)
		t.errChan = nil
	}

	// Ensure writer is closed
	if t.writer != nil {
		if err := t.writer.Close(); err != nil {
			t.log.Errorw("Failed to close writer", err, "trackID", t.ID())
			return err
		}
		t.writer = nil
	}

	// Ensure rtpReader is closed
	if t.rtpReader != nil {
		t.rtpReader.Close()
		t.rtpReader = nil
	}

	// Clear track reference
	t.track = nil

	t.log.Debugw("Track receiver stopped", "trackID", t.ID())
	return nil
}

func (t *TrackReceiver) OnReadRTP() {
	defer t.closeWg.Done()
	for {
		select {
		case <-t.ctx.Done():
			t.log.Debugw("Track receiver canceled", "trackID", t.ID())
			t.rtpReader.Close()
			t.errChan <- errors.New("track receiver canceled")
			return
		default:
			pkt, _, err := t.track.ReadRTP()
			if err != nil {
				t.log.Debugw("RTP stream ended", "trackID", t.ID(), "error", err)
				t.rtpReader.Close()
				t.errChan <- err
				return
			}
			if err := t.rtpReader.OnRTP(pkt); err != nil {
				t.log.Errorw("Failed to process RTP packet", err, "seqno", pkt.SequenceNumber, "trackID", t.ID())
				t.errChan <- err
				return
			}
		}
	}
}

func (t *TrackReceiver) ID() string {
	return t.id
}

func (t *TrackReceiver) Kind() webrtc.RTPCodecType {
	return t.kind
}

func (t *TrackReceiver) SSRC() uint32 {
	return uint32(t.track.SSRC())
}
