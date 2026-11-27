package http

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
	"github.com/gofiber/fiber/v2"
)

type Router struct {
	GeneralHandler *handlers.GeneralHandler
}

func handlerWrapper[T any](handler func(c *fiber.Ctx) (T, error)) fiber.Handler {
	return func(c *fiber.Ctx) error {
		_, err := handler(c)
		if err != nil {
			return err
		}

		return nil
	}
}

func (r *Router) Register(app *fiber.App) {
	r.registerV1(app)
}

func (r *Router) registerV1(app *fiber.App) {
	app.Get("/livez", handlerWrapper(r.GeneralHandler.Liveness))
	app.Get("/readyz", handlerWrapper(r.GeneralHandler.Readiness))
}
