package test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/handler"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/livekit/protocol/webhook"
	"github.com/stretchr/testify/assert"
)

// testHTTPHandler wraps HTTPHandler to allow injecting a mock ReceiveWebhookEvent function.
type testHTTPHandler struct {
	*handler.HTTPHandler
	receiveWebhookEvent func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error)
}

func (t *testHTTPHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		t.Log().Errorw("Invalid method for webhook", fmt.Errorf(r.Method))
		t.WriteResponse(w, http.StatusMethodNotAllowed, fmt.Sprintf("Method not allowed: %v", r.Method))
		return
	}

	event, err := t.receiveWebhookEvent(r, t.AuthProvider())
	if err != nil {
		t.Log().Errorw("Failed to receive webhook", err)
		t.WriteResponse(w, http.StatusBadRequest, "Invalid webhook: "+err.Error())
		return
	}

	roomName := event.Room.Name
	t.Log().Debugw("Webhook event received",
		"event", event.Event,
		"eventID", event.Id,
		"room", roomName,
		"participant", event.Participant.GetIdentity(),
		"track", event.Track.GetSid(),
	)

	// Dispatch to the appropriate handler
	if handler, exists := t.WebhookHandlers()[event.Event]; exists {
		handler(w, event)
	} else {
		t.HandleUnsupportedEvent(w, event)
	}
}

