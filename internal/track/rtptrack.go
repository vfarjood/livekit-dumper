package track

import (
	"context"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// Track represents a single media track (audio or video) in the room.
type RTPTrackReceiver struct {
	*TrackReceiver
	sdp *rtc.SDPGenerator
}

// NewRTPTrackReceiver initializes a new track instance with the given configuration.
func NewRTPTrackReceiver(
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
) (*RTPTrackReceiver, error) {
	log.Debugw("Creating RTP track receiver", "trackID", track.ID(), "room", roomId, "sessionId", sessionId)

	wr, err := file.NewRTPWriter(roomId, sessionId, fileName, metadata, sessionStart, log, cfg)
	if err != nil {
		log.Errorw("Failed to create RTP writer", err, "trackID", track.ID(), "room", roomId)
		return nil, err
	}

	r, e := rtc.NewRTPReceiver(wr, track, rp, log, cfg.Output.Mode)
	if e != nil {
		log.Errorw("Failed to create RTP receiver", e, "trackID", track.ID(), "room", roomId)
		return nil, e
	}

	ctx, cancel := context.WithCancel(context.Background())
	base := &TrackReceiver{
		id:        track.ID(),
		kind:      track.Kind(),
		track:     track,
		writer:    wr,
		rtpReader: r,
		log:       log,
		ctx:       ctx,
		cancel:    cancel,
	}

	sdpGen := rtc.NewSDPGenerator(log)
	t := &RTPTrackReceiver{
		TrackReceiver: base,
		sdp:           sdpGen,
	}

	if err := t.handleSDP(pc); err != nil {
		log.Warnw("Failed to write SDP", err, "trackID", track.ID(), "room", roomId)
	}

	t.Start()
	log.Debugw("RTP track receiver started", "trackID", track.ID(), "room", roomId, "ssrc", track.SSRC())
	return t, nil
}

// OnReceivedRTCP marshals and writes an RTCP packet (e.g., sender report) to the dump file.
func (t *RTPTrackReceiver) OnReceivedRTCP(packet rtcp.Packet) error {
	// t.log.Debugw("Processing RTCP packet", "trackID", t.ID(), "ssrc", t.SSRC())
	if sr, ok := packet.(*rtcp.SenderReport); ok {
		if err := t.writer.WriteRTCP(sr); err != nil {
			t.log.Errorw("Failed to write RTCP", err, "trackID", t.ID(), "ssrc", t.SSRC())
			return err
		}
		// t.log.Debugw("RTCP packet written", "trackID", t.ID(), "ssrc", t.SSRC())
	}
	return nil
}

// handleSDP writes the SDP metadata to the dump file if available.
func (t *RTPTrackReceiver) handleSDP(pc *webrtc.PeerConnection) error {
	const maxWait = 1 * time.Second
	const interval = 100 * time.Millisecond

	t.log.Debugw("Attempting to write SDP", "trackID", t.ID())
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		if desc := pc.RemoteDescription(); desc != nil {
			err := t.writer.WriteSDP(desc.SDP)
			if err == nil {
				t.log.Debugw("SDP written from remote description", "trackID", t.ID())
			}
			return err
		}
		time.Sleep(interval)
	}

	err := t.writer.WriteSDP(t.sdp.GenerateSDP())
	if err == nil {
		t.log.Debugw("SDP written from generated fallback", "trackID", t.ID())
	}
	return err
}
