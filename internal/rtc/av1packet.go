package rtc

import (
	"errors"
	"fmt"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs/av1/obu"
)

// Common errors for AV1 packet handling
var (
	ErrShortPacket     = errors.New("packet too short")
	ErrInvalidOBUSize  = errors.New("invalid OBU size")
	ErrInvalidOBUCount = errors.New("invalid OBU count")
	ErrBufferOverflow  = errors.New("buffer overflow")
)

// AV1 RTP payload header bit masks and positions
const (
	av1ZMask = 0x80 // 1000 0000 - Continue flag (Z)
	av1YMask = 0x40 // 0100 0000 - Incomplete flag (Y)
	av1WMask = 0x30 // 0011 0000 - OBU count field (W)
	av1NMask = 0x08 // 0000 1000 - New frame flag (N)
	av1WPos  = 4    // Position of W field for bit shifting
)

// AV1Packet handles AV1 RTP packet depacketization according to RFC 8606.
// It implements the rtp.Depacketizer interface for use with WebRTC.
type AV1Packet struct {
	// buffer holds incomplete OBU fragments across packets
	buffer []byte

	// Header flags from the AV1 Aggregation Header
	Z, Y, N bool // Continue, Incomplete, New frame flags
}

// Unmarshal parses an AV1 RTP payload and returns the reconstructed OBU data.
// It handles packet fragmentation, validates OBU structure, and filters
// unsupported OBU types according to the AV1 RTP specification.
func (p *AV1Packet) Unmarshal(payload []byte) ([]byte, error) {
	if len(payload) <= 1 {
		return nil, fmt.Errorf("%w: payload length %d", ErrShortPacket, len(payload))
	}

	// Parse AV1 aggregation header
	if err := p.parseHeader(payload[0]); err != nil {
		return nil, err
	}

	// Handle new frame indication
	if p.N {
		p.buffer = nil
	}

	// Clear buffer if not continuing previous packet
	if !p.Z && len(p.buffer) > 0 {
		p.buffer = nil
	}

	return p.processOBUs(payload[1:])
}

// parseHeader extracts flags from the AV1 aggregation header
func (p *AV1Packet) parseHeader(header byte) error {
	p.Z = (header & av1ZMask) != 0
	p.Y = (header & av1YMask) != 0
	p.N = (header & av1NMask) != 0
	return nil
}

// processOBUs iterates through OBUs in the payload and reconstructs the bitstream
func (p *AV1Packet) processOBUs(payload []byte) ([]byte, error) {
	// Extract OBU count from the first byte (W field)
	obuCount := int((payload[0] & av1WMask) >> av1WPos)
	result := make([]byte, 0)
	
	offset := 1
	obuIndex := 0

	for offset < len(payload) {
		isFirst := obuIndex == 0
		isLast := obuCount != 0 && obuIndex == obuCount-1

		// Determine OBU length
		length, _, err := p.getOBULength(payload, offset, obuCount, isLast)
		if err != nil {
			return nil, err
		}

		// Validate bounds
		if offset+length > len(payload) {
			return nil, fmt.Errorf("%w: OBU size %d + offset %d exceeds payload length %d",
				ErrBufferOverflow, length, offset, len(payload))
		}

		// Extract or reconstruct OBU data
		obuData, err := p.extractOBUData(payload, offset, length, isFirst)
		if err != nil {
			return nil, err
		}

		offset += length

		// Handle incomplete OBU
		if isLast && p.Y {
			p.buffer = make([]byte, len(obuData))
			copy(p.buffer, obuData)
			break
		}

		// Process complete OBU
		if len(obuData) > 0 {
			processedOBU, err := p.processOBU(obuData)
			if err != nil {
				return nil, err
			}
			result = append(result, processedOBU...)
		}

		if isLast {
			break
		}
		obuIndex++
	}

	// Validate OBU count
	if obuCount != 0 && obuIndex != obuCount-1 {
		return nil, fmt.Errorf("%w: expected %d OBUs, found %d", 
			ErrInvalidOBUCount, obuCount, obuIndex+1)
	}

	return result, nil
}

