package amqp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	// rabbitMQPublishTimeout defines the maximum time to wait for a publish confirmation.
	rabbitMQPublishTimeout = 5 * time.Second
	// defaultExchange is used if no exchange is provided in the config.
	defaultExchange = "bandyerExchange"
	// defaultQueueName is used if no queue name is provided in the config.
	defaultQueueName = "livekit-dumper-recordings"
)

// --- Interfaces and Structs ---

// EventPublisher defines the interface for publishing events.
// This follows the Dependency Inversion Principle, allowing for easy mocking and testing.
type EventPublisher interface {
	PublishRecordingUploaded(ctx context.Context, event RecordingUploadedEvent) error
	IsConnected() bool
	Close() error
}

// RecordingUploadedEvent represents the event data when a recording is uploaded.
type RecordingUploadedEvent struct {
	Info struct {
		RoomID    string `json:"roomId"`
		SessionID string `json:"sessionId"`
		RoomType  string `json:"roomType"`
		Date      int64  `json:"date"`
	} `json:"info"`
}

// RabbitMQPublisher implements EventPublisher for RabbitMQ with automatic reconnection and message buffering.
type RabbitMQPublisher struct {
	config  *config.RabbitMQConfig
	logger  logger.Logger
	connURL string

	// Concurrency and state management
	mu          sync.RWMutex
	conn        *amqp.Connection
	channel     *amqp.Channel
	isConnected bool
	stopCh      chan struct{} // Signals the connection handler to stop
	wg          sync.WaitGroup

	// In-memory buffer for messages that fail to publish due to disconnection.
	// NOTE: For ultimate reliability, consider replacing this with a persistent queue on disk
	// (e.g., using BoltDB, BadgerDB, or even a simple append-only file).
	pendingEvents []amqp.Publishing
	pendingMu     sync.Mutex
}

// NewRabbitMQPublisher creates a new RabbitMQ publisher.
func NewRabbitMQPublisher(cfg *config.Config, log logger.Logger) (EventPublisher, error) {
	if !cfg.RabbitMQ.Enable {
		log.Infow("RabbitMQ publisher is disabled in the configuration.")
		return nil, nil // Return a nil interface, the caller should handle this.
	}

	if err := validateRabbitMQConfig(&cfg.RabbitMQ); err != nil {
		return nil, fmt.Errorf("invalid RabbitMQ configuration: %w", err)
	}

	publisher := &RabbitMQPublisher{
		config:  &cfg.RabbitMQ,
		logger:  log,
		connURL: buildRabbitMQURL(&cfg.RabbitMQ),
		stopCh:  make(chan struct{}),
	}

	// Start the connection and publishing manager in the background.
	publisher.wg.Add(1)
	go publisher.handleConnection()

	return publisher, nil
}

// --- Core Connection and Publishing Logic ---

// handleConnection is a long-running goroutine that manages the RabbitMQ connection lifecycle.
// It handles initial connection, session setup, and automatic reconnection.
func (p *RabbitMQPublisher) handleConnection() {
	defer p.wg.Done()

	p.logger.Infow("Starting RabbitMQ connection handler...")

	for {
		select {
		case <-p.stopCh:
			p.logger.Infow("Stopping RabbitMQ connection handler.")
			return
		default:
		}

		// Attempt to connect.
		err := p.connect()
		if err != nil {
			p.logger.Warnw("Failed to connect to RabbitMQ, will retry...", nil, "error", err)
			// Wait before retrying to avoid spamming connection attempts.
			time.Sleep(5 * time.Second)
			continue
		}

		p.logger.Infow("RabbitMQ connection established successfully.")
		p.setConnected(true)

		// On successful connection, flush any pending messages.
		p.flushPendingEvents()

		// Wait for a disconnect signal.
		// Using NotifyClose is more efficient than polling the connection status.
		notifyClose := make(chan *amqp.Error)
		p.channel.NotifyClose(notifyClose)

		select {
		case err := <-notifyClose:
			p.logger.Errorw("RabbitMQ channel or connection closed, will attempt to reconnect.", err)
			p.setConnected(false)
		case <-p.stopCh:
			p.logger.Infow("Received stop signal, closing connection.")
			if err := p.closeConnection(); err != nil {
				p.logger.Errorw("Failed to close RabbitMQ connection gracefully", err)
			}
			return
		}
	}
}

// connect establishes the connection and sets up the channel and topology.
func (p *RabbitMQPublisher) connect() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	conn, err := amqp.Dial(p.connURL)
	if err != nil {
		return fmt.Errorf("failed to dial RabbitMQ: %w", err)
	}
	p.conn = conn

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close() // Best effort to close connection
		return fmt.Errorf("failed to open a channel: %w", err)
	}
	p.channel = ch

	// Set up the exchange, queue, and binding.
	if err := p.setupTopology(); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("failed to set up topology: %w", err)
	}

	return nil
}

