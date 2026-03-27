package test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/file"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"github.com/pion/rtcp"
	"github.com/pion/rtp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Test constants
const (
	TestRoomName  = "test-room"
	TestSessionId = "test-session"
	TestFileName  = "test-file.dump"
)

// Helper function to create a temporary output directory
func setupTestOutputPath(t *testing.T) string {
	tempDir, err := os.MkdirTemp("", "livekit-dumper-test")
	require.NoError(t, err)

	t.Cleanup(func() {
		if err := os.RemoveAll(tempDir); err != nil {
			return
		}
	})

	return tempDir
}

// Helper function to create a test configuration
func createTestConfig(outputPath string) *config.Config {
	return &config.Config{
		Output: config.OutputConfig{
			Mode: "rtp",
			Path: outputPath,
		},
	}
}

// Helper function to read a dump file and verify its contents
func readDumpFile(t *testing.T, filePath string) ([]file.RTCDumpHeader, [][]byte) {
	fileData, err := os.ReadFile(filePath)
	require.NoError(t, err)

	var headers []file.RTCDumpHeader
	var payloads [][]byte

	offset := 0
	for offset < len(fileData) {
		if offset+24 > len(fileData) {
			break
		}

		var header file.RTCDumpHeader
		err := binary.Read(bytes.NewReader(fileData[offset:offset+24]), binary.LittleEndian, &header)
		require.NoError(t, err)

		headers = append(headers, header)
		offset += 24

		if header.PayloadLength > 0 {
			if offset+int(header.PayloadLength) > len(fileData) {
				break
			}
			payload := fileData[offset : offset+int(header.PayloadLength)]
			payloads = append(payloads, payload)
			offset += int(header.PayloadLength)
		} else {
			payloads = append(payloads, nil)
		}
	}

	return headers, payloads
}

func Test_Construct_A_New_RTPWriter(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	logger.InitLogger(&cfg.Logging, "livekit-dumper-Test")
	l := logger.GetLogger()
	metadata := map[string]string{
		"participant": "test-participant",
		"track":       "test-track",
	}

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, metadata, startTime, l, cfg)
	require.NoError(t, err)
	require.NotNil(t, writer)

	// Check file was created
	expectedFilePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	_, err = os.Stat(expectedFilePath)
	assert.NoError(t, err, "File should exist at %s", expectedFilePath)

	// Clean up
	err = writer.Close()
	require.NoError(t, err)
}

func Test_Write_Packet_In_Dump_File(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()
	metadata := map[string]string{
		"participant": "test-participant",
		"track":       "test-track",
	}

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, metadata, startTime, l, cfg)
	require.NoError(t, err)

	// Write a test packet
	testPayload := []byte("test payload")
	packetType := uint32(file.PacketTypeRtpRtcp)
	direction := uint32(file.DirectionIn)
	timestamp := writer.CurrentTimestampUs()

	err = writer.WritePacket(packetType, direction, testPayload, timestamp)
	assert.NoError(t, err)

	// Close the file
	err = writer.Close()
	require.NoError(t, err)

	// Read back the file and verify contents
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	headers, payloads := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, TestPacket, EOF
	assert.Equal(t, 4, len(headers), "Expected 4 packets: AbsStartTs, MetaParams, TestPacket, EOF")

	// Verify our test packet (index 2)
	testPacketIndex := 2
	assert.Equal(t, packetType, headers[testPacketIndex].Type)
	assert.Equal(t, direction, headers[testPacketIndex].Direction)
	assert.Equal(t, uint32(len(testPayload)), headers[testPacketIndex].PayloadLength)
	assert.InDelta(t, timestamp, headers[testPacketIndex].TimeStampUs, 1000) // Allow small time difference
	assert.Equal(t, testPayload, payloads[testPacketIndex])

	// Verify EOF packet (index 3)
	assert.Equal(t, file.PacketTypeEof, headers[3].Type)
	assert.Equal(t, uint32(0), headers[3].PayloadLength)
}