// getOBULength determines the length of the current OBU
func (p *AV1Packet) getOBULength(payload []byte, offset, obuCount int, isLast bool) (int, int, error) {
	if obuCount == 0 || !isLast {
		// Read length field
		obuSize, lengthBytes, err := obu.ReadLeb128(payload[offset:])
		if err != nil {
			return 0, 0, fmt.Errorf("failed to read OBU length: %w", err)
		}
		return int(obuSize), int(lengthBytes), nil
	}
	
	// Last OBU: length = remaining payload
	return len(payload) - offset, 0, nil
}

// extractOBUData extracts or reconstructs OBU data, handling fragmentation
func (p *AV1Packet) extractOBUData(payload []byte, offset, length int, isFirst bool) ([]byte, error) {
	if isFirst && p.Z {
		// Handle fragmented OBU
		if len(p.buffer) == 0 {
			return nil, nil // Drop incomplete fragment
		}
		
		// Reconstruct complete OBU
		result := make([]byte, len(p.buffer)+length)
		copy(result, p.buffer)
		copy(result[len(p.buffer):], payload[offset:offset+length])
		p.buffer = nil
		return result, nil
	}
	
	return payload[offset : offset+length], nil
}

// processOBU processes a single OBU, filtering unsupported types and handling size fields
func (p *AV1Packet) processOBU(obuData []byte) ([]byte, error) {
	// Parse OBU header
	header, err := obu.ParseOBUHeader(obuData)
	if err != nil {
		return nil, fmt.Errorf("failed to parse OBU header: %w", err)
	}

	// Filter unsupported OBU types according to AV1 RTP spec
	if header.Type == obu.OBUTemporalDelimiter || header.Type == obu.OBUTileList {
		return nil, nil
	}

	// Handle size field if present
	if header.HasSizeField {
		return p.handleOBUWithSize(obuData, header)
	}
	
	// Add size field for RTP compatibility
	return p.addSizeField(obuData, header), nil
}

// handleOBUWithSize processes OBU that already has a size field
func (p *AV1Packet) handleOBUWithSize(obuData []byte, header *obu.Header) ([]byte, error) {
	obuSize, sizeBytes, err := obu.ReadLeb128(obuData[header.Size():])
	if err != nil {
		return nil, fmt.Errorf("failed to read OBU size field: %w", err)
	}

	// Validate size field
	expectedSize := header.Size() + int(obuSize) + int(sizeBytes)
	if len(obuData) != expectedSize {
		return nil, fmt.Errorf("%w: OBU size %d does not match calculated size %d",
			ErrInvalidOBUSize, len(obuData), expectedSize)
	}

	return obuData, nil
}

// addSizeField adds a size field to OBU for RTP compatibility
func (p *AV1Packet) addSizeField(obuData []byte, header *obu.Header) []byte {
	result := make([]byte, 0, len(obuData)+10) // Pre-allocate with extra space for size field
	
	// Add header with size field enabled
	header.HasSizeField = true
	result = append(result, header.Marshal()...)
	
	// Add size field
	payloadSize := len(obuData) - header.Size()
	result = append(result, obu.WriteToLeb128(uint(payloadSize))...)
	
	// Add payload
	result = append(result, obuData[header.Size():]...)
	
	return result
}

// IsPartitionHead checks if the packet is the start of an AV1 frame
func (p *AV1Packet) IsPartitionHead(payload []byte) bool {
	if len(payload) == 0 {
		return false
	}
	return (payload[0] & av1ZMask) == 0
}

// IsPartitionTail checks if the packet is the end of an AV1 frame
func (p *AV1Packet) IsPartitionTail(marker bool, payload []byte) bool {
	return marker
}

// Ensure interface compliance
var _ rtp.Depacketizer = (*AV1Packet)(nil)
