package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
	"github.com/livekit/protocol/auth"
	"github.com/livekit/protocol/livekit"
	"github.com/livekit/protocol/webhook"
)

// HTTPHandler processes HTTP and webhook requests, interacting with a RoomManager.
type HTTPHandler struct {
	cfg             *config.Config
	roomManager     room.RoomManager
	authProvider    *auth.SimpleKeyProvider
	log             logger.Logger
	webhookHandlers map[string]func(http.ResponseWriter, *livekit.WebhookEvent)
}

type RoomMetadata struct {
	RoomId            int    `json:"room_id"`
	SessionId         int    `json:"session_id"`
	CompanyId         string `json:"company_id,omitempty"`
	RoomRestCreatedId int    `json:"room_rest_created_id,omitempty"`
	Recording         bool   `json:"recording"`
}

// NewHTTPHandler creates a new HTTPHandler instance with the given config and RoomManager.
func NewHTTPHandler(cfg *config.Config, rm room.RoomManager, log logger.Logger) *HTTPHandler {
	h := &HTTPHandler{
		cfg:          cfg,
		roomManager:  rm,
		authProvider: auth.NewSimpleKeyProvider(cfg.APIKey, cfg.APISecret),
		log:          log,
	}

	h.webhookHandlers = map[string]func(http.ResponseWriter, *livekit.WebhookEvent){
		webhook.EventRoomStarted:       h.handleRoomStarted,
		webhook.EventRoomFinished:      h.handleRoomFinished,
		webhook.EventParticipantJoined: h.handleParticipantJoined,
		webhook.EventParticipantLeft:   h.handleParticipantLeft,
		webhook.EventTrackPublished:    h.handleTrackPublished,
		webhook.EventTrackUnpublished:  h.handleTrackUnpublished,
	}

	return h
}

// writeResponse writes a standardized HTTP response with the given status code and message.
func (h *HTTPHandler) writeResponse(w http.ResponseWriter, status int, message string) {
	w.WriteHeader(status)
	if _, err := w.Write([]byte(message + "\n")); err != nil {
		h.log.Errorw("Failed to write HTTP response", err, "status", status, "message", message)
	}
}

// StartRequest handles an HTTP request to start a recording session for a LiveKit room.
func (h *HTTPHandler) StartRequest(w http.ResponseWriter, r *http.Request) {
	roomName, room_id, session_id, err := h.extractRoomNameSessionIDAndRoomID(r)
	if err != nil {
		h.log.Errorw("Error in start request", err)
		h.writeResponse(w, http.StatusBadRequest, "Invalid start request: "+err.Error())
		return
	}

	if h.roomManager.HasActiveRoom(roomName) {
		rooms := h.roomManager.GetActiveRooms()
		existingRoom := rooms[roomName]
		session_id = existingRoom.SessionID()
		h.log.Infow("Room already exists, skipping connection", "roomId", room_id, "sessionID", session_id)
		h.writeResponse(w, http.StatusOK, "Room already exists, skipping connection to roomId="+room_id+" with sessionId="+session_id)
		return
	}

	if session_id == "" {
		session_id = h.roomManager.GenerateSessionID()
	}

	if room_id == "" {
		room_id = roomName
	}

	if err := h.roomManager.ConnectToRoom(roomName, room_id, session_id); err != nil {
		h.log.Errorw("Failed to connect to room", err, "roomID", room_id, "sessionID", session_id)
		h.writeResponse(w, http.StatusInternalServerError, "Failed to connect to room: "+err.Error())
		return
	}

	h.log.Infow("Started recording", "roomID", room_id, "sessionID", session_id)
	h.writeResponse(w, http.StatusOK, "Started recording for room="+roomName+" with sessionId="+session_id)
}

// StopRequest handles an HTTP request to stop a recording session for a LiveKit room.
func (h *HTTPHandler) StopRequest(w http.ResponseWriter, r *http.Request) {
	roomName, err := extractRoomName(r)
	if err != nil {
		h.log.Errorw("Error in stop request", err)
		h.writeResponse(w, http.StatusBadRequest, "Invalid stop request: "+err.Error())
		return
	}

	if !h.roomManager.HasActiveRoom(roomName) {
		h.log.Infow("No active room found for stop request", "room", roomName)
		h.writeResponse(w, http.StatusNotFound, "No active room found for room="+roomName)
		return
	}

	if err := h.roomManager.DisconnectRoom(roomName); err != nil {
		h.log.Errorw("Failed to disconnect room", err, "room", roomName)
		h.writeResponse(w, http.StatusInternalServerError, "Failed to disconnect room="+roomName+": "+err.Error())
		return
	}

	h.log.Infow("Stopped recording", "room", roomName)
	h.writeResponse(w, http.StatusOK, "Stopped recording for room="+roomName)
}