func Test_Write_SDP_In_Dump_File(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, nil, startTime, l, cfg)
	require.NoError(t, err)

	// Write SDP
	testSDP := "v=0\r\no=- 12345 2 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\n"
	err = writer.WriteSDP(testSDP)
	assert.NoError(t, err)

	// Close the file
	err = writer.Close()
	require.NoError(t, err)

	// Read back and verify
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	headers, payloads := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, SDP, EOF
	assert.Equal(t, 4, len(headers))

	// SDP packet at index 2
	sdpPacketIndex := 2
	assert.Equal(t, file.PacketTypeSdpString, headers[sdpPacketIndex].Type)
	assert.Equal(t, file.DirectionIn, headers[sdpPacketIndex].Direction)
	assert.Equal(t, []byte(testSDP), payloads[sdpPacketIndex])
}

func Test_Write_RTP_Packet_In_Dump_File(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, nil, startTime, l, cfg)
	require.NoError(t, err)

	// Write RTP packet
	rtpPacket := &rtp.Packet{
		Header:  rtp.Header{Version: 2, PayloadType: 96, SequenceNumber: 1234, Timestamp: 5678, SSRC: 0xdeadbeef},
		Payload: []byte("test rtp payload"),
	}
	err = writer.WriteRTP(rtpPacket)
	assert.NoError(t, err)

	// Close the file
	err = writer.Close()
	require.NoError(t, err)

	// Read back and verify
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	headers, payloads := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, RTP, EOF
	assert.Equal(t, 4, len(headers))

	// RTP packet at index 2
	rtpPacketIndex := 2
	assert.Equal(t, file.PacketTypeRtpRtcp, headers[rtpPacketIndex].Type)
	assert.Equal(t, file.DirectionIn, headers[rtpPacketIndex].Direction)

	// Marshal the original packet for comparison
	expectedRaw, err := rtpPacket.Marshal()
	require.NoError(t, err)
	assert.Equal(t, expectedRaw, payloads[rtpPacketIndex])
}

func Test_Write_RTCP_Packet_In_Dump_File(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, nil, startTime, l, cfg)
	require.NoError(t, err)

	// Write RTCP packet
	rtcpPacket := &rtcp.SenderReport{
		SSRC:        0x12345678,
		NTPTime:     0xdeadbeefcafebabe,
		RTPTime:     5678,
		PacketCount: 10,
		OctetCount:  100,
	}
	err = writer.WriteRTCP(rtcpPacket)
	assert.NoError(t, err)

	// Close the file
	err = writer.Close()
	require.NoError(t, err)

	// Read back and verify
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	headers, payloads := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, RTCP, EOF
	assert.Equal(t, 4, len(headers))

	// RTCP packet at index 2
	rtcpPacketIndex := 2
	assert.Equal(t, file.PacketTypeRtpRtcp, headers[rtcpPacketIndex].Type)
	assert.Equal(t, file.DirectionIn, headers[rtcpPacketIndex].Direction)

	// Marshal the original packet for comparison
	expectedRaw, err := rtcpPacket.Marshal()
	require.NoError(t, err)
	assert.Equal(t, expectedRaw, payloads[rtcpPacketIndex])
}

func Test_Write_Initial_Metadata_In_Dump_File(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	metadata := map[string]string{
		"participant": "test-participant",
		"track":       "audio-track",
		"trackType":   "audio",
	}

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, metadata, startTime, l, cfg)
	require.NoError(t, err)

	// Close the file
	err = writer.Close()
	require.NoError(t, err)

	// Read back and verify
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	headers, payloads := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, EOF
	assert.Equal(t, 3, len(headers))

	// First packet: Absolute start timestamp
	assert.Equal(t, file.PacketTypeAbsStartTs, headers[0].Type)
	var absStartData map[string]string
	err = json.Unmarshal(payloads[0], &absStartData)
	require.NoError(t, err)
	assert.Contains(t, absStartData, "abs_start_ts_ms")

	// Second packet: Metadata parameters
	assert.Equal(t, file.PacketTypeMetaParams, headers[1].Type)
	var metaParams map[string]string
	err = json.Unmarshal(payloads[1], &metaParams)
	require.NoError(t, err)
	assert.Equal(t, "test-participant", metaParams["participant"])
	assert.Equal(t, "audio-track", metaParams["track"])
	assert.Equal(t, "audio", metaParams["trackType"])
	assert.Equal(t, "RTCDumper Recording", metaParams["LIVEKIT"])
	assert.Contains(t, metaParams, "STARTTS")
	assert.Contains(t, metaParams, "sessionStartMs")
}

