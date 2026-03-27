package room

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/amqp"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/cloud"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/livekit/protocol/auth"
)

type RoomManager interface {
	ConnectToRoom(roomName, roomId, sessionId string) error
	DisconnectRoom(roomName string) error
	DisconnectFromAllRoom() error
	GetActiveRooms() map[string]Room
	GenerateSessionID() string
	HasActiveRoom(roomName string) bool
}

type LiveKitRoomManager struct {
	cfg            *config.Config
	uploader       cloud.Uploader
	eventPublisher amqp.EventPublisher
	activeRooms    map[string]Room
	uploadedRooms  map[string]bool
	mu             sync.RWMutex
	log            logger.Logger
	sessionState   struct {
		counter  int64
		lastDate string
	}
}

func NewLiveKitRoomManager(cfg *config.Config, log logger.Logger) *LiveKitRoomManager {
	var uploader *cloud.S3Uploader
	var err error
	if cfg.Output.S3.Enable {
		log.Debugw("Initializing S3 uploader")
		uploader, err = cloud.NewS3Uploader(cfg, log)
		if err != nil {
			log.Errorw("Failed to create S3 uploader", err)
			uploader = nil
		} else {
			log.Infow("S3 uploader initialized")
		}
	} else {
		log.Infow("S3 is not enabled, output will be saved locally", "S3", cfg.Output.S3.Enable)
	}

	// Initialize RabbitMQ event publisher
	var eventPublisher amqp.EventPublisher
	if cfg.RabbitMQ.Enable {
		log.Debugw("Initializing RabbitMQ event publisher")
		eventPublisher, err = amqp.NewRabbitMQPublisher(cfg, log)
		if err != nil {
			log.Errorw("Failed to create RabbitMQ publisher", err)
			eventPublisher = nil
		} else {
			log.Infow("RabbitMQ event publisher initialized")
		}
	} else {
		log.Infow("RabbitMQ is not enabled, events will not be published")
	}

	return &LiveKitRoomManager{
		cfg:            cfg,
		uploader:       uploader,
		eventPublisher: eventPublisher,
		activeRooms:    make(map[string]Room),
		uploadedRooms:  make(map[string]bool),
		log:            log,
	}
}

func (rm *LiveKitRoomManager) ConnectToRoom(roomName, roomId, sessionId string) error {
	if roomName == "" || sessionId == "" {
		rm.log.Warnw("roomName and sessionId cannot be empty", nil)
		return errors.New("roomName and sessionId cannot be empty")
	}

	rm.mu.Lock()
	if _, exists := rm.activeRooms[roomName]; exists {
		rm.mu.Unlock()
		rm.log.Warnw("Room already active", nil, "room", roomName)
		return errors.New("room " + roomName + " is already active")
	}
	rm.mu.Unlock()

	token, err := rm.GenerateToken(roomName, rm.cfg.Identity)
	if err != nil {
		rm.log.Errorw("Failed to generate token", err, "room", roomName, "identity", rm.cfg.Identity)
		return err
	}
	rm.log.Infow("Connecting to LiveKit room with hidden participant", "room", roomName, "identity", rm.cfg.Identity, "sessionId", sessionId)

	r := NewLivekitRoom(roomName, roomId, sessionId, rm.onDisconnect, rm.cfg, rm.log)
	if err := r.Connect(token, roomName); err != nil {
		rm.log.Errorw("Could not connect to room", err, "room", roomName)
		return err
	}

	rm.mu.Lock()
	rm.activeRooms[roomName] = r
	rm.mu.Unlock()

	rm.log.Infow("Connected to LiveKit room", "room", roomName, "sessionId", sessionId)
	return nil
}

func (rm *LiveKitRoomManager) DisconnectRoom(roomName string) error {
	if roomName == "" {
		rm.log.Warnw("roomName cannot be empty", nil)
		return errors.New("roomName cannot be empty")
	}

	rm.mu.Lock()
	r, exists := rm.activeRooms[roomName]
	if !exists || !r.IsConnected() {
		rm.mu.Unlock()
		return nil
	}
	rm.mu.Unlock()

	rm.log.Infow("Disconnecting room", "room", roomName)
	if err := r.Disconnect(); err != nil {
		rm.log.Errorw("Error disconnecting from room", err, "room", roomName)
		return err
	}
	rm.log.Infow("Room disconnected", "room", roomName)
	return nil
}

