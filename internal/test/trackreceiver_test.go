package test

import (
	"testing"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/track"
	"github.com/stretchr/testify/assert"
)

func Test_NewTrackReceiver_Invalid_Input_Fail(t *testing.T) {
	cfg := &config.Config{}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")

	log := logger.GetLogger()
	now := time.Now()

	tr, err := track.NewTrack(nil, nil, nil, "test-room", "test-room", "test-file", nil, now, log, cfg)
	assert.Error(t, err)
	assert.Nil(t, tr)
}
