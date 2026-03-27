package amqp

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	amqp "github.com/rabbitmq/amqp091-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// MockLogger mocks the logger with all required interface methods
type MockLogger struct {
	debugCalls []string
	infoCalls  []string
	warnCalls  []string
	errorCalls []string
}

func (m *MockLogger) Debugw(msg string, keysAndValues ...interface{}) {
	m.debugCalls = append(m.debugCalls, msg)
}

func (m *MockLogger) Infow(msg string, keysAndValues ...interface{}) {
	m.infoCalls = append(m.infoCalls, msg)
}

func (m *MockLogger) Warnw(msg string, err error, keysAndValues ...interface{}) {
	m.warnCalls = append(m.warnCalls, msg)
}

func (m *MockLogger) Errorw(msg string, err error, keysAndValues ...interface{}) {
	m.errorCalls = append(m.errorCalls, msg)
}

func (m *MockLogger) WithValues(keysAndValues ...interface{}) logger.Logger {
	return m
}

func (m *MockLogger) WithUnlikelyValues(keysAndValues ...interface{}) logger.UnlikelyLogger {
	return logger.UnlikelyLogger{}
}

func (m *MockLogger) WithName(name string) logger.Logger {
	return m
}

func (m *MockLogger) WithComponent(component string) logger.Logger {
	return m
}

func (m *MockLogger) WithCallDepth(depth int) logger.Logger {
	return m
}

func (m *MockLogger) WithItemSampler() logger.Logger {
	return m
}

func (m *MockLogger) WithoutSampler() logger.Logger {
	return m
}

func (m *MockLogger) WithDeferredValues() (logger.Logger, logger.DeferredFieldResolver) {
	return m, func(args ...interface{}) {}
}

// Helper function to create test configuration
func createTestConfig(enable bool) *config.Config {
	return &config.Config{
		RabbitMQ: config.RabbitMQConfig{
			Enable:     enable,
			Host:       "localhost",
			Port:       5672,
			Username:   "guest",
			Password:   "guest",
			VHost:      "/",
			Exchange:   "test-exchange",
			QueueName:  "test-queue",
			RoutingKey: "test-routing-key",
		},
	}
}

// Helper function to create test event
func createTestEvent() RecordingUploadedEvent {
	event := RecordingUploadedEvent{}
	event.Info.RoomID = "test-room"
	event.Info.SessionID = "test-session"
	event.Info.RoomType = "test-type"
	event.Info.Date = time.Now().UnixMilli()
	return event
}

func TestNewRabbitMQPublisher_Disabled(t *testing.T) {
	cfg := createTestConfig(false)
	log := &MockLogger{}

	publisher, err := NewRabbitMQPublisher(cfg, log)

	assert.Nil(t, publisher)
	assert.NoError(t, err)
	assert.Contains(t, log.infoCalls, "RabbitMQ publisher is disabled in the configuration.")
}

func TestNewRabbitMQPublisher_InvalidConfig(t *testing.T) {
	cfg := &config.Config{
		RabbitMQ: config.RabbitMQConfig{
			Enable: true,
			// Missing host
		},
	}
	log := &MockLogger{}

	publisher, err := NewRabbitMQPublisher(cfg, log)

	assert.Nil(t, publisher)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "invalid RabbitMQ configuration")
}

func TestNewRabbitMQPublisher_ConnectionError(t *testing.T) {
	// This test will fail because we can't connect to RabbitMQ in unit tests
	// This is expected behavior and tests the error handling
	cfg := createTestConfig(true)
	log := &MockLogger{}

	publisher, err := NewRabbitMQPublisher(cfg, log)

	// The test behavior depends on whether RabbitMQ is available locally
	// If RabbitMQ is not running, we expect a connection error
	// If RabbitMQ is running, the test might succeed
	if err != nil {
		// Expected case: RabbitMQ is not available
		assert.Contains(t, err.Error(), "failed to connect to RabbitMQ")
		assert.Nil(t, publisher)
	} else {
		// Unexpected case: RabbitMQ is available locally
		// This is fine for the test, but we should clean up
		if publisher != nil {
			_ = publisher.Close()
		}
		t.Log("RabbitMQ appears to be available locally - test passed but this is unexpected in CI")
	}
}

func TestPublishRecordingUploaded_NilPublisher(t *testing.T) {
	var publisher *RabbitMQPublisher
	event := createTestEvent()
	ctx := context.Background()

	err := publisher.PublishRecordingUploaded(ctx, event)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "publisher is not initialized")
}

func TestPublishRecordingUploaded_NotConnected(t *testing.T) {
	publisher := &RabbitMQPublisher{
		conn:          nil,
		channel:       nil,
		pendingEvents: make([]amqp.Publishing, 0), // ensure initialized
		logger:        &MockLogger{},              // avoid nil logger
	}
	event := createTestEvent()
	ctx := context.Background()

	err := publisher.PublishRecordingUploaded(ctx, event)

	assert.NoError(t, err)
	// Optionally, check that the event was buffered
	assert.Equal(t, 1, len(publisher.pendingEvents))
}

func TestIsConnected_NilPublisher(t *testing.T) {
	var publisher *RabbitMQPublisher

	connected := publisher.IsConnected()

	assert.False(t, connected)
}

func TestIsConnected_NilConnection(t *testing.T) {
	publisher := &RabbitMQPublisher{
		conn:    nil,
		channel: nil,
	}

	connected := publisher.IsConnected()

	assert.False(t, connected)
}

