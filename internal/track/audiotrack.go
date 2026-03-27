package track

import (
	"fmt"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/rtc"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// AudioTrackReceiver represents a single audio track in the room.
type AudioTrackReceiver struct {
	*TrackReceiver
}

// NewTrack initializes a new track instance with the given configuration.
func NewAudioTrackReceiver(
	track *webrtc.TrackRemote,
	rp *lksdk.RemoteParticipant,
	roomId string,
	sessionId string,
	fileName string,
	metadata map[string]string,
	sessionStart time.Time,
	log logger.Logger,
	cfg *config.Config,
) (*AudioTrackReceiver, error) {
	// Add codec to metadata for MediaWriter
	updateMetadata(track, metadata)

	wr, err := file.NewAudioWriter(roomId, sessionId, fileName, metadata, log, cfg)
	if err != nil {
		log.Errorw("Failed to create audio writer", err)
		return nil, err
	}

	r, e := rtc.NewRTPReceiver(wr, track, rp, log, cfg.Output.Mode)
	if e != nil {
		log.Errorw("Failed to create RTPReceiver", e)
		return nil, e
	}

	// Initialize the base TrackDumper
	base := &TrackReceiver{
		id:        track.ID(),
		kind:      track.Kind(),
		track:     track,
		writer:    wr,
		rtpReader: r,
		log:       log,
	}

	t := &AudioTrackReceiver{
		TrackReceiver: base,
	}

	t.Start()
	return t, nil
}

func updateMetadata(track *webrtc.TrackRemote, metadata map[string]string) {
	if track.Codec().MimeType == "audio/opus" {
		metadata["codec"] = track.Codec().MimeType
		metadata["channels"] = fmt.Sprintf("%d", track.Codec().Channels)
		metadata["clockRate"] = fmt.Sprintf("%d", track.Codec().ClockRate)
	}
}

func (a *AudioTrackReceiver) OnReceivedRTCP(packet rtcp.Packet) error {
	return nil
}
