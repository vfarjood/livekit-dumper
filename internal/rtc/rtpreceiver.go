package rtc

import (
	"errors"
	"strings"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/livekit/server-sdk-go/pkg/samplebuilder"
	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
)

type RTPReader interface {
	OnRTP(pkt *rtp.Packet) error
	Close()
}

// TrackRemoteInterface defines the methods needed from webrtc.TrackRemote
type TrackRemoteInterface interface {
	ID() string
	Kind() webrtc.RTPCodecType
	Codec() webrtc.RTPCodecParameters
	SSRC() webrtc.SSRC
}

// RemoteParticipantInterface defines the methods needed from the remote participant.
type RemoteParticipantInterface interface {
	WritePLI(ssrc webrtc.SSRC)
}

// RTPReceiver processes and dumps RTP packets for a track.
type RTPReceiver struct {
	ssrc               webrtc.SSRC
	writer             file.Writer
	track              TrackRemoteInterface
	buffer             *samplebuilder.SampleBuilder
	log                logger.Logger
	firstPacketWritten chan struct{}
	closeOnce          sync.Once
}

// NewRTPReceiver creates a new RTP receiver instance.
func NewRTPReceiver(wr file.Writer, track TrackRemoteInterface, rp RemoteParticipantInterface, log logger.Logger, mode string) (*RTPReceiver, error) {
	const (
		maxVideoLate = 1000
		maxAudioLate = 200
	)

	var maxLate uint16
	if track.Kind() == webrtc.RTPCodecTypeVideo {
		maxLate = maxVideoLate
	} else {
		maxLate = maxAudioLate
	}

	var depacketizer rtp.Depacketizer
	switch strings.ToLower(track.Codec().MimeType) {
	case "video/vp8":
		depacketizer = &codecs.VP8Packet{}
	case "video/vp9":
		depacketizer = &codecs.VP9Packet{}
	case "video/av1":
		depacketizer = &AV1Packet{}
	case "video/h264":
		depacketizer = &codecs.H264Packet{}
	case "audio/opus":
		depacketizer = &codecs.OpusPacket{}
	default:
		log.Errorw("Unsupported codec", nil, "codec", track.Codec().MimeType)
		return nil, errors.New("unsupported codec: " + track.Codec().MimeType)
	}

	sb := samplebuilder.New(maxLate, depacketizer, track.Codec().ClockRate)

	// For video tracks, configure a handler to reactively request a keyframe on packet loss.
	if track.Kind() == webrtc.RTPCodecTypeVideo {
		samplebuilder.WithPacketDroppedHandler(func() {
			log.Infow("Packet loss detected, sending PLI to request keyframe.", "trackID", track.ID())
			rp.WritePLI(track.SSRC())
		})
	}

	r := &RTPReceiver{
		writer:             wr,
		track:              track,
		buffer:             sb,
		log:                log,
		ssrc:               track.SSRC(),
		firstPacketWritten: make(chan struct{}),
	}

	// For video, we start a loop that repeatedly sends a PLI request.
	// This loop will only stop once the OnRTP method signals that it has
	// successfully received and processed the first packet. This solves the
	// race condition where delta frames could be written before the keyframe arrives.
	if track.Kind() == webrtc.RTPCodecTypeVideo {
		go func() {
			ticker := time.NewTicker(200 * time.Millisecond)
			defer ticker.Stop()

			for {
				select {
				case <-r.firstPacketWritten:
					log.Infow("First packet received, stopping periodic PLI requests.", "trackID", track.ID())
					return
				case <-ticker.C:
					log.Infow("Proactively requesting keyframe...", "trackID", track.ID(), "ssrc", r.ssrc)
					rp.WritePLI(r.ssrc)
				}
			}
		}()
	}

	log.Infow("RTP Receiver created", "trackID", track.ID(), "codec", track.Codec().MimeType)
	return r, nil
}

// OnRTP handles an incoming RTP packet.
func (r *RTPReceiver) OnRTP(pkt *rtp.Packet) error {
	r.buffer.Push(pkt)

	// Use a loop with buffer.Pop() to process packets one by one.
	for {
		packets := r.buffer.PopPackets()
		if packets == nil {
			// No more complete packets in the buffer for now.
			return nil
		}

		// Signal that we've received and are about to write the first packet.
		// This will stop the keyframe request loop.
		r.closeOnce.Do(func() {
			close(r.firstPacketWritten)
		})

		for _, pkt := range packets {
			if err := r.writeRTP(pkt); err != nil {
				r.log.Errorw("Failed to process RTP packet", err, "seqno", pkt.SequenceNumber, "trackID", r.track.ID())
			}
		}
	}
}

// writeRTP handles the actual writing of the packet to the dump file.
func (r *RTPReceiver) writeRTP(pkt *rtp.Packet) error {
	if r.writer == nil {
		return errors.New("writer is nil")
	}

	if err := r.writer.WriteRTP(pkt); err != nil {
		r.log.Errorw("Failed to write RTP", err, "ssrc", r.ssrc)
		return err
	}
	return nil
}

// Close cleans up resources.
func (r *RTPReceiver) Close() {
	r.log.Infow("Closing RTP Receiver", "trackID", r.track.ID())
	r.writer = nil
}