func TestHandleWebhook(t *testing.T) {
	// Setup common test dependencies
	cfg := &config.Config{APIKey: "test-key", APISecret: "test-secret"}
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	log := logger.GetLogger()
	rm := &MockRoomManager{
		rooms:           make(map[string]room.Room),
		generateSession: "generated-session-id",
	}

	// Helper function to create a webhook event
	createWebhookEvent := func(eventType, roomName, sessionID string) *livekit.WebhookEvent {
		return &livekit.WebhookEvent{
			Event: eventType,
			Id:    "event-id",
			Room: &livekit.Room{
				Name:     roomName,
				Sid:      sessionID,
				Metadata: `{"recording": true}`,
			},
			Participant: &livekit.ParticipantInfo{Identity: "participant1"},
			Track:       &livekit.TrackInfo{Sid: "track1"},
		}
	}

	// Test 1: Invalid HTTP Method (non-POST)
	t.Run("InvalidMethod", func(t *testing.T) {
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{HTTPHandler: h}
		req := httptest.NewRequest(http.MethodGet, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusMethodNotAllowed, rr.Code)
		assert.Contains(t, rr.Body.String(), "Method not allowed: GET")
	})

	// Test 2: Invalid Webhook Event (failed to receive)
	t.Run("InvalidWebhook", func(t *testing.T) {
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return nil, errors.New("invalid webhook signature")
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusBadRequest, rr.Code)
		assert.Contains(t, rr.Body.String(), "Invalid webhook: invalid webhook signature")
	})

	// Test 3: Room Started Event
	t.Run("RoomStarted", func(t *testing.T) {
		// Subtest 3.1: Room already exists
		t.Run("RoomExists", func(t *testing.T) {
			rm.rooms["test-room"] = &MockRoom{sessionID: "existing-session-id"}
			event := createWebhookEvent(webhook.EventRoomStarted, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Contains(t, rr.Body.String(), "Room already exists, skipping connection to room=test-room with sessionId=existing-session-id")
			assert.Len(t, rm.rooms, 1, "Room should not be modified")
		})

		// Subtest 3.2: Room does not exist, successful connection
		t.Run("RoomDoesNotExist", func(t *testing.T) {
			rm.rooms = make(map[string]room.Room) // Reset rooms
			event := createWebhookEvent(webhook.EventRoomStarted, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Contains(t, rr.Body.String(), "Started recording for roomId=test-room with sessionId=test-sid")
			assert.Len(t, rm.rooms, 1, "Room should be added")
			assert.Equal(t, "test-sid", rm.rooms["test-room"].SessionID())
		})

		// Subtest 3.3: Room does not exist, connection fails
		t.Run("ConnectFails", func(t *testing.T) {
			rm.rooms = make(map[string]room.Room) // Reset rooms
			rm.connectErr = errors.New("connection failed")
			defer func() { rm.connectErr = nil }() // Reset after test
			event := createWebhookEvent(webhook.EventRoomStarted, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusInternalServerError, rr.Code)
			assert.Contains(t, rr.Body.String(), "Failed to connect to roomId=test-room with sessionId=test-sid: connection failed")
			assert.Len(t, rm.rooms, 0, "Room should not be added")
		})
	})

	// Test 4: Room Finished Event
	t.Run("RoomFinished", func(t *testing.T) {
		// Subtest 4.1: Room does not exist
		t.Run("RoomDoesNotExist", func(t *testing.T) {
			rm.rooms = make(map[string]room.Room) // Reset rooms
			event := createWebhookEvent(webhook.EventRoomFinished, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusNotFound, rr.Code)
			assert.Contains(t, rr.Body.String(), "No active room found for room=test-room")
			assert.Len(t, rm.rooms, 0, "Room map should remain empty")
		})

		// Subtest 4.2: Room exists, disconnect successful
		t.Run("DisconnectSuccess", func(t *testing.T) {
			rm.rooms = make(map[string]room.Room)
			rm.rooms["test-room"] = &MockRoom{sessionID: "test-sid"}
			event := createWebhookEvent(webhook.EventRoomFinished, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusOK, rr.Code)
			assert.Contains(t, rr.Body.String(), "Stopped recording for room=test-room")
			assert.Len(t, rm.rooms, 0, "Room should be removed")
		})

		// Subtest 4.3: Room exists, disconnect fails
		t.Run("DisconnectFails", func(t *testing.T) {
			rm.rooms = make(map[string]room.Room)
			rm.rooms["test-room"] = &MockRoom{sessionID: "test-sid"}
			rm.disconnectErr = errors.New("disconnect failed")
			defer func() { rm.disconnectErr = nil }() // Reset after test
			event := createWebhookEvent(webhook.EventRoomFinished, "test-room", "test-sid")
			h := handler.NewHTTPHandler(cfg, rm, log)
			hh := &testHTTPHandler{
				HTTPHandler: h,
				receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
					return event, nil
				},
			}
			req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
			rr := httptest.NewRecorder()
			hh.HandleWebhook(rr, req)

			assert.Equal(t, http.StatusInternalServerError, rr.Code)
			assert.Contains(t, rr.Body.String(), "Failed to disconnect room=test-room: disconnect failed")
			assert.Len(t, rm.rooms, 1, "Room should not be removed")
		})
	})

	// Test 5: Participant Joined Event
	t.Run("ParticipantJoined", func(t *testing.T) {
		event := createWebhookEvent(webhook.EventParticipantJoined, "test-room", "test-sid")
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return event, nil
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), fmt.Sprintf("Processed event %s for room=test-room", webhook.EventParticipantJoined))
	})

	// Test 6: Participant Left Event
	t.Run("ParticipantLeft", func(t *testing.T) {
		event := createWebhookEvent(webhook.EventParticipantLeft, "test-room", "test-sid")
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return event, nil
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), fmt.Sprintf("Processed event %s for room=test-room", webhook.EventParticipantLeft))
	})

	// Test 7: Track Published Event
	t.Run("TrackPublished", func(t *testing.T) {
		event := createWebhookEvent(webhook.EventTrackPublished, "test-room", "test-sid")
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return event, nil
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), fmt.Sprintf("Processed event %s for room=test-room", webhook.EventTrackPublished))
	})

	// Test 8: Track Unpublished Event
	t.Run("TrackUnpublished", func(t *testing.T) {
		event := createWebhookEvent(webhook.EventTrackUnpublished, "test-room", "test-sid")
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return event, nil
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), fmt.Sprintf("Processed event %s for room=test-room", webhook.EventTrackUnpublished))
	})

	// Test 9: Unsupported Event
	t.Run("UnsupportedEvent", func(t *testing.T) {
		event := createWebhookEvent("unsupported_event", "test-room", "test-sid")
		h := handler.NewHTTPHandler(cfg, rm, log)
		hh := &testHTTPHandler{
			HTTPHandler: h,
			receiveWebhookEvent: func(r *http.Request, ap auth.KeyProvider) (*livekit.WebhookEvent, error) {
				return event, nil
			},
		}
		req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
		rr := httptest.NewRecorder()
		hh.HandleWebhook(rr, req)

		assert.Equal(t, http.StatusOK, rr.Code)
		assert.Contains(t, rr.Body.String(), "Ignored unsupported event type: unsupported_event")
	})
}
