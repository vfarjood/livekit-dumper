package file

const (
	PacketTypeRtpRtcp    uint32 = 0
	PacketTypeSdpString  uint32 = 1
	PacketTypeMetaParams uint32 = 2
	PacketTypeAbsStartTs uint32 = 3
	PacketTypeEof        uint32 = 4

	DirectionIn  uint32 = 0
	DirectionOut uint32 = 1
)

type RTCDumpHeader struct {
	Version       uint32
	PayloadLength uint32
	TimeStampUs   uint64
	Type          uint32
	Direction     uint32
}

// Constants for modes and extensions
const (
	ModeRTP   = "rtp"
	ModeAudio = "audio"
	ModeVideo = "video"

	ExtRTP  = ".dump"
	ExtOpus = ".ogg"
	ExtH264 = ".h264"
	ExtVP8  = ".vp8"
	ExtVP9  = ".vp9"
	ExtAV1  = ".av1"
)
