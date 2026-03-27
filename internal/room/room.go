package room

import (
	"errors"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/track"
	"github.com/livekit/protocol/livekit"
	lksdk "github.com/livekit/server-sdk-go/v2"
	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

type Room interface {
	Connect(token string, roomName string) error
	Disconnect() error
	IsConnected() bool
	SessionID() string
	RoomID() string
}

type LivekitRoom struct {
	roomName        string
	roomId          string
	sessionId       string
	room            *lksdk.Room
	startSessionTs  time.Time
	participants    map[string]*Participant
	mu              sync.RWMutex
	cfg             *config.Config
	log             logger.Logger
	numActiveTracks int
	disconnectTimer *time.Timer
	isConnected     bool
	onDisconnect    func(string)
}

func NewLivekitRoom(roomName string, roomId string, sessionId string, onDisconnect func(string), cfg *config.Config, log logger.Logger) *LivekitRoom {
	return &LivekitRoom{
		roomName:        roomName,
		roomId:          roomId,
		sessionId:       sessionId,
		startSessionTs:  time.Now(),
		participants:    make(map[string]*Participant),
		cfg:             cfg,
		log:             log,
		numActiveTracks: 0,
		disconnectTimer: nil,
		isConnected:     false,
		onDisconnect:    onDisconnect,
	}
}

func (r *LivekitRoom) Connect(token, roomName string) error {
	r.log.Infow("Connecting to LiveKit room", "room", roomName, "identity", r.cfg.Identity)
	room, err := lksdk.ConnectToRoomWithToken(r.cfg.Host, token, &lksdk.RoomCallback{
		ParticipantCallback: lksdk.ParticipantCallback{
			OnTrackSubscribed:   r.onTrackSubscribed,
			OnTrackPublished:    r.onTrackPublished,
			OnTrackUnsubscribed: r.onTrackUnsubscribed,
		},
	})
	if err != nil {
		r.log.Errorw("Failed to connect to room", err, "room", roomName)
		return err
	}
	r.room = room
	r.isConnected = true
	r.log.Infow("Connected to LiveKit room", "room", roomName)
	return nil
}

func (r *LivekitRoom) Disconnect() error {
	r.mu.Lock()
	if !r.isConnected {
		r.mu.Unlock()
		return nil
	}
	r.isConnected = false

	if r.disconnectTimer != nil {
		r.disconnectTimer.Stop()
		r.disconnectTimer = nil
	}

	for _, p := range r.participants {
		if err := p.Disconnect(); err != nil {
			r.log.Errorw("Failed to disconnect participant", err, "room", r.roomName)
		}
	}
	r.participants = nil
	r.numActiveTracks = 0

	// Explicitly close the PeerConnection to release all resources
	if r.room != nil {
		pc := r.room.LocalParticipant.GetSubscriberPeerConnection()
		if pc != nil {
			if err := pc.Close(); err != nil {
				r.log.Errorw("Failed to close PeerConnection", err, "room", r.roomName)
			}
		}
	}

	r.mu.Unlock()

	r.log.Debugw("Disconnecting from room", "room", r.roomName)
	if r.room != nil {
		done := make(chan struct{})
		go func() {
			defer close(done)
			r.room.DisconnectWithReason(livekit.DisconnectReason_CLIENT_INITIATED)
		}()

		select {
		case <-done:
			r.log.Infow("Disconnected from room", "room", r.roomName)
		case <-time.After(time.Duration(r.cfg.Room.RoomDisconnectTimeout) * time.Millisecond):
			r.log.Warnw("Disconnect timed out, forcing disconnection", nil, "room", r.roomName, "timeout", r.cfg.Room.RoomDisconnectTimeout)
		}
		r.room = nil
	} else {
		r.log.Warnw("Room object is nil during disconnect", nil, "room", r.roomName)
	}

	if r.onDisconnect != nil {
		r.onDisconnect(r.roomName)
	}

	return nil
}

func (r *LivekitRoom) onTrackSubscribed(tr *webrtc.TrackRemote, pub *lksdk.RemoteTrackPublication, rp *lksdk.RemoteParticipant) {
	fileName := rp.Identity() + tr.ID() + "-pub"
	metadata := map[string]string{
		"participant": rp.Identity(),
		"track":       tr.ID(),
	}

	pc, err := r.getSubscriberPeerConnectionWithTimeout(time.Duration(r.cfg.Room.TrackSubscriptionTimeout) * time.Millisecond)
	if err != nil {
		r.log.Errorw("Subscriber PeerConnection unavailable", err, "trackID", tr.ID())
		return
	}

	t, err := track.NewTrack(pc, tr, rp, r.roomId, r.sessionId, fileName, metadata, r.startSessionTs, r.log, r.cfg)
	if err != nil {
		r.log.Errorw("Failed to create track", err, "trackID", tr.ID())
		return
	}
	if t == nil {
		r.log.Debugw("Track not created, skipped", "trackID", tr.ID())
		return
	}

	r.mu.Lock()
	p, exists := r.participants[rp.Identity()]
	if !exists {
		p = NewParticipant(rp.Identity(), r.startSessionTs, r.log)
		r.participants[rp.Identity()] = p
	}
	p.AddTrack(t)
	r.numActiveTracks++
	r.log.Infow("Track Subscribed", "track", tr.ID(), "active tracks", r.numActiveTracks)

	if r.disconnectTimer != nil {
		r.disconnectTimer.Stop()
		r.disconnectTimer = nil
	}
	r.mu.Unlock()
}

func (r *LivekitRoom) onTrackPublished(pub *lksdk.RemoteTrackPublication, rp *lksdk.RemoteParticipant) {
	if err := r.subscribe(pub, rp); err != nil {
		r.log.Errorw("Failed to subscribe to track", err, "trackID", pub.SID())
	}
}

func (r *LivekitRoom) subscribe(pub *lksdk.RemoteTrackPublication, rp *lksdk.RemoteParticipant) error {
	if pub.IsSubscribed() {
		return nil
	}

	r.log.Debugw("Subscribing to track", "trackID", pub.SID(), "prSID", rp.SID())
	pub.OnRTCP(func(packet rtcp.Packet) {
		r.mu.RLock()
		if p, ok := r.participants[rp.Identity()]; ok {
			p.OnRTCP(packet)
		} else {
			r.log.Debugw("RTCP packet for unknown participant", "trackID", pub.SID())
		}
		r.mu.RUnlock()
	})
	err := pub.SetSubscribed(true)
	if err == nil {
		r.log.Debugw("Subscribed to track", "trackID", pub.SID())
	}
	return err
}

func (r *LivekitRoom) onTrackUnsubscribed(track *webrtc.TrackRemote, pub *lksdk.RemoteTrackPublication, rp *lksdk.RemoteParticipant) {
	r.mu.Lock()
	r.numActiveTracks--
	r.log.Infow("Track Unsubscribed", "track", track.ID(), "number of active tracks", r.numActiveTracks)

	if r.numActiveTracks <= 0 && r.isConnected {
		if r.disconnectTimer != nil {
			r.disconnectTimer.Stop()
		}

		r.disconnectTimer = time.AfterFunc(time.Duration(r.cfg.Room.InactiveRoomDisconnectDelay)*time.Millisecond, func() {
			r.mu.Lock()
			shouldDisconnect := r.numActiveTracks <= 0 && r.isConnected
			r.mu.Unlock()

			if shouldDisconnect {
				r.log.Infow("No active tracks available for room. Starting automatic disconnect.",
					"inactive_room_disconnect_delay", r.cfg.Room.InactiveRoomDisconnectDelay,
					"room", r.roomName)
				if err := r.Disconnect(); err != nil {
					r.log.Errorw("Error on Disconnect()", err, "room", r.roomName)
				}
			}
		})
	}
	r.mu.Unlock()
}

func (r *LivekitRoom) getSubscriberPeerConnectionWithTimeout(timeout time.Duration) (*webrtc.PeerConnection, error) {
	r.log.Debugw("Waiting for subscriber PeerConnection", "timeout", timeout)
	start := time.Now()
	for time.Since(start) < timeout {
		if pc := r.room.LocalParticipant.GetSubscriberPeerConnection(); pc != nil {
			return pc, nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	err := errors.New("timeout waiting for subscriber PeerConnection")
	r.log.Errorw("Failed to get subscriber PeerConnection", err, "timeout", timeout)
	return nil, err
}

func (r *LivekitRoom) SessionID() string {
	return r.sessionId
}

func (r *LivekitRoom) RoomID() string {
	return r.roomId
}

func (r *LivekitRoom) IsConnected() bool {
	return r.isConnected
}