func (rm *LiveKitRoomManager) onDisconnect(roomName string) {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	r, exists := rm.activeRooms[roomName]
	if !exists {
		return
	}

	sessionId := r.SessionID()
	roomId := r.RoomID()
	uploadKey := fmt.Sprintf("%s:%s", roomId, sessionId) // Use roomId:sessionId as key

	if rm.cfg.Output.S3.Enable && rm.uploader != nil && rm.uploader.IsReachable() && !rm.uploadedRooms[uploadKey] {
		rm.log.Infow("Uploading room files to S3", "room", roomId, "sessionId", sessionId)
		dir := filepath.Join(rm.cfg.Output.Path, roomId, sessionId)

		// Upload files and collect upload information
		uploadInfo, err := rm.uploadToS3WithInfo(dir, roomId, sessionId)
		if err != nil {
			rm.log.Errorw("Failed to upload room files to S3", err, "room", roomId, "sessionId", sessionId)
		} else {
			rm.uploadedRooms[uploadKey] = true
			rm.log.Infow("Room files uploaded to S3", "room", roomId, "sessionId", sessionId, "files", uploadInfo.FileCount)

			// Publish event to RabbitMQ
			if rm.eventPublisher != nil { // Only check if the publisher exists
				// The publisher will handle buffering internally if it's not connected.
				if err := rm.publishRecordingUploadedEvent(roomId, sessionId, uploadInfo); err != nil {
					// This error will now only trigger for non-recoverable issues, like a data marshaling problem.
					rm.log.Errorw("Failed to publish recording uploaded event after upload", err, "room", roomId, "sessionId", sessionId)
				}
			}
		}
	} else {
		rm.log.Infow("S3 is not available or not enabled, saving files locally", "room", roomId, "sessionId", sessionId)
	}

	delete(rm.activeRooms, roomName)
	rm.log.Infow("Room removed from active rooms", "room", roomName)
}

// uploadInfo holds information about the upload
type uploadInfo struct {
	FileKeys  []string
	FileCount int
	TotalSize int64
}

// uploadToS3WithInfo uploads files to S3 and returns upload information
func (rm *LiveKitRoomManager) uploadToS3WithInfo(dir string, roomName string, sessionId string) (*uploadInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		rm.log.Errorw("Failed to read output directory", err, "dir", dir)
		return nil, err
	}

	ctx := context.Background()
	info := &uploadInfo{
		FileKeys: make([]string, 0),
	}

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		filePath := filepath.Join(dir, entry.Name())
		rm.log.Debugw("Starting file upload to S3", "file", filePath)

		// Get file info for size calculation
		fileInfo, err := os.Stat(filePath)
		if err != nil {
			rm.log.Warnw("Failed to get file info", err, "file", filePath)
		} else {
			info.TotalSize += fileInfo.Size()
		}

		// Pass room name and session ID to the uploader
		if err := rm.uploader.UploadFile(ctx, filePath, roomName, sessionId); err != nil {
			rm.log.Errorw("Failed to upload file", err, "file", filePath)
			continue
		}

		// Add file key to the list (with room/session structure)
		s3Key := fmt.Sprintf("%s/%s/%s", roomName, sessionId, entry.Name())
		info.FileKeys = append(info.FileKeys, s3Key)
		info.FileCount++
	}

	return info, nil
}

// publishRecordingUploadedEvent publishes the recording uploaded event
func (rm *LiveKitRoomManager) publishRecordingUploadedEvent(roomName string, sessionId string, uploadInfo *uploadInfo) error {
	event := amqp.RecordingUploadedEvent{}
	event.Info.RoomID = roomName // TODO: change to room name to room id
	event.Info.SessionID = sessionId
	event.Info.RoomType = "10" // Default room type
	event.Info.Date = time.Now().UnixMilli()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := rm.eventPublisher.PublishRecordingUploaded(ctx, event); err != nil {
		rm.log.Errorw("Failed to publish recording uploaded event", err,
			"room", roomName, "session", sessionId)
		return err
	} else {
		rm.log.Infow("Recording uploaded event published successfully",
			"room", roomName, "session", sessionId, "files", uploadInfo.FileCount)
	}
	return nil
}

