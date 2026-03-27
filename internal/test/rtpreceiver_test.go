package test

import (
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/rtc"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
)

// Test_NewRTPReceiver_For_Audio_Track_Success
func Test_NewRTPReceiver_For_Audio_Track_Success(t *testing.T) {
	writer := new(mockFileWriter)
	track := new(mockTrackRemote)
	rp := new(mockRemoteParticipant)
	cfg := &config.Config{}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	log := logger.GetLogger()

	track.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track.On("Codec").Return(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "audio/opus", ClockRate: 48000},
		PayloadType:        111,
	})
	track.On("SSRC").Return(webrtc.SSRC(12345))
	track.On("ID").Return("audio-track")

	processor, err := rtc.NewRTPReceiver(writer, track, rp, log, "rtp")
	assert.NoError(t, err)
	assert.NotNil(t, processor)

	// Can't access unexported fields directly; rely on behavior instead
	// Test behavior by sending an RTP packet and verifying writer interaction
	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	writer.On("WriteRTP", pkt).Return(nil)
	err = processor.OnRTP(pkt)
	assert.NoError(t, err)
	writer.AssertCalled(t, "WriteRTP", pkt)
}

// Test_NewRTPReceiver_For_Video_Track_Success
func Test_NewRTPReceiver_For_Video_Track_Success(t *testing.T) {
	writer := new(mockFileWriter)
	track := new(mockTrackRemote)
	rp := new(mockRemoteParticipant)
	log := logger.GetLogger()

	track.On("Kind").Return(webrtc.RTPCodecTypeVideo)
	track.On("Codec").Return(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "video/vp8", ClockRate: 90000},
		PayloadType:        96,
	})
	track.On("SSRC").Return(webrtc.SSRC(12345))
	track.On("ID").Return("video-track")
	rp.On("WritePLI", webrtc.SSRC(12345)).Return()

	processor, err := rtc.NewRTPReceiver(writer, track, rp, log, "rtp")
	assert.NoError(t, err)
	assert.NotNil(t, processor)

	// Verify video-specific behavior (e.g., PLI handling)
	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	writer.On("WriteRTP", pkt).Return(nil)
	err = processor.OnRTP(pkt)
	assert.NoError(t, err)
}

// Test_NewRTPReceiver_For_Unsupported_Codec_Fail
func Test_NewRTPReceiver_For_Unsupported_Codec_Fail(t *testing.T) {
	writer := new(mockFileWriter)
	track := new(mockTrackRemote)
	rp := new(mockRemoteParticipant)
	log := logger.GetLogger()

	track.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track.On("Codec").Return(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "audio/unknown", ClockRate: 48000},
		PayloadType:        0,
	})

	processor, err := rtc.NewRTPReceiver(writer, track, rp, log, "rtp")
	assert.Error(t, err)
	assert.Nil(t, processor)
	assert.Equal(t, "unsupported codec: audio/unknown", err.Error())
}

// Test_Receiving_Valid_Audio_RTP_Packet_Success
func Test_Receiving_Valid_Audio_RTP_Packet_Success(t *testing.T) {
	writer := new(mockFileWriter)
	track := new(mockTrackRemote)
	rp := new(mockRemoteParticipant)
	log := logger.GetLogger()

	track.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track.On("Codec").Return(webrtc.RTPCodecParameters{
		RTPCodecCapability: webrtc.RTPCodecCapability{MimeType: "audio/opus", ClockRate: 48000},
		PayloadType:        111,
	})
	track.On("SSRC").Return(webrtc.SSRC(12345))
	track.On("ID").Return("audio-track")

	processor, err := rtc.NewRTPReceiver(writer, track, rp, log, "rtp")
	assert.NoError(t, err)

	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	writer.On("WriteRTP", pkt).Return(nil)

	err = processor.OnRTP(pkt)
	assert.NoError(t, err)

	writer.AssertCalled(t, "WriteRTP", pkt)
	// Can't check processor.ssrc directly; rely on behavior
}
