package http

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
)

type Fiber struct {
	app *fiber.App
	cfg *config.Config
}

func (f *Fiber) Start() error {
	log.Info().Str("port", f.cfg.HTTP.Port).Msg("Starting HTTP server")
	return f.app.Listen(":" + f.cfg.HTTP.Port)
}

func NewFiber(
	cfg *config.Config,
	router *Router,
) (*Fiber, func(), error) {
	fiberConfig := fiber.Config{
		AppName:               cfg.AppName,
		DisableStartupMessage: true,
	}

	app := fiber.New(fiberConfig)

	router.Register(app)

	cleanup := func() {
		if err := app.Shutdown(); err != nil {
			log.Error().Err(err).Msg("Failed to shutdown HTTP server")
		}
	}

	fiber := &Fiber{
		app: app,
		cfg: cfg,
	}

	return fiber, cleanup, nil
}
