package main

import (
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/config"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/logger"
	"git.internal.bandyer.com/Webrtc/livekit-dumper/internal/server"
	"github.com/joho/godotenv"
	lklogger "github.com/livekit/protocol/logger"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

func main() {

	if err := godotenv.Load(); err != nil {
		log.Printf("Warning: Could not load .env file: %v", err)
	}

	// Load config first
	cfg, err := config.LoadConfig()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading configuration: %v\n", err)
		os.Exit(1)
	}

	// Print loaded config to verify
	fmt.Printf("Loaded logging config: %+v\n", cfg.Logging)

	// Initialize the main logger with loaded config
	logger.InitLogger(&cfg.Logging, "livekit-dumper")
	lksdk.SetLogger(lklogger.GetLogger())

	server := startHTTPServer(cfg, logger.GetLogger())

	waitForExit(server)
}

func startHTTPServer(cfg *config.Config, log logger.Logger) *server.Server {
	srv, err := server.NewServer(cfg, log)
	if err != nil {
		log.Errorw("Error running HTTP server", err)
		return nil
	}
	go func() {
		err := srv.Start()
		if err != nil {
			log.Errorw("HTTP server failed", err)
			return
		}
	}()
	return srv
}

func waitForExit(server *server.Server) {
	log := logger.GetLogger()
	log.Infow("Press Ctrl+C to stop everything...")
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	<-sigChan

	log.Infow("Shutting down the Server...")
	if err := server.Stop(); err != nil {
		log.Errorw("Server stop error", err)
	}
	log.Infow("Server closed")
}