func (rm *LiveKitRoomManager) DisconnectFromAllRoom() error {
	rm.mu.Lock()
	roomsToDisconnect := make(map[string]Room, len(rm.activeRooms))
	for name, r := range rm.activeRooms {
		if r.IsConnected() {
			roomsToDisconnect[name] = r
		}
	}
	rm.mu.Unlock()

	if len(roomsToDisconnect) == 0 {
		return nil
	}

	rm.log.Infow("Disconnecting all active rooms", "count", len(roomsToDisconnect))
	type disconnectResult struct {
		name string
		err  error
	}
	results := make(chan disconnectResult, len(roomsToDisconnect))

	for name, r := range roomsToDisconnect {
		go func(name string, r Room) {
			err := r.Disconnect()
			results <- disconnectResult{name: name, err: err}
		}(name, r)
	}

	var errs []error
	remaining := len(roomsToDisconnect)
	for remaining > 0 {
		select {
		case res := <-results:
			remaining--
			if res.err != nil {
				rm.log.Errorw("Error disconnecting from room", res.err, "room", res.name)
				errs = append(errs, res.err)
			}
		case <-time.After(time.Duration(rm.cfg.Room.RoomDisconnectTimeout) * time.Millisecond):
			rm.log.Warnw("Timeout waiting for room disconnection, forcing cleanup", nil, "remaining", remaining)
			rm.mu.Lock()
			for name, r := range roomsToDisconnect {
				if r.IsConnected() {
					rm.onDisconnect(name)
				}
			}
			rm.activeRooms = make(map[string]Room)
			rm.mu.Unlock()
			errs = append(errs, errors.New("timeout disconnecting "+fmt.Sprint(remaining)+" remaining rooms"))
			remaining = 0
		}
	}

	if remaining == 0 && len(errs) == 0 {
		rm.mu.Lock()
		rm.activeRooms = make(map[string]Room)
		rm.mu.Unlock()
		rm.log.Infow("All rooms disconnected", "count", len(roomsToDisconnect))
	}

	if len(errs) > 0 {
		rm.log.Errorw("Encountered errors during disconnect", nil, "errorCount", len(errs), "errors", errs)
		return errors.New("encountered " + fmt.Sprint(len(errs)) + " errors during disconnect")
	}
	return nil
}

func (rm *LiveKitRoomManager) GetActiveRooms() map[string]Room {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	copy := make(map[string]Room, len(rm.activeRooms))
	for k, v := range rm.activeRooms {
		if v != nil && v.IsConnected() {
			copy[k] = v
		}
	}
	return copy
}

func (rm *LiveKitRoomManager) HasActiveRoom(roomName string) bool {
	rm.mu.RLock()
	defer rm.mu.RUnlock()

	_, exists := rm.activeRooms[roomName]
	return exists
}

func (rm *LiveKitRoomManager) GenerateToken(roomName, identity string) (string, error) {
	rm.log.Debugw("Generating token", "room", roomName, "identity", identity)
	at := auth.NewAccessToken(rm.cfg.APIKey, rm.cfg.APISecret)
	canPublish := true
	canSubscribe := true
	canPublishData := true
	grant := &auth.VideoGrant{
		RoomJoin:       true,
		Room:           roomName,
		CanPublish:     &canPublish,
		CanSubscribe:   &canSubscribe,
		CanPublishData: &canPublishData,
		Hidden:         true,
	}
	at.SetVideoGrant(grant).
		SetIdentity(identity).
		SetValidFor(5 * time.Hour)

	token, err := at.ToJWT()
	if err != nil {
		rm.log.Errorw("Failed to generate token", err, "room", roomName, "identity", identity)
		return "", err
	}
	rm.log.Infow("Token generated", "room", roomName, "identity", identity)
	return token, nil
}

func (rm *LiveKitRoomManager) GenerateSessionID() string {
	rm.mu.Lock()
	defer rm.mu.Unlock()

	now := time.Now().UTC()
	currentDate := now.Format("060102")
	if rm.sessionState.lastDate != currentDate {
		rm.sessionState.counter = 0
		rm.sessionState.lastDate = currentDate
	}

	rm.sessionState.counter++
	counter := rm.sessionState.counter % 100
	return fmt.Sprintf("%s%02d", currentDate, counter)
}
