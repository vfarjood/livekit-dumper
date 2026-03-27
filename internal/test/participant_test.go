package test

import (
	"testing"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

// Test_NewParticipant_Success
func Test_NewParticipant_Success(t *testing.T) {
	identity := "test-participant"
	sessionStart := time.Now()
	cfg := &config.Config{}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	log := logger.GetLogger()

	p := room.NewParticipant(identity, sessionStart, log)
	assert.NotNil(t, p)

	// Can't access unexported fields directly; use behavior to verify
	assert.Equal(t, 0, p.NumTracks(), "Expected empty tracks map")
}

// Test_Participant_OnRTCP_Matching_SenderReport
func Test_Participant_OnRTCP_Matching_SenderReport(t *testing.T) {
	p := room.NewParticipant("test-participant", time.Now(), logger.GetLogger())
	track1 := new(mockTrackReceiver)
	track2 := new(mockTrackReceiver)

	track1.On("ID").Return("track1")
	track1.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track1.On("SSRC").Return(uint32(12345))
	track1.On("OnReceivedRTCP", mock.Anything).Return(nil)

	track2.On("ID").Return("track2")
	track2.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track2.On("SSRC").Return(uint32(67890))

	p.AddTrack(track1)
	p.AddTrack(track2)

	sr := &rtcp.SenderReport{SSRC: 12345}
	p.OnRTCP(sr)

	track1.AssertCalled(t, "OnReceivedRTCP", sr)
	track2.AssertNotCalled(t, "OnReceivedRTCP", sr)
}

// Test_Participant_OnRTCP_Should_Not_Receive_ReceiverReport
func Test_Participant_OnRTCP_Should_Not_Receive_ReceiverReport(t *testing.T) {
	p := room.NewParticipant("test-participant", time.Now(), logger.GetLogger())
	track := new(mockTrackReceiver)

	track.On("ID").Return("track1")
	track.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track.On("SSRC").Return(uint32(12345))

	p.AddTrack(track)

	rr := &rtcp.ReceiverReport{SSRC: 12345}
	p.OnRTCP(rr)

	track.AssertNotCalled(t, "OnReceivedRTCP", rr)
}

// Test_Participant_OnRTCP_Should_Not_Receive_SR_For_Non_Matching_SSRC
func Test_Participant_OnRTCP_Should_Not_Receive_SR_For_Non_Matching_SSRC(t *testing.T) {
	p := room.NewParticipant("test-participant", time.Now(), logger.GetLogger())
	track := new(mockTrackReceiver)

	track.On("ID").Return("track1")
	track.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track.On("SSRC").Return(uint32(12345))

	p.AddTrack(track)

	sr := &rtcp.SenderReport{SSRC: 99999}
	p.OnRTCP(sr)

	track.AssertNotCalled(t, "OnReceivedRTCP", sr)
}

// Test_Participant_OnRTCP_NoTracks_Should_Not_Panic
func Test_Participant_OnRTCP_NoTracks_Should_Not_Panic(t *testing.T) {
	p := room.NewParticipant("test-participant", time.Now(), logger.GetLogger())
	sr := &rtcp.SenderReport{SSRC: 12345}

	// Should not panic
	assert.NotPanics(t, func() {
		p.OnRTCP(sr)
	})
}

// Test_Participant_Add_Track_With_Duplicate_ID_Should_Overwrite
func Test_Participant_Add_Track_With_Duplicate_ID_Should_Overwrite(t *testing.T) {
	p := room.NewParticipant("test-participant", time.Now(), logger.GetLogger())
	track1 := new(mockTrackReceiver)
	track2 := new(mockTrackReceiver)

	track1.On("ID").Return("track1")
	track1.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track1.On("SSRC").Return(uint32(12345))

	track2.On("ID").Return("track1") // Same ID as track1
	track2.On("Kind").Return(webrtc.RTPCodecTypeAudio)
	track2.On("SSRC").Return(uint32(67890))

	p.AddTrack(track1)
	p.AddTrack(track2)

	assert.Equal(t, 1, p.NumTracks(), "Expected 1 track after overwrite")

	// Verify track2 overwrote track1 by checking SSRC via behavior
	sr := &rtcp.SenderReport{SSRC: 67890}
	track2.On("OnReceivedRTCP", sr).Return(nil)
	p.OnRTCP(sr)
	track2.AssertCalled(t, "OnReceivedRTCP", sr)
}
