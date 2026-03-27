package room

import (
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/track"
	"github.com/pion/rtcp"
)

// Participant represents a participant in the room and manages their tracks.
type Participant struct {
	identity     string                 // Unique identifier of the participant
	sessionStart time.Time              // Start time of the session
	tracksByID   map[string]track.Track // Tracks associated with this participant
	tracksBySSRC map[uint32]track.Track // New map for fast lookups
	mu           sync.Mutex             // Protects concurrent access to tracks
	log          logger.Logger          // Logger instance
}

// NewParticipant creates a new Participant instance.
func NewParticipant(identity string, sessionStart time.Time, log logger.Logger) *Participant {
	p := &Participant{
		identity:     identity,
		sessionStart: sessionStart,
		tracksByID:   make(map[string]track.Track),
		tracksBySSRC: make(map[uint32]track.Track),
		log:          log,
	}
	p.log.Debugw("Participant created", "identity", identity)
	return p
}

// AddTrack adds a track to the participant's collection.
func (p *Participant) AddTrack(t track.Track) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tracksByID[t.ID()] = t
	p.tracksBySSRC[t.SSRC()] = t
	p.log.Infow("Added track", "trackID", t.ID(), "type", t.Kind().String(), "ssrc", t.SSRC(), "identity", p.identity)
}

func (p *Participant) RemoveTrack(trackID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if t, ok := p.tracksByID[trackID]; ok {
		delete(p.tracksBySSRC, t.SSRC())
	}
	delete(p.tracksByID, trackID)
	p.log.Infow("Removed track", "trackID", trackID, "identity", p.identity)
}

func (p *Participant) NumTracks() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log.Debugw("Checking number of tracks", "identity", p.identity, "count", len(p.tracksByID))
	return len(p.tracksByID)
}

// OnRTCP processes incoming RTCP packets, handling sender reports for matching tracks.
func (p *Participant) OnRTCP(packet rtcp.Packet) {
	p.mu.Lock()
	defer p.mu.Unlock()

	// p.log.Debugw("Processing RTCP packet", "identity", p.identity, "destSSRC", packet.DestinationSSRC())
	for _, ssrc := range packet.DestinationSSRC() {
		if t, ok := p.tracksBySSRC[ssrc]; ok {
			if err := t.OnReceivedRTCP(packet); err != nil {
				p.log.Errorw("Failed to process RTCP packet", err, "trackID", t.ID(), "ssrc", ssrc)
			}
		}
	}
}

func (p *Participant) Disconnect() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.log.Debugw("Disconnecting participant", "identity", p.identity)
	for trackID, t := range p.tracksByID { // Use the ID map
		if err := t.Stop(); err != nil {
			p.log.Errorw("Failed to stop track", err, "trackID", trackID, "identity", p.identity)
			// TODO: maybe we need to continue stopping other tracks even if one fails
		}
	}

	p.tracksByID = make(map[string]track.Track)
	p.tracksBySSRC = make(map[uint32]track.Track)

	p.log.Infow("Participant disconnected", "identity", p.identity)
	return nil
}