func (h *HTTPHandler) HandleHealthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.WriteHeader(http.StatusOK)
		return
	}
}

// HandleWebhook processes incoming webhook requests from LiveKit.
func (h *HTTPHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {

	if r.Method != http.MethodPost {
		h.log.Errorw("Invalid method for webhook", nil, "method", r.Method)
		h.writeResponse(w, http.StatusMethodNotAllowed, "Method not allowed: "+r.Method)
		return
	}

	event, err := webhook.ReceiveWebhookEvent(r, h.authProvider)
	if err != nil {
		h.log.Debugw("Failed to receive webhook", err)
		h.writeResponse(w, http.StatusBadRequest, "Invalid webhook: "+err.Error())
		return
	}

	roomName := event.Room.Name
	h.log.Debugw("Webhook event received",
		"event", event.Event,
		"eventID", event.Id,
		"room", roomName,
		"participant", event.Participant.GetIdentity(),
		"track", event.Track.GetSid(),
	)

	if handler, exists := h.webhookHandlers[event.Event]; exists {
		handler(w, event)
	} else {
		h.HandleUnsupportedEvent(w, event)
	}
}

// handleRoomStarted processes the "room_started" webhook event.
func (h *HTTPHandler) handleRoomStarted(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logEvent(event, "Received Webhook Event:")
	roomName := event.Room.Name
	if h.roomManager.HasActiveRoom(roomName) {
		rooms := h.roomManager.GetActiveRooms()
		existingRoom := rooms[roomName]
		sessionID := existingRoom.SessionID()
		h.log.Infow("Room already exists, skipping connection", "room", roomName, "sessionID", sessionID)
		h.writeResponse(w, http.StatusOK, "Room already exists, skipping connection to room="+roomName+" with sessionId="+sessionID)
		return
	}

	// Parse metadata for RoomId and SessionId
	var meta RoomMetadata
	if event.Room.Metadata != "" {
		err := json.Unmarshal([]byte(event.Room.Metadata), &meta)
		if err != nil {
			h.log.Errorw("Failed to parse room metadata", err, "metadata", event.Room.Metadata)
		}
	}
	if !meta.Recording {
		h.log.Infow("Recording is disabled for this room", "room", roomName)
		h.writeResponse(w, http.StatusOK, "Recording is disabled for room="+roomName)
		return
	}

	room_id := strconv.Itoa(meta.RoomId)
	session_id := strconv.Itoa(meta.SessionId)

	// fallback if not present
	if session_id == "0" {
		session_id = event.Room.Sid
	}
	if room_id == "0" {
		room_id = roomName
	}

	if err := h.roomManager.ConnectToRoom(roomName, room_id, session_id); err != nil {
		h.log.Errorw("Failed to connect to room", err, "roomID", room_id, "sessionID", session_id)
		h.writeResponse(w, http.StatusInternalServerError, "Failed to connect to roomId="+room_id+" with sessionId="+session_id+": "+err.Error())
		return
	}
	h.log.Infow("Started recording", "roomID", room_id, "sessionID", session_id)
	h.writeResponse(w, http.StatusOK, "Started recording for roomId="+room_id+" with sessionId="+session_id)
}

// handleRoomFinished processes the "room_finished" webhook event.
func (h *HTTPHandler) handleRoomFinished(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logEvent(event, "Received Webhook Event:")
	roomName := event.Room.Name
	if !h.roomManager.HasActiveRoom(roomName) {
		h.log.Infow("No active room found for room_finished event", "room", roomName)
		h.writeResponse(w, http.StatusNotFound, "No active room found for room="+roomName)
		return
	}

	if err := h.roomManager.DisconnectRoom(roomName); err != nil {
		h.log.Errorw("Failed to disconnect room", err, "room", roomName)
		h.writeResponse(w, http.StatusInternalServerError, "Failed to disconnect room="+roomName+": "+err.Error())
		return
	}
	h.log.Infow("Stopped recording", "room", roomName)
	h.writeResponse(w, http.StatusOK, "Stopped recording for room="+roomName)
}

// handleParticipantJoined processes the "participant_joined" webhook event.
func (h *HTTPHandler) handleParticipantJoined(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logUnhandledEvent(event, "Webhook event processed, no action required")
	h.writeResponse(w, http.StatusOK, "Processed event "+event.Event+" for room="+event.Room.Name)
}

// handleParticipantLeft processes the "participant_left" webhook event.
func (h *HTTPHandler) handleParticipantLeft(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logUnhandledEvent(event, "Webhook event processed, no action required")
	h.writeResponse(w, http.StatusOK, "Processed event "+event.Event+" for room="+event.Room.Name)
}

// handleTrackPublished processes the "track_published" webhook event.
func (h *HTTPHandler) handleTrackPublished(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logUnhandledEvent(event, "Webhook event processed, no action required")
	h.writeResponse(w, http.StatusOK, "Processed event "+event.Event+" for room="+event.Room.Name)
}

// handleTrackUnpublished processes the "track_unpublished" webhook event.
func (h *HTTPHandler) handleTrackUnpublished(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.logUnhandledEvent(event, "Webhook event processed, no action required")
	h.writeResponse(w, http.StatusOK, "Processed event "+event.Event+" for room="+event.Room.Name)
}

// handleUnsupportedEvent processes unsupported webhook events.
func (h *HTTPHandler) HandleUnsupportedEvent(w http.ResponseWriter, event *livekit.WebhookEvent) {
	h.log.Infow("Ignoring unsupported webhook event", "event", event.Event, "room", event.Room.Name)
	h.writeResponse(w, http.StatusOK, "Ignored unsupported event type: "+event.Event)
}

// logEvent logs a webhook event with common fields.
func (h *HTTPHandler) logEvent(event *livekit.WebhookEvent, message string) {
	h.log.Infow(message, "event", event.Event, "room", event.Room.Name, "metadata", event.Room.Metadata)
}

// logEvent logs a webhook event with common fields.
func (h *HTTPHandler) logUnhandledEvent(event *livekit.WebhookEvent, message string) {
	h.log.Debugw(message, "event", event.Event, "room", event.Room.Name)
}

// extractRoomName retrieves and validates the roomName query parameter.
func extractRoomName(r *http.Request) (string, error) {
	roomName := r.URL.Query().Get("roomName")
	if roomName == "" {
		return "", errors.New("missing roomName parameter")
	}
	return roomName, nil
}

// extractRoomNameAndSessionID retrieves and validates the roomName and sessionID query parameters.
func (h *HTTPHandler) extractRoomNameSessionIDAndRoomID(r *http.Request) (string, string, string, error) {
	roomName, err := extractRoomName(r)
	if err != nil {
		return "", "", "", err
	}
	sessionID := r.URL.Query().Get("session")
	roomID := ""
	// Try to extract metadata from query param if present
	metadataStr := r.URL.Query().Get("metadata")
	if metadataStr != "" {
		var meta RoomMetadata
		if err := json.Unmarshal([]byte(metadataStr), &meta); err == nil {
			if meta.RoomId != 0 {
				roomID = strconv.Itoa(meta.RoomId)
			}
			if meta.SessionId != 0 {
				sessionID = strconv.Itoa(meta.SessionId)
			}
		}
	}
	return roomName, roomID, sessionID, nil
}

// AuthProvider returns the authProvider.
func (h *HTTPHandler) AuthProvider() auth.KeyProvider {
	return h.authProvider
}

// Log returns the logger.
func (h *HTTPHandler) Log() logger.Logger {
	return h.log
}

// WebhookHandlers returns the webhookHandlers map.
func (h *HTTPHandler) WebhookHandlers() map[string]func(http.ResponseWriter, *livekit.WebhookEvent) {
	return h.webhookHandlers
}

// WriteResponse writes a standardized HTTP response with the given status code and message.
func (h *HTTPHandler) WriteResponse(w http.ResponseWriter, status int, message string) {
	h.writeResponse(w, status, message)
}
