package http

import (
	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
)

type Router struct {
	GeneralHandler *handlers.GeneralHandler
}

// handlerWrapper adapts a handler that returns (result, error) into a Fiber
// handler. On success the result is sent as JSON: {"data": <result>}.
// Errors are passed to the error handler in fiber.go.
func handlerWrapper[T any](handler func(c *fiber.Ctx) (T, error)) fiber.Handler {
	return func(c *fiber.Ctx) error {
		result, err := handler(c)
		if err != nil {
			return err
		}
		return c.JSON(dto.GeneralResponse[T]{Data: result})
	}
}

func (r *Router) Register(app *fiber.App) {
	r.registerV1(app)
}

func (r *Router) registerV1(app *fiber.App) {
	app.Get("/livez", handlerWrapper(r.GeneralHandler.Liveness))
	app.Get("/readyz", handlerWrapper(r.GeneralHandler.Readiness))
}
