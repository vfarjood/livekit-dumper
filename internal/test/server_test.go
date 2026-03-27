package test

import (
	"net/http"
	"testing"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/server"
	"github.com/stretchr/testify/assert"
)

func Test_NewServer_With_Valid_Config(t *testing.T) {
	cfg := &config.Config{
		HTTP: config.HTTPConfig{
			Address: "localhost",
			Port:    8080,
		},
		LiveKit: config.LiveKitConfig{
			Enable:   true,
			Identity: "test-livekit-identity",
		},
	}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")

	l := logger.GetLogger()

	s, err := server.NewServer(cfg, l)

	assert.NoError(t, err)
	assert.NotNil(t, s)
}

func Test_NewServer_With_Invalid_Config_NoIdentity_Should_Fail(t *testing.T) {
	cfg := &config.Config{
		HTTP: config.HTTPConfig{
			Address: "localhost",
			Port:    8080,
		},
		LiveKit: config.LiveKitConfig{
			Enable: true,
		},
	}
	l := logger.GetLogger()

	s, err := server.NewServer(cfg, l)

	assert.Error(t, err)
	assert.Nil(t, s)
	assert.Contains(t, err.Error(), "livekit identity cannot be empty")
}

func Test_NewServer_With_Invalid_Config_MissingHTTP_Should_Fail(t *testing.T) {
	cfg := &config.Config{}
	l := logger.GetLogger()

	s, err := server.NewServer(cfg, l)

	assert.Error(t, err)
	assert.Nil(t, s)
}

func Test_Server_Start_And_Stop(t *testing.T) {
	// Arrange
	cfg := &config.Config{
		HTTP: config.HTTPConfig{
			Address: "localhost",
			Port:    3008, // Use 0 to pick a random available port
		},
		LiveKit: config.LiveKitConfig{
			Enable:   true,
			Identity: "test",
			// Add other required fields if necessary
		},
	}
	s, err := server.NewServer(cfg, logger.GetLogger())
	assert.NoError(t, err)
	assert.NotNil(t, s)

	done := make(chan error, 1)
	go func() {
		done <- s.Start()
	}()
	time.Sleep(100 * time.Millisecond)

	err = s.Stop()
	assert.NoError(t, err)

	select {
	case err := <-done:
		if err != nil && err != http.ErrServerClosed {
			t.Errorf("unexpected error: %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Error("server did not stop in time")
	}
}

func Test_Server_Start_With_Error(t *testing.T) {
	cfg := &config.Config{
		HTTP: config.HTTPConfig{
			Address: "invalid_host",
			Port:    8080,
		},
		LiveKit: config.LiveKitConfig{
			Enable:   true,
			Identity: "test-livekit-identity",
		},
	}
	l := logger.GetLogger()
	s, err := server.NewServer(cfg, l)
	assert.NoError(t, err)
	assert.NotNil(t, s)

	done := make(chan error, 1)
	go func() {
		done <- s.Start()
	}()
	time.Sleep(100 * time.Millisecond)
	err = s.Stop()
	assert.NoError(t, err)

	err = <-done
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid_host")
}
