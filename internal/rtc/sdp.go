package rtc

import (
	"fmt"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
)

// SDPGenerator creates an SDP for audio and video.
type SDPGenerator struct {
	audioSDP string
	videoSDP string
	log      logger.Logger
}

// NewSDPGenerator initializes the generator with default SDP values.
func NewSDPGenerator(log logger.Logger) *SDPGenerator {
	// For a subscriber-only endpoint, we use "sendonly" and a minimal set of payloads/extensions.
	s := &SDPGenerator{
		audioSDP: "m=audio 9 UDP/TLS/RTP/SAVPF 111 63\r\n" +
			"c=IN IP4 0.0.0.0\r\n" +
			"a=rtpmap:111 opus/48000/2\r\n" +
			"a=fmtp:111 minptime=10;useinbandfec=1\r\n" +
			"a=rtpmap:63 red/48000/2\r\n" +
			"a=fmtp:63 111/111\r\n" +
			"a=sendonly\r\n",

		videoSDP: "m=video 9 UDP/TLS/RTP/SAVPF 96 97\r\n" + // VP8 and RTX
			"c=IN IP4 0.0.0.0\r\n" +
			"a=rtpmap:96 VP8/90000\r\n" +
			"a=fmtp:96 max-fr=30;max-fs=3600\r\n" +
			"a=rtpmap:97 rtx/90000\r\n" +
			"a=fmtp:97 apt=96\r\n" +
			// Include at least the absolute send time extension, which may be used for synchronization.
			"a=extmap:2 http://www.webrtc.org/experiments/rtp-hdrext/abs-send-time\r\n" +
			"a=sendonly\r\n",
		log: log,
	}
	s.log.Debugw("Initialized SDPGenerator with default audio and video SDP")
	return s
}

// GenerateSDP creates a full SDP containing both audio and video.
// If no remote SDP is available, this combined SDP is used.
func (s *SDPGenerator) GenerateSDP() string {
	sessionID := time.Now().Unix()
	s.log.Infow("Generating SDP", "sessionID", sessionID)

	// Here we use a unified BUNDLE group for audio and video (mids 0 and 1)
	return fmt.Sprintf(
		"v=0\r\n"+
			"o=- %d 2 IN IP4 127.0.0.1\r\n"+
			"s=Unified Dump\r\n"+
			"t=0 0\r\n"+
			"a=group:BUNDLE 0 1\r\n"+
			"a=msid-semantic: WMS *\r\n"+
			"%s"+
			"%s",
		sessionID, s.audioSDP, s.videoSDP,
	)
}
