package test

import (
	"context"
	"net/http"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/pion/webrtc/v4"
	"github.com/stretchr/testify/mock"
)

// Track mimics the Track type.
type MockTrack struct {
	id       string
	ssrc     uint32
	kind     webrtc.RTPCodecType
	received *rtcp.SenderReport
}

func (m *MockTrack) ID() string {
	return m.id
}

func (m *MockTrack) OnReadRTP() {

}

func (m *MockTrack) OnReceivedRTCP(packet rtcp.Packet) error {
	sr, _ := packet.(*rtcp.SenderReport)
	m.received = sr
	return nil
}

// ID returns the track's identifier.
func (t *MockTrack) Kind() webrtc.RTPCodecType {
	return t.kind
}

// ID returns the track's identifier.
func (t *MockTrack) SSRC() uint32 {
	return t.ssrc
}

func (t *MockTrack) Stop() error {
	return nil
}

// mockTrackRemote implements TrackRemoteInterface
type mockTrackRemote struct {
	mock.Mock
}

func (m *mockTrackRemote) ID() string {
	args := m.Called()
	return args.String(0)
}

func (m *mockTrackRemote) Kind() webrtc.RTPCodecType {
	args := m.Called()
	return args.Get(0).(webrtc.RTPCodecType)
}

func (m *mockTrackRemote) Codec() webrtc.RTPCodecParameters {
	args := m.Called()
	return args.Get(0).(webrtc.RTPCodecParameters)
}

func (m *mockTrackRemote) SSRC() webrtc.SSRC {
	args := m.Called()
	return args.Get(0).(webrtc.SSRC)
}

// mockFileWriter implements file.Writer
type mockFileWriter struct {
	mock.Mock
}

func (m *mockFileWriter) WriteSDP(sdp string) error {
	args := m.Called(sdp)
	return args.Error(0)
}

func (m *mockFileWriter) WriteRTP(pkt *rtp.Packet) error {
	args := m.Called(pkt)
	return args.Error(0)
}

func (m *mockFileWriter) WriteRTCP(pkt rtcp.Packet) error {
	args := m.Called(pkt)
	return args.Error(0)
}

func (m *mockFileWriter) Close() error {
	args := m.Called()
	return args.Error(0)
}

// mockRemoteParticipant implements RemoteParticipantInterface
type mockRemoteParticipant struct {
	mock.Mock
}

func (m *mockRemoteParticipant) WritePLI(ssrc webrtc.SSRC) {
	m.Called(ssrc)
}

// mockWriter simulates file.DumpWriter
type MockWriter struct {
	writeSDPCalled     bool
	writeRTPCalled     bool
	writeRTCPCalled    bool
	closeWithEOFCalled bool
	writeSDPError      error
	writeRTPError      error
	writeRTCPError     error
	closeEOFError      error
}

func (m *MockWriter) WritePacket(packetType, direction uint32, payload []byte, timestampUs uint64) error {
	return nil // Not directly used
}

func (m *MockWriter) WriteSDP(sdp string) error {
	m.writeSDPCalled = true
	return m.writeSDPError
}

func (m *MockWriter) WriteRTP(packet []byte) error {
	m.writeRTPCalled = true
	return m.writeRTPError
}

func (m *MockWriter) WriteRTCP(packet []byte) error {
	m.writeRTCPCalled = true
	return m.writeRTCPError
}

func (m *MockWriter) CloseWithEOF(timestampUs uint64) error {
	m.closeWithEOFCalled = true
	return m.closeEOFError
}

func (m *MockWriter) CurrentTimestampUs() uint64 {
	return 0 // Simplified for testing
}

// RTPReceiver simulates rtc.RTPReceiver
type MockRTPReceiver struct {
	onReceivedRTPCalled bool
	onReceivedRTPError  error
}

func (m *MockRTPReceiver) OnReceivedRTP(pkt *rtp.Packet) error {
	m.onReceivedRTPCalled = true
	return m.onReceivedRTPError
}

// mockPeerConnection simulates webrtc.PeerConnection
type MockPeerConnection struct {
	remoteDesc *webrtc.SessionDescription
}

func (m *MockPeerConnection) RemoteDescription() *webrtc.SessionDescription {
	return m.remoteDesc
}

