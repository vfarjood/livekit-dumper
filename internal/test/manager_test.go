package test

import (
	"net/http"
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/handler"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
	"github.com/stretchr/testify/assert"
)

// Helper to create a test request
func newTestRequest(method, url string) *http.Request {
	req, _ := http.NewRequest(method, url, nil)
	return req
}

// Test_NewLiveKitRoomManager_Success
func Test_NewLiveKitRoomManager_Success(t *testing.T) {
	cfg := &config.Config{}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)
	assert.NotNil(t, rm, "NewLiveKitRoomManager returned nil")
	assert.NotNil(t, rm.GetActiveRooms(), "Active rooms map should be initialized")
}

// Test_HandleStartRequest_Missing_RoomName
func Test_HandleStartRequest_Missing_RoomName(t *testing.T) {
	cfg := &config.Config{}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)

	w := &MockResponseWriter{}
	r := newTestRequest("GET", "/start")

	h := handler.NewHTTPHandler(cfg, rm, log)
	h.StartRequest(w, r)

	assert.Equal(t, http.StatusBadRequest, w.statusCode, "Expected status 400")
	assert.Equal(t, "Invalid start request: missing roomName parameter\n", w.body, "Expected error message")
}

// Test_HandleStopRequest_With_Valid_Input
func Test_HandleStopRequest_With_Valid_Input(t *testing.T) {
	cfg := &config.Config{
		APIKey:    "test-key",
		APISecret: "test-secret",
		Identity:  "test-identity",
	}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)

	// Pre-populate with a connected mock room
	mock := &MockRoom{
		sessionID:   "session1",
		isConnected: true,
	}

	rm.GetActiveRooms()["room1"] = mock // Ensure it’s in activeRooms

	w := &MockResponseWriter{}
	r := newTestRequest("GET", "/stop?roomName=room1")

	h := handler.NewHTTPHandler(cfg, rm, log)
	h.StopRequest(w, r)

	err := rm.DisconnectRoom("room1")
	assert.NoError(t, err, "DisconnectRoom should succeed even if room is already disconnected")
	assert.False(t, rm.HasActiveRoom("room1"), "Room should no longer be active")
}

// Test_HandleStopRequest_Missing_RoomName
func Test_HandleStopRequest_Missing_RoomName(t *testing.T) {
	cfg := &config.Config{}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)

	w := &MockResponseWriter{}
	r := newTestRequest("GET", "/stop")

	h := handler.NewHTTPHandler(cfg, rm, log)
	h.StopRequest(w, r)

	assert.Equal(t, http.StatusBadRequest, w.statusCode, "Expected status 400")
	assert.Equal(t, "Invalid stop request: missing roomName parameter\n", w.body, "Expected error message")
}

// Test_GenerateToken_With_Valid_Config_Success
func Test_GenerateToken_With_Valid_Config_Success(t *testing.T) {
	cfg := &config.Config{
		APIKey:    "test-key",
		APISecret: "test-secret",
		Identity:  "test-identity",
	}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)

	token, err := rm.GenerateToken("room1", "test-identity")
	assert.NoError(t, err, "GenerateToken failed")
	assert.NotEmpty(t, token, "Expected non-empty token")
}

// Test_Disconnect_From_All_Room
func Test_Disconnect_From_All_Room(t *testing.T) {
	cfg := &config.Config{
		APIKey:    "test-key",
		APISecret: "test-secret",
		Identity:  "test-identity",
		// URL:       "ws://localhost:7880", // Required for LiveKit connection
	}
	log := logger.GetLogger()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	rm := room.NewLiveKitRoomManager(cfg, log)

	// Add mock rooms and connect them
	mock1 := &MockRoom{sessionID: "session1", isConnected: true}
	mock2 := &MockRoom{sessionID: "session2", isConnected: true}

	rm.GetActiveRooms()["room1"] = mock1
	rm.GetActiveRooms()["room2"] = mock2

	err := rm.DisconnectFromAllRoom()
	assert.NoError(t, err, "DisconnectFromAllRoom should succeed")
	assert.Equal(t, 0, len(rm.GetActiveRooms()), "All rooms should be disconnected")
	err1 := rm.DisconnectRoom("room1")
	assert.NoError(t, err1, "DisconnectRoom should return nil for non-existent room1")
	err2 := rm.DisconnectRoom("room2")
	assert.NoError(t, err2, "DisconnectRoom should return nil for non-existent room2")
}
