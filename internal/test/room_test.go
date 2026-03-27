package test

// import (
// 	"os"
// 	"path/filepath"
// 	"testing"

// 	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
// 	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
// 	"github.com/livekit/protocol/logger"
// 	"github.com/stretchr/testify/assert"
// )

// // Test_NewLivekitRoom_Success
// func Test_NewLivekitRoom_Success(t *testing.T) {
//     cfg := &config.Config{Output: config.OutputConfig{Mode: "rtp"}}
//     log := logger.GetLogger()
//     mockS3Uploader := &MockS3Uploader{Reachable: false}

//     r := room.NewLivekitRoom("test-room", "test-session", nil, mockS3Uploader, cfg, log)
//     assert.NotNil(t, r, "NewLivekitRoom returned nil")
// }

// // Test_LivekitRoom_Disconnect
// func Test_LivekitRoom_Disconnect(t *testing.T) {
//     cfg := &config.Config{Output: config.OutputConfig{Mode: "rtp"}}
//     log := logger.GetLogger()
//     mockS3Uploader := &MockS3Uploader{Reachable: false}

//     r := room.NewLivekitRoom("test-room", "test-session", nil, mockS3Uploader, cfg, log)

//     // Create a temporary file for testing (though not uploaded in this case)
//     dir := t.TempDir()
//     filePath := filepath.Join(dir, "test-file.dump")
//     err := os.WriteFile(filePath, []byte("test"), 0644)
//     assert.NoError(t, err, "Failed to create test file")

//     err = r.Disconnect()
//     assert.NoError(t, err, "Failed to disconnect from room")

//     // Since S3 is not enabled, uploader shouldn’t be called
//     assert.False(t, mockS3Uploader.UploadFileCalled, "UploadFile should not be called without S3 enabled")
// }

// // Test_LivekitRoom_UploadToS3_Success
// func Test_LivekitRoom_UploadToS3_Success(t *testing.T) {
//     cfg := &config.Config{
//         Output: config.OutputConfig{
//             Mode: "rtp",
//             S3:   config.S3Config{Enable: true},
//             Path: t.TempDir(),
//         },
//     }
//     log := logger.GetLogger()
//     mockS3Uploader := &MockS3Uploader{Reachable: true}

//     r := room.NewLivekitRoom("test-room", "test-session", nil, mockS3Uploader, cfg, log)

//     // Create a temporary file for testing
//     dir := filepath.Join(cfg.Output.Path, "test-room")
//     err := os.MkdirAll(dir, 0755)
//     assert.NoError(t, err, "Failed to create directory")
//     filePath := filepath.Join(dir, "test-file.dump")
//     err = os.WriteFile(filePath, []byte("test"), 0644)
//     assert.NoError(t, err, "Failed to create test file")

//     err = r.UploadToS3(dir)
//     assert.NoError(t, err, "uploadToS3 failed")
//     assert.True(t, mockS3Uploader.UploadFileCalled, "S3 UploadFile was not called")
// }