// mockTrackReceiver implements track.TrackReceiver
type mockTrackReceiver struct {
	mock.Mock
}

func (m *mockTrackReceiver) ID() string {
	args := m.Called()
	return args.String(0)
}

func (m *mockTrackReceiver) Kind() webrtc.RTPCodecType {
	args := m.Called()
	return args.Get(0).(webrtc.RTPCodecType)
}

func (m *mockTrackReceiver) SSRC() uint32 {
	args := m.Called()
	return args.Get(0).(uint32)
}
func (m *mockTrackReceiver) OnReadRTP() {
	m.Called()
}
func (m *mockTrackReceiver) OnReceivedRTCP(packet rtcp.Packet) error {
	args := m.Called(packet)
	return args.Error(0)
}
func (m *mockTrackReceiver) Start() {
	m.Called()
}

func (m *mockTrackReceiver) Stop() error {
	args := m.Called()
	return args.Error(0)
}

// MockRoom simulates the Room interface
type MockRoom struct {
	connectCalled    bool
	disconnectCalled bool
	connectError     error
	disconnectError  error
	sessionID        string
	roomID           string
	isConnected      bool
}

func (m *MockRoom) Connect(token, roomName string) error {
	m.connectCalled = true
	if m.connectError != nil {
		return m.connectError
	}
	m.isConnected = true // Simulate successful connection
	return nil
}

func (m *MockRoom) Disconnect() error {
	m.disconnectCalled = true
	if m.disconnectError != nil {
		return m.disconnectError
	}
	m.isConnected = false // Simulate disconnection
	return nil
}

func (m *MockRoom) IsConnected() bool {
	return m.isConnected
}

func (m *MockRoom) SessionID() string {
	return m.sessionID
}

func (m *MockRoom) RoomID() string {
	return m.roomID
}

// MockRoomManager is a mock implementation of the room.RoomManager interface.
type MockRoomManager struct {
	rooms           map[string]room.Room
	connectErr      error
	disconnectErr   error
	generateSession string
}

func (m *MockRoomManager) HasActiveRoom(roomName string) bool {
	_, exists := m.rooms[roomName]
	return exists
}

func (m *MockRoomManager) GetActiveRooms() map[string]room.Room {
	return m.rooms
}

func (m *MockRoomManager) ConnectToRoom(roomName, roomID, sessionID string) error {
	if m.connectErr != nil {
		return m.connectErr
	}
	m.rooms[roomName] = &MockRoom{sessionID: sessionID, roomID: roomID}
	return nil
}

func (m *MockRoomManager) DisconnectRoom(roomName string) error {
	if m.disconnectErr != nil {
		return m.disconnectErr
	}
	delete(m.rooms, roomName)
	return nil
}

func (m *MockRoomManager) DisconnectFromAllRoom() error {
	if m.disconnectErr != nil {
		return m.disconnectErr
	}
	return nil
}

func (m *MockRoomManager) GenerateSessionID() string {
	return m.generateSession
}

// MockRemoteTrackPublication simulates a track publication
type MockRemoteTrackPublication struct {
	SIDValue            string
	SetSubscribedCalled bool
}

func (m *MockRemoteTrackPublication) SID() string {
	return m.SIDValue
}

func (m *MockRemoteTrackPublication) SetSubscribed(b bool) error {
	m.SetSubscribedCalled = true
	return nil
}

// MockRemoteParticipant simulates a participant
type MockRemoteParticipant struct {
	IdentityValue string
}

func (m *MockRemoteParticipant) Identity() string {
	return m.IdentityValue
}

type MockS3Uploader struct {
	UploadFileCalled bool
	Reachable        bool
}

func (m *MockS3Uploader) UploadFile(ctx context.Context, filePath string) error {
	m.UploadFileCalled = true
	return nil // or some mock error
}

func (m *MockS3Uploader) IsReachable() bool {
	return m.Reachable
}

// MockResponseWriter captures HTTP responses for testing
type MockResponseWriter struct {
	statusCode int
	body       string
}

func (m *MockResponseWriter) Header() http.Header {
	return http.Header{}
}

func (m *MockResponseWriter) Write(data []byte) (int, error) {
	m.body = string(data)
	return len(data), nil
}

func (m *MockResponseWriter) WriteHeader(statusCode int) {
	m.statusCode = statusCode
}