func Test_Get_Current_TimestampUs(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, nil, startTime, l, cfg)
	require.NoError(t, err)

	// First timestamp should be small
	ts1 := writer.CurrentTimestampUs()
	assert.Less(t, ts1, uint64(1000000)) // Less than 1 second

	// Sleep and check if timestamp increases
	time.Sleep(50 * time.Millisecond)
	ts2 := writer.CurrentTimestampUs()
	assert.Greater(t, ts2, ts1)

	// Clean up
	err = writer.Close()
	require.NoError(t, err)
}

func Test_Close_File_With_EOF(t *testing.T) {
	tempDir := setupTestOutputPath(t)
	cfg := createTestConfig(tempDir)
	startTime := time.Now()
	l := logger.GetLogger()

	writer, err := file.NewRTPWriter(TestRoomName, TestSessionId, TestFileName, nil, startTime, l, cfg)
	require.NoError(t, err)

	// Close the file (EOF is written automatically)
	timestamp := writer.CurrentTimestampUs()
	err = writer.Close()
	assert.NoError(t, err)

	// Verify file exists
	filePath := filepath.Join(tempDir, TestRoomName, TestSessionId, TestFileName)
	_, err = os.Stat(filePath)
	assert.NoError(t, err)

	// Read back and verify
	headers, _ := readDumpFile(t, filePath)

	// Expect 3 packets: AbsStartTs, MetaParams, EOF
	assert.Equal(t, 3, len(headers))

	// Last packet should be EOF
	lastIndex := len(headers) - 1
	assert.Equal(t, file.PacketTypeEof, headers[lastIndex].Type)
	assert.Equal(t, file.DirectionIn, headers[lastIndex].Direction)
	assert.Equal(t, uint32(0), headers[lastIndex].PayloadLength)
	assert.InDelta(t, timestamp, headers[lastIndex].TimeStampUs, 1000) // Allow small time difference due to execution

	// Writing after close should fail
	err = writer.WriteRTP(&rtp.Packet{Payload: []byte{0x01, 0x02}})
	assert.Error(t, err)
}

// Test_NewRTPWriter_Invalid_Mode_Fail
func Test_NewRTPWriter_Invalid_Mode_Fail(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "audio", // Wrong mode for RTPWriter
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	startTime := time.Now()

	writer, err := file.NewRTPWriter("test-room", "test-session", "test-file.dump", nil, startTime, log, cfg)
	assert.Error(t, err)
	assert.Nil(t, writer)
	assert.Equal(t, "output mode is not set to 'rtp'", err.Error())
}

// Test_RTPWriter_WriteRTP_Success
func Test_RTPWriter_WriteRTP_Success(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "rtp",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	startTime := time.Now()

	writer, err := file.NewRTPWriter("test-room", "test-session", "test-file.dump", nil, startTime, log, cfg)
	assert.NoError(t, err)

	pkt := &rtp.Packet{
		Header:  rtp.Header{SSRC: 12345, SequenceNumber: 1},
		Payload: []byte{0x01, 0x02},
	}
	err = writer.WriteRTP(pkt)
	assert.NoError(t, err)

	err = writer.Close()
	assert.NoError(t, err)
}

// Test_RTPWriter_WriteRTCP_Success
func Test_RTPWriter_WriteRTCP_Success(t *testing.T) {
	cfg := &config.Config{
		Output: config.OutputConfig{
			Mode: "rtp",
			Path: t.TempDir(),
		},
	}
	log := logger.GetLogger()
	startTime := time.Now()

	writer, err := file.NewRTPWriter("test-room", "test-session", "test-file.dump", nil, startTime, log, cfg)
	assert.NoError(t, err)

	rtcpPkt := &rtcp.SenderReport{
		SSRC: 12345,
	}
	err = writer.WriteRTCP(rtcpPkt)
	assert.NoError(t, err)

	err = writer.Close()
	assert.NoError(t, err)
}
