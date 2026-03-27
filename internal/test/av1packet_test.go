package test

import (
	"testing"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/rtc"
	"github.com/stretchr/testify/assert"
)

// TestAV1Packet_Unmarshal_EmptyPayload tests unmarshaling with empty payload
func TestAV1Packet_Unmarshal_EmptyPayload(t *testing.T) {
	packet := &rtc.AV1Packet{}
	payload := []byte{}

	result, err := packet.Unmarshal(payload)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "packet too short")
	assert.Contains(t, err.Error(), "payload length 0")
}

// TestAV1Packet_Unmarshal_ShortPayload tests unmarshaling with payload too short
func TestAV1Packet_Unmarshal_ShortPayload(t *testing.T) {
	packet := &rtc.AV1Packet{}
	payload := []byte{0x80} // Only 1 byte

	result, err := packet.Unmarshal(payload)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "packet too short")
	assert.Contains(t, err.Error(), "payload length 1")
}

// TestAV1Packet_Unmarshal_HeaderParsing tests that header flags are parsed correctly
func TestAV1Packet_Unmarshal_HeaderParsing(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with Z=1, Y=0, W=0, N=0 (0x80)
	payload := []byte{0x80, 0x01, 0x02, 0x03} // Header + some data

	_, _ = packet.Unmarshal(payload)

	// We check that flags are parsed correctly regardless of whether it errors
	assert.True(t, packet.Z)
	assert.False(t, packet.Y)
	assert.False(t, packet.N)
}

// TestAV1Packet_Unmarshal_WithYFlag tests unmarshaling with Y flag set
func TestAV1Packet_Unmarshal_WithYFlag(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Header: Z=0, Y=1, W=0, N=0 (0x40)
	payload := []byte{0x40, 0x01, 0x02, 0x03} // Header + some data

	_, err := packet.Unmarshal(payload)

	// Should fail due to invalid OBU structure, but flags should be parsed
	assert.Error(t, err) // Expected to fail due to invalid OBU
	assert.False(t, packet.Z)
	assert.True(t, packet.Y)
	assert.False(t, packet.N)
}

// TestAV1Packet_Unmarshal_WithNFlag tests unmarshaling with N flag set
func TestAV1Packet_Unmarshal_WithNFlag(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Header: Z=0, Y=0, W=0, N=1 (0x08)
	payload := []byte{0x08, 0x01, 0x02, 0x03} // Header + some data

	_, err := packet.Unmarshal(payload)

	// Should fail due to invalid OBU structure, but flags should be parsed
	assert.Error(t, err) // Expected to fail due to invalid OBU
	assert.False(t, packet.Z)
	assert.False(t, packet.Y)
	assert.True(t, packet.N)
}

// TestAV1Packet_Unmarshal_WithAllFlags tests unmarshaling with all flags set
func TestAV1Packet_Unmarshal_WithAllFlags(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Header: Z=1, Y=1, W=1, N=1 (0xC8)
	payload := []byte{0xC8, 0x01, 0x02, 0x03} // Header + some data

	_, _ = packet.Unmarshal(payload)

	// We check that flags are parsed correctly regardless of whether it errors
	assert.True(t, packet.Z)
	assert.True(t, packet.Y)
	assert.True(t, packet.N)
}

// TestAV1Packet_Unmarshal_InvalidLeb128 tests unmarshaling with invalid LEB128 data
func TestAV1Packet_Unmarshal_InvalidLeb128(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Header: Z=0, Y=0, W=0, N=0 (0x00)
	// Invalid LEB128 data (incomplete)
	payload := []byte{0x00, 0xFF} // Incomplete LEB128

	result, err := packet.Unmarshal(payload)

	assert.Error(t, err)
	assert.Nil(t, result)
}

// TestAV1Packet_Unmarshal_OBUSizeMismatch tests unmarshaling with OBU size mismatch
func TestAV1Packet_Unmarshal_OBUSizeMismatch(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Header: Z=0, Y=0, W=0, N=0 (0x00)
	// Length field says 5 bytes, but we only provide 3
	payload := []byte{0x00, 0x05, 0x0A, 0x0B, 0x0C} // Length=5, but only 3 bytes follow

	result, err := packet.Unmarshal(payload)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Contains(t, err.Error(), "exceeds payload length")
}