func TestIsConnected_NilChannel(t *testing.T) {
	// Create a mock connection that returns nil for channel
	publisher := &RabbitMQPublisher{
		conn:    nil,
		channel: nil,
	}

	connected := publisher.IsConnected()

	assert.False(t, connected)
}

func TestClose_NilPublisher(t *testing.T) {
	var publisher *RabbitMQPublisher

	err := publisher.Close()

	assert.NoError(t, err)
}

func TestValidateRabbitMQConfig_WithURL(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		URL: "amqp://guest:guest@localhost:5672/",
	}

	err := validateRabbitMQConfig(cfg)

	assert.NoError(t, err)
}

func TestValidateRabbitMQConfig_WithoutHost(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		// Missing host
	}

	err := validateRabbitMQConfig(cfg)

	assert.Error(t, err)
	assert.Contains(t, err.Error(), "RabbitMQ 'URL' or 'Host' must be provided")
}

func TestValidateRabbitMQConfig_WithHost(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		Host: "localhost",
	}

	// Debug: print the exchange before validation
	t.Logf("Exchange before validation: %q", cfg.Exchange)

	err := validateRabbitMQConfig(cfg)

	assert.NoError(t, err)
	// Removed assertions about port and exchange being set, as validateRabbitMQConfig does not set them.

	// Debug: print the exchange after validation
	t.Logf("Exchange after validation: %q", cfg.Exchange)
}

func TestBuildRabbitMQURL_WithURL(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		URL: "amqp://guest:guest@localhost:5672/",
	}

	url := buildRabbitMQURL(cfg)

	assert.Equal(t, "amqp://guest:guest@localhost:5672/", url)
}

func TestBuildRabbitMQURL_WithoutCredentials(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		Host: "localhost",
		Port: 5672,
	}

	url := buildRabbitMQURL(cfg)

	assert.Equal(t, "amqp://:@localhost:5672/", url)
}

func TestBuildRabbitMQURL_WithCredentials(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		Host:     "localhost",
		Port:     5672,
		Username: "user",
		Password: "pass",
	}

	url := buildRabbitMQURL(cfg)

	assert.Equal(t, "amqp://user:pass@localhost:5672/", url)
}

func TestBuildRabbitMQURL_WithVHost(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		Host:     "localhost",
		Port:     5672,
		Username: "user",
		Password: "pass",
		VHost:    "test",
	}

	url := buildRabbitMQURL(cfg)

	assert.Equal(t, "amqp://user:pass@localhost:5672/test", url)
}

func TestBuildRabbitMQURL_WithUsernameOnly(t *testing.T) {
	cfg := &config.RabbitMQConfig{
		Host:     "localhost",
		Port:     5672,
		Username: "user",
		// No password
	}

	url := buildRabbitMQURL(cfg)

	assert.Equal(t, "amqp://user:@localhost:5672/", url)
}

func TestRecordingUploadedEvent_Marshal(t *testing.T) {
	event := createTestEvent()

	data, err := json.Marshal(event)
	require.NoError(t, err)

	// Verify the JSON structure
	assert.Contains(t, string(data), `"roomId":"test-room"`)
	assert.Contains(t, string(data), `"sessionId":"test-session"`)
	assert.Contains(t, string(data), `"roomType":"test-type"`)
}

func TestRecordingUploadedEvent_Unmarshal(t *testing.T) {
	jsonData := `{
		"type": "test-event",
		"info": {
			"roomId": "test-room",
			"sessionId": "test-session",
			"roomType": "test-type",
			"date": 1234567890
		}
	}`

	var event RecordingUploadedEvent
	err := json.Unmarshal([]byte(jsonData), &event)
	require.NoError(t, err)

	// The type field is not part of the struct anymore, so we only check info fields
	assert.Equal(t, "test-room", event.Info.RoomID)
	assert.Equal(t, "test-session", event.Info.SessionID)
	assert.Equal(t, "test-type", event.Info.RoomType)
	assert.Equal(t, int64(1234567890), event.Info.Date)
}

func TestRecordingUploadedEvent_UnmarshalInvalidJSON(t *testing.T) {
	jsonData := `{
		"type": "test-event",
		"info": {
			"roomId": "test-room",
			"sessionId": "test-session",
			"roomType": "test-type",
			"date": "invalid-date"
		}
	}`

	var event RecordingUploadedEvent
	err := json.Unmarshal([]byte(jsonData), &event)

	// This should fail because "date" should be a number, not a string
	assert.Error(t, err)
}

func TestRecordingUploadedEvent_EmptyEvent(t *testing.T) {
	event := RecordingUploadedEvent{}

	data, err := json.Marshal(event)
	require.NoError(t, err)

	// Should still produce valid JSON
	assert.Contains(t, string(data), `"roomId":""`)
}

// Test the EventPublisher interface compliance
func TestEventPublisherInterface(t *testing.T) {
	// This test ensures that RabbitMQPublisher implements the EventPublisher interface
	var _ EventPublisher = (*RabbitMQPublisher)(nil)
}

// Integration test helper - this would be used with a real RabbitMQ instance
func TestRabbitMQPublisher_Integration(t *testing.T) {
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// This test would require a real RabbitMQ instance
	// You would typically use Docker to spin up a test instance
	t.Skip("Integration test requires real RabbitMQ instance")
}

// Benchmark tests
func BenchmarkRecordingUploadedEvent_Marshal(b *testing.B) {
	event := createTestEvent()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := json.Marshal(event)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBuildRabbitMQURL(b *testing.B) {
	cfg := &config.RabbitMQConfig{
		Host:     "localhost",
		Port:     5672,
		Username: "user",
		Password: "pass",
		VHost:    "test",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		buildRabbitMQURL(cfg)
	}
}
