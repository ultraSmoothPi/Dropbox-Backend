package main

import (
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/ultrasmoothpi/dropbox-backend/internal/di"
	"github.com/rs/zerolog/log"
)

func main() {
	app, cleanup, err := di.InitializeApp()
	if err != nil {
		log.Fatal().Err(err).Msg("[main.main] Failed to initialize app")
	}
	defer cleanup()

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
		log.Error().Err(err).Msg("[main.main] HTTP server error")
	}

	log.Info().Msg("[main.main] Application stopped")
}