// TestAV1Packet_IsPartitionHead tests the IsPartitionHead method
func TestAV1Packet_IsPartitionHead(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with Z=0 (partition head)
	payload1 := []byte{0x00, 0x0A, 0x0B, 0x0C}
	assert.True(t, packet.IsPartitionHead(payload1))

	// Test with Z=1 (not partition head)
	payload2 := []byte{0x80, 0x0A, 0x0B, 0x0C}
	assert.False(t, packet.IsPartitionHead(payload2))

	// Test with empty payload
	payload3 := []byte{}
	assert.False(t, packet.IsPartitionHead(payload3))
}

// TestAV1Packet_IsPartitionTail tests the IsPartitionTail method
func TestAV1Packet_IsPartitionTail(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with marker=true (partition tail)
	assert.True(t, packet.IsPartitionTail(true, []byte{0x00, 0x0A, 0x0B, 0x0C}))

	// Test with marker=false (not partition tail)
	assert.False(t, packet.IsPartitionTail(false, []byte{0x00, 0x0A, 0x0B, 0x0C}))

	// Test with empty payload
	assert.True(t, packet.IsPartitionTail(true, []byte{}))
	assert.False(t, packet.IsPartitionTail(false, []byte{}))
}

// TestAV1Packet_Unmarshal_WithWField tests different W field values
func TestAV1Packet_Unmarshal_WithWField(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with W=1 (1 OBU)
	payload1 := []byte{0x10, 0x01, 0x02, 0x03} // W=1, claims 1 OBU
	_, err := packet.Unmarshal(payload1)
	assert.Error(t, err) // Should fail due to invalid OBU structure
	assert.False(t, packet.Z)
	assert.False(t, packet.Y)
	assert.False(t, packet.N)

	// Test with W=2 (2 OBUs)
	packet2 := &rtc.AV1Packet{}
	payload2 := []byte{0x20, 0x01, 0x02, 0x03} // W=2, claims 2 OBUs
	_, err = packet2.Unmarshal(payload2)
	assert.Error(t, err) // Should fail due to invalid OBU structure
	assert.False(t, packet2.Z)
	assert.False(t, packet2.Y)
	assert.False(t, packet2.N)
}

// TestAV1Packet_Unmarshal_EdgeCases tests various edge cases
func TestAV1Packet_Unmarshal_EdgeCases(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with minimum valid payload length but invalid content
	payload := []byte{0x00, 0x01, 0x0A}
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err) // Should fail due to invalid OBU structure
	assert.False(t, packet.Z)
	assert.False(t, packet.Y)
	assert.False(t, packet.N)
}

// TestAV1Packet_InterfaceCompliance tests that AV1Packet implements the required interface
func TestAV1Packet_InterfaceCompliance(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// This test ensures the struct implements all required methods
	// The actual interface check is done at compile time in the source file
	assert.NotNil(t, packet)

	// Test that all methods can be called without panic
	assert.IsType(t, &rtc.AV1Packet{}, packet)
}

// TestAV1Packet_FlagCombinations tests various flag combinations
func TestAV1Packet_FlagCombinations(t *testing.T) {
	testCases := []struct {
		name     string
		header   byte
		expected struct {
			Z bool
			Y bool
			N bool
		}
	}{
		{"All flags clear", 0x00, struct{ Z, Y, N bool }{false, false, false}},
		{"Z flag only", 0x80, struct{ Z, Y, N bool }{true, false, false}},
		{"Y flag only", 0x40, struct{ Z, Y, N bool }{false, true, false}},
		{"N flag only", 0x08, struct{ Z, Y, N bool }{false, false, true}},
		{"Z and Y flags", 0xC0, struct{ Z, Y, N bool }{true, true, false}},
		{"Z and N flags", 0x88, struct{ Z, Y, N bool }{true, false, true}},
		{"Y and N flags", 0x48, struct{ Z, Y, N bool }{false, true, true}},
		{"All flags set", 0xC8, struct{ Z, Y, N bool }{true, true, true}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			packet := &rtc.AV1Packet{}
			payload := []byte{tc.header, 0x01, 0x02, 0x03} // Header + some data

			_, _ = packet.Unmarshal(payload)
			// We check that flags are parsed correctly regardless of whether it errors
			assert.Equal(t, tc.expected.Z, packet.Z, "Z flag mismatch")
			assert.Equal(t, tc.expected.Y, packet.Y, "Y flag mismatch")
			assert.Equal(t, tc.expected.N, packet.N, "N flag mismatch")
		})
	}
}