// setupTopology declares the exchange, queue, and binding.
// This is idempotent and safe to run on every reconnection.
func (p *RabbitMQPublisher) setupTopology() error {
	exchangeName := p.config.Exchange
	if exchangeName == "" {
		exchangeName = defaultExchange
	}

	queueName := p.config.QueueName
	if queueName == "" {
		queueName = defaultQueueName
	}
	// The routing key defaults to the queue name for simplicity if not specified.
	routingKey := p.config.RoutingKey
	if routingKey == "" {
		routingKey = queueName
	}

	// Declare a durable, direct exchange.
	err := p.channel.ExchangeDeclare(
		exchangeName,        // name
		amqp.ExchangeDirect, // type
		true,                // durable
		false,               // auto-deleted
		false,               // internal
		false,               // no-wait
		nil,                 // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare exchange '%s': %w", exchangeName, err)
	}

	// Declare a durable queue.
	_, err = p.channel.QueueDeclare(
		queueName, // name
		true,      // durable
		false,     // delete when unused
		false,     // exclusive
		false,     // no-wait
		nil,       // arguments
	)
	if err != nil {
		return fmt.Errorf("failed to declare queue '%s': %w", queueName, err)
	}

	// Bind the queue to the exchange with the routing key.
	err = p.channel.QueueBind(
		queueName,    // queue name
		routingKey,   // routing key
		exchangeName, // exchange
		false,
		nil,
	)
	if err != nil {
		return fmt.Errorf("failed to bind queue '%s' to exchange '%s': %w", queueName, exchangeName, err)
	}

	p.logger.Infow("RabbitMQ topology configured",
		"exchange", exchangeName,
		"queue", queueName,
		"routing_key", routingKey)
	return nil
}

// PublishRecordingUploaded publishes an event. If the publisher is disconnected,
// it buffers the event to be sent later.
func (p *RabbitMQPublisher) PublishRecordingUploaded(ctx context.Context, event RecordingUploadedEvent) error {
	if p == nil {
		return errors.New("publisher is not initialized")
	}

	// Marshal the event into a format ready for publishing.
	publishing, err := p.createPublishingMessage(event)
	if err != nil {
		p.logger.Errorw("Failed to create publishing message", err, "event", event.Info)
		// This is a non-recoverable error for this specific event, so we don't buffer it.
		return err
	}

	// Check connection status under a read lock.
	p.mu.RLock()
	channel := p.channel
	connected := p.isConnected
	p.mu.RUnlock()

	if !connected || channel == nil {
		p.logger.Warnw("RabbitMQ disconnected, buffering message.", nil, "session_id", event.Info.SessionID)
		p.bufferEvent(publishing)
		return nil // Return nil to indicate the message has been accepted for later delivery.
	}

	// Attempt to publish the message.
	err = p.publish(ctx, channel, publishing)
	if err != nil {
		// If publishing fails due to a closed connection, buffer the message.
		if errors.Is(err, amqp.ErrClosed) {
			p.logger.Errorw("Failed to publish message due to closed connection, buffering message.", err, "session_id", event.Info.SessionID)
			p.bufferEvent(publishing)
			// Proactively set state to disconnected so the reconnection logic can take over.
			p.setConnected(false)
			return nil // Accepted for later delivery.
		}

		// For other errors (e.g., timeout), log and return the error.
		p.logger.Errorw("Failed to publish message to RabbitMQ", err, "session_id", event.Info.SessionID)
		return err
	}

	p.logger.Infow("Recording uploaded event published successfully", "session_id", event.Info.SessionID)
	return nil
}

// publish performs the actual publish call to the RabbitMQ channel.
func (p *RabbitMQPublisher) publish(ctx context.Context, channel *amqp.Channel, msg amqp.Publishing) error {
	publishCtx, cancel := context.WithTimeout(ctx, rabbitMQPublishTimeout)
	defer cancel()

	routingKey := p.config.RoutingKey
	if routingKey == "" {
		routingKey = p.config.QueueName
	}
	if routingKey == "" {
		routingKey = defaultQueueName
	}

	return channel.PublishWithContext(
		publishCtx,
		p.config.Exchange, // exchange
		routingKey,        // routing key
		false,             // mandatory
		false,             // immediate
		msg,
	)
}

// --- Buffer and Flush Logic ---

// bufferEvent adds a message to the pending queue for later publishing.
func (p *RabbitMQPublisher) bufferEvent(msg amqp.Publishing) {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()
	p.pendingEvents = append(p.pendingEvents, msg)
	p.logger.Infow("Event buffered.", "pending_count", len(p.pendingEvents))
}

