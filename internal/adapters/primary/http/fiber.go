package http

import (
	"errors"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

type Fiber struct {
	app *fiber.App
	cfg *config.Config
}

func (f *Fiber) Start() error {
	log.Info().Str("port", f.cfg.HTTP.Port).Msg("Starting HTTP server")
	return f.app.Listen(":" + f.cfg.HTTP.Port)
}

// errorHandler turns every error into JSON: {"message": "..."}.
// Errors created with fiber.NewError keep their status code and message.
// Any other error is an unexpected bug: it is logged, and the client only sees
// a generic 500 so internal details do not leak.
func errorHandler(c *fiber.Ctx, err error) error {
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return c.Status(fiberErr.Code).JSON(dto.ErrorResponse{Message: fiberErr.Message})
	}

	log.Error().Err(err).Str("path", c.Path()).Msg("[http.errorHandler] Unhandled error")
	return c.Status(fiber.StatusInternalServerError).JSON(dto.ErrorResponse{Message: "internal server error"})
}

func NewFiber(
	cfg *config.Config,
	router *Router,
) (*Fiber, func(), error) {
	fiberConfig := fiber.Config{
		AppName:               cfg.AppName,
		BodyLimit:             10 << 20,
		DisableStartupMessage: true,
		ErrorHandler:          errorHandler,
	}

	app := fiber.New(fiberConfig)
	app.Use(cors.New(cors.Config{AllowOrigins: cfg.WebOrigin, AllowMethods: "GET,POST,PUT,PATCH,DELETE,OPTIONS", AllowHeaders: "Content-Type,Authorization,X-Device-Token", AllowCredentials: true}))

	router.Register(app)

	cleanup := func() {
		// Give open requests (and later, WebSocket connections) up to 5s to
		// finish, then close them. Docker kills the container after 10s.
		if err := app.ShutdownWithTimeout(5 * time.Second); err != nil {
			log.Error().Err(err).Msg("Failed to shutdown HTTP server")
		}
	}

	fiber := &Fiber{
		app: app,
		cfg: cfg,
	}

	return fiber, cleanup, nil
}
