package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/di"
)

func main() {
	app, cleanup, err := di.InitializeApp()
	if err != nil {
		log.Fatal().Err(err).Msg("[main.main] Failed to initialize app")
	}
	defer cleanup()
	workerCtx, stopWorker := context.WithCancel(context.Background())
	defer stopWorker()
	if app.IntrusionWorker != nil {
		go app.IntrusionWorker.Run(workerCtx)
	}
	if app.MQTTHandler != nil {
		defer func() {
			if err := app.MQTTHandler.Cleanup(); err != nil {
				log.Error().Err(err).Msg("Failed to clean up MQTT adapter")
			}
		}()
	}

	// Run the HTTP API in the background so signals can shut it down cleanly.
	serverErr := make(chan error, 1)
	go func() {
		if err := app.HTTPServer.Start(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)

	select {
	case sig := <-c:
		log.Info().Str("signal", sig.String()).Msg("[main.main] Received signal, shutting down gracefully")
	case err := <-serverErr:
		log.Error().Err(err).Msg("[main.main] Server error")
	}

	log.Info().Msg("[main.main] Application stopped")
}