// flushPendingEvents attempts to send all buffered messages.
func (p *RabbitMQPublisher) flushPendingEvents() {
	p.pendingMu.Lock()
	defer p.pendingMu.Unlock()

	if len(p.pendingEvents) == 0 {
		return
	}

	p.logger.Infow("Attempting to flush buffered events...", "count", len(p.pendingEvents))

	// Use a temporary slice to hold events that fail to be flushed.
	remainingEvents := make([]amqp.Publishing, 0, len(p.pendingEvents))

	p.mu.RLock()
	channel := p.channel
	p.mu.RUnlock()

	// Ensure we have a channel to publish on.
	if channel == nil {
		p.logger.Warnw("Cannot flush events, channel is not available.", nil)
		return // Will retry on next connection.
	}

	for _, msg := range p.pendingEvents {
		err := p.publish(context.Background(), channel, msg)
		if err != nil {
			p.logger.Errorw("Failed to flush buffered event, re-queuing.", err, "headers", msg.Headers)
			remainingEvents = append(remainingEvents, msg)
			// If the connection is lost during a flush, stop and wait for re-connection.
			if errors.Is(err, amqp.ErrClosed) {
				p.setConnected(false)
				// Add the rest of the unprocessed events back to the remaining list.
				// This avoids trying to publish on a known-dead channel.
				remainingEvents = append(remainingEvents, p.pendingEvents[len(p.pendingEvents)-len(remainingEvents)+1:]...)
				break
			}
		} else {
			p.logger.Infow("Successfully flushed buffered event.", "headers", msg.Headers)
		}
	}

	p.pendingEvents = remainingEvents
	p.logger.Infow("Flush complete.", "remaining_count", len(p.pendingEvents))
}

// --- Public Helper and Cleanup Methods ---

// IsConnected returns the current connection status.
func (p *RabbitMQPublisher) IsConnected() bool {
	if p == nil {
		return false
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.isConnected
}

// setConnected is a thread-safe way to update the connection status.
func (p *RabbitMQPublisher) setConnected(status bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.isConnected = status
}

// Close gracefully shuts down the publisher.
func (p *RabbitMQPublisher) Close() error {
	if p == nil {
		return nil
	}
	p.logger.Infow("Closing RabbitMQ publisher...")

	// Signal the connection handler to stop.
	close(p.stopCh)
	// Wait for the handler to finish its current work and exit.
	p.wg.Wait()

	// Attempt a final flush of any pending events.
	p.logger.Infow("Performing final flush of pending events before shutdown...")
	p.flushPendingEvents()
	if len(p.pendingEvents) > 0 {
		p.logger.Warnw("Some events could not be flushed on shutdown.", nil, "count", len(p.pendingEvents))
	}

	// Close the connection.
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closeConnection()
}

// closeConnection is an internal helper to close AMQP resources. Assumes lock is held.
func (p *RabbitMQPublisher) closeConnection() error {
	var errs []error
	if p.channel != nil {
		if err := p.channel.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close channel: %w", err))
		}
		p.channel = nil
	}
	if p.conn != nil {
		if err := p.conn.Close(); err != nil {
			errs = append(errs, fmt.Errorf("failed to close connection: %w", err))
		}
		p.conn = nil
	}
	p.isConnected = false

	if len(errs) > 0 {
		return fmt.Errorf("errors while closing RabbitMQ connection: %v", errs)
	}

	p.logger.Infow("RabbitMQ connection closed.")
	return nil
}

// --- Utility Functions ---

// createPublishingMessage marshals the event and prepares the amqp.Publishing struct.
func (p *RabbitMQPublisher) createPublishingMessage(event RecordingUploadedEvent) (amqp.Publishing, error) {
	eventMap := map[string]interface{}{
		"roomId":    event.Info.RoomID,
		"sessionId": event.Info.SessionID,
		"roomType":  event.Info.RoomType,
		"date":      event.Info.Date,
	}
	body, err := json.Marshal(eventMap)
	if err != nil {
		return amqp.Publishing{}, fmt.Errorf("failed to marshal event to JSON: %w", err)
	}

	return amqp.Publishing{
		ContentType:  "application/json",
		Body:         body,
		DeliveryMode: amqp.Persistent, // Ensures message survives a broker restart
		Timestamp:    time.Now(),
		Headers: amqp.Table{
			"room_id":    event.Info.RoomID,
			"session_id": event.Info.SessionID,
			"room_type":  event.Info.RoomType,
			"date":       event.Info.Date,
		},
	}, nil
}

// validateRabbitMQConfig ensures necessary config values are present.
func validateRabbitMQConfig(cfg *config.RabbitMQConfig) error {
	if cfg.URL == "" && cfg.Host == "" {
		return errors.New("RabbitMQ 'URL' or 'Host' must be provided")
	}
	return nil
}

// buildRabbitMQURL constructs the connection string.
func buildRabbitMQURL(cfg *config.RabbitMQConfig) string {
	if cfg.URL != "" {
		return cfg.URL
	}
	return fmt.Sprintf("amqp://%s:%s@%s:%d/%s",
		cfg.Username, cfg.Password, cfg.Host, cfg.Port, cfg.VHost)
}
