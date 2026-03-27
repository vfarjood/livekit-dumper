package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	_ "net/http/pprof"
	"time"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/handler"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/room"
)

// ListenAndServeFunc is a variable that wraps http.ListenAndServe.
// It allows overriding in tests.
var ListenAndServeFunc = http.ListenAndServe

// Server manages HTTP endpoints and coordinates with the RoomManager.
type Server struct {
	config      *config.Config
	roomManager room.RoomManager
	httpHandler *handler.HTTPHandler
	httpServer  *http.Server
	log         logger.Logger
}

// NewServer constructs a new Server instance with the given configuration and logger.
func NewServer(cfg *config.Config, l logger.Logger) (*Server, error) {
	if cfg == nil {
		l.Errorw("Configuration cannot be nil", nil, "addr", "unknown")
		return nil, errors.New("configuration cannot be nil")
	}

	url := cfg.HTTP.Address + ":" + fmt.Sprint(cfg.HTTP.Port)
	l.Debugw("Creating new server", "addr", url)

	if l == nil {
		l.Errorw("Logger cannot be nil", nil, "addr", url)
		return nil, errors.New("logger cannot be nil")
	}

	l.Debugw("Initializing room manager", "identity", cfg.LiveKit.Identity)
	rm := room.NewLiveKitRoomManager(cfg, l)
	if rm == nil {
		l.Errorw("Failed to initialize room manager: invalid configuration", nil, "identity", cfg.LiveKit.Identity)
		return nil, errors.New("failed to initialize room manager: invalid configuration")
	}
	l.Infow("Room manager initialized", "identity", cfg.LiveKit.Identity)

	h := handler.NewHTTPHandler(cfg, rm, l)

	mux := http.NewServeMux()
	mux.HandleFunc("/start", h.StartRequest)
	mux.HandleFunc("/stop", h.StopRequest)
	mux.HandleFunc("/health", h.HandleHealthCheck)
	if cfg.Webhook.Enable {
		mux.HandleFunc("/webhook", h.HandleWebhook)
	}
	// mux.HandleFunc("/debug/pprof/", http.DefaultServeMux.ServeHTTP)

	if cfg.HTTP.Address == "" || cfg.HTTP.Port == 0 {
		l.Errorw("Invalid HTTP configuration: address or port missing", nil, "addr", cfg.HTTP.Address+":"+fmt.Sprint(cfg.HTTP.Port))
		return nil, errors.New("invalid HTTP configuration: address or port missing")
	}

	addr := cfg.HTTP.Address + ":" + fmt.Sprint(cfg.HTTP.Port)
	hs := &http.Server{
		Addr:         addr,
		Handler:      mux,
		IdleTimeout:  20 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
	}

	identity := cfg.LiveKit.Identity
	if cfg.LiveKit.Enable && identity == "" {
		l.Errorw("LiveKit identity cannot be empty when enabled", nil, "addr", addr)
		return nil, errors.New("livekit identity cannot be empty when enabled")
	}

	s := &Server{
		config:      cfg,
		roomManager: rm,
		httpHandler: h,
		httpServer:  hs,
		log:         l,
	}
	s.config.Identity = identity
	l.Debugw("Server initialized", "addr", addr)
	return s, nil
}

// Start runs the HTTP server to handle incoming requests.
func (s *Server) Start() error {
	addr := s.config.HTTP.Address + ":" + fmt.Sprint(s.config.HTTP.Port)
	s.log.Infow("HTTP server listening", "address", addr)
	err := s.httpServer.ListenAndServe()
	if err != nil && err != http.ErrServerClosed {
		if closeErr := s.httpServer.Close(); closeErr != nil {
			s.log.Errorw("Failed to close the server", closeErr, "address", addr)
		}
		s.log.Errorw("Failed to start HTTP server", err, "address", addr)
		return err
	}
	return nil
}

// Stop gracefully shuts down the HTTP server and disconnects all active rooms.
func (s *Server) Stop() error {
	s.log.Debugw("Shutting down server", "address", s.httpServer.Addr)
	if err := s.roomManager.DisconnectFromAllRoom(); err != nil {
		s.log.Errorw("Failed to disconnect all rooms", err, "address", s.httpServer.Addr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.httpServer.Shutdown(ctx); err != nil {
		s.log.Errorw("Server shutdown error", err, "address", s.httpServer.Addr)
		return err
	}

	s.log.Infow("Server closed", "address", s.httpServer.Addr)
	return nil
}