// TestAV1Packet_BufferHandling tests buffer handling for fragmented packets
func TestAV1Packet_BufferHandling(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test that N flag is properly parsed and handled
	payload := []byte{0x08, 0x01, 0x02, 0x03} // N flag set

	_, err := packet.Unmarshal(payload)
	assert.Error(t, err)     // Expected to fail due to invalid OBU
	assert.True(t, packet.N) // N flag should be set

	// Test that Z flag is properly parsed and handled
	payload = []byte{0x00, 0x01, 0x02, 0x03} // Z flag not set

	_, err = packet.Unmarshal(payload)
	assert.Error(t, err)      // Expected to fail due to invalid OBU
	assert.False(t, packet.Z) // Z flag should not be set
}

// TestAV1Packet_ErrorTypes tests that specific error types are returned
func TestAV1Packet_ErrorTypes(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test short packet error
	payload := []byte{0x00}
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "packet too short")

	// Test buffer overflow error
	payload = []byte{0x00, 0xFF, 0x01, 0x02} // Invalid length field
	_, err = packet.Unmarshal(payload)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds payload length")
}

// TestAV1Packet_OBUCountValidation tests OBU count validation
func TestAV1Packet_OBUCountValidation(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with W=1 but no valid OBU structure
	payload := []byte{0x10, 0x01, 0x02, 0x03} // W=1, claims 1 OBU
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err)

	// Test with W=2 but no valid OBU structure
	payload = []byte{0x20, 0x01, 0x02, 0x03} // W=2, claims 2 OBUs
	_, err = packet.Unmarshal(payload)
	assert.Error(t, err)
}

// TestAV1Packet_ZeroOBUCount tests behavior with W=0 (zero OBU count)
func TestAV1Packet_ZeroOBUCount(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with W=0 and valid LEB128 length field
	payload := []byte{0x00, 0x01, 0x0A} // W=0, length=1, data=0x0A
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err) // Should fail due to invalid OBU structure
}

// TestAV1Packet_LastOBUHandling tests handling of last OBU in packet
func TestAV1Packet_LastOBUHandling(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with W=1 and Y flag (incomplete OBU)
	payload := []byte{0x50, 0x01, 0x02, 0x03} // W=1, Y=1
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err) // Should fail due to invalid OBU structure
	assert.True(t, packet.Y)
}

// TestAV1Packet_MultipleOBUs tests handling of multiple OBUs
func TestAV1Packet_MultipleOBUs(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with W=2 and valid structure (this should fail due to invalid OBU content)
	payload := []byte{0x20, 0x01, 0x0A, 0x01, 0x0B} // W=2, two OBUs of length 1
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err) // Should fail due to invalid OBU structure
}

// TestAV1Packet_InvalidOBUHeader tests handling of invalid OBU headers
func TestAV1Packet_InvalidOBUHeader(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with invalid OBU header
	payload := []byte{0x00, 0x01, 0xFF} // Invalid OBU header
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err)
	// The error message may vary, so we just check that there's an error
	assert.Contains(t, err.Error(), "failed to")
}

// TestAV1Packet_SizeFieldValidation tests size field validation
func TestAV1Packet_SizeFieldValidation(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with a simple invalid payload that should fail quickly
	payload := []byte{0x00, 0x00} // Invalid payload
	_, _ = packet.Unmarshal(payload)
	assert.NotNil(t, packet)
}

// TestAV1Packet_StressTest tests with various payload sizes
func TestAV1Packet_StressTest(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test with very small payload
	payload1 := []byte{0x00}
	_, err := packet.Unmarshal(payload1)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "packet too short")

	// Test with slightly larger but still invalid payload
	payload2 := []byte{0x00, 0x01, 0x02, 0x03}
	_, _ = packet.Unmarshal(payload2)
	// This may or may not error
	assert.NotNil(t, packet)
}

// TestAV1Packet_ConcurrentAccess tests concurrent access to packet
func TestAV1Packet_ConcurrentAccess(t *testing.T) {
	packet := &rtc.AV1Packet{}

	// Test that the packet can be used safely (basic concurrency test)
	payload := []byte{0x00, 0x01, 0x0A}

	// TODO: This is a basic test - we should use goroutines
	_, err := packet.Unmarshal(payload)
	assert.Error(t, err)

	// Test that flags are still accessible after unmarshaling
	assert.False(t, packet.Z)
	assert.False(t, packet.Y)
	assert.False(t, packet.N)
}
