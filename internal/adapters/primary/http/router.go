package http

import (
	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
)

type Router struct {
	GeneralHandler   *handlers.GeneralHandler
	AuthHandler      *handlers.AuthHandler
	DebugHandler     *handlers.DebugHandler
	DropBoxHandler   *handlers.DropBoxHandler
	ParcelHandler    *handlers.ParcelHandler
	IntrusionHandler *handlers.IntrusionHandler
	LineHandler      *handlers.LineHandler
	DeviceLogHandler *handlers.DeviceLogHandler
	LineBotHandler   *handlers.LineBotHandler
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
	app.Post("/api/v1/auth/login", r.AuthHandler.Login)
	app.Post("/api/v1/auth/register", r.AuthHandler.Register)
	app.Post("/api/v1/auth/logout", r.AuthHandler.Logout)
	app.Get("/api/v1/auth/session", r.AuthHandler.Session)
	app.Patch("/api/v1/auth/profile", r.AuthHandler.RequireSession, r.AuthHandler.UpdateProfile)
	app.Get("/api/v1/line/config", r.LineHandler.LIFFConfig)
	app.Post("/api/v1/line/link", r.AuthHandler.RequireSession, r.LineHandler.StartLink)
	app.Post("/api/v1/line/link/complete", r.LineHandler.CompleteLink)
	app.Get("/api/v1/line/link", r.AuthHandler.RequireSession, handlerWrapper(r.LineHandler.Status))
	app.Delete("/api/v1/line/link", r.AuthHandler.RequireSession, r.LineHandler.Unlink)
	app.Post("/api/v1/line/webhook", r.LineBotHandler.Webhook)
	app.Get("/api/v1/line/images/:token", r.LineBotHandler.Image)
	app.Get("/api/v1/debug/messages", r.AuthHandler.RequireSession, handlerWrapper(r.DebugHandler.List))
	app.Get("/api/v1/debug/messages/stream", r.AuthHandler.RequireSession, r.DebugHandler.Stream)
	app.Post("/api/v1/debug/messages", r.AuthHandler.RequireSession, r.DebugHandler.Ingest)
	app.Get("/api/v1/dropboxes", r.AuthHandler.RequireSession, r.DropBoxHandler.List)
	app.Post("/api/v1/dropboxes", r.AuthHandler.RequireSession, r.DropBoxHandler.Create)
	app.Post("/api/v1/dropboxes/:id/onboard", r.AuthHandler.RequireSession, r.DropBoxHandler.Onboard)
	app.Delete("/api/v1/dropboxes/:id", r.AuthHandler.RequireSession, r.DropBoxHandler.Delete)
	app.Patch("/api/v1/dropboxes/:id", r.AuthHandler.RequireSession, r.DropBoxHandler.Update)
	app.Post("/api/v1/devices/claim", r.DropBoxHandler.Claim)
	app.Get("/api/v1/parcels", r.AuthHandler.RequireSession, r.ParcelHandler.List)
	app.Post("/api/v1/parcels", r.AuthHandler.RequireSession, r.ParcelHandler.Create)
	app.Patch("/api/v1/parcels/:id", r.AuthHandler.RequireSession, r.ParcelHandler.Update)
	app.Delete("/api/v1/parcels/:id", r.AuthHandler.RequireSession, r.ParcelHandler.Delete)
	app.Post("/api/v1/gateway/parcels/check", r.DropBoxHandler.RequireGateway, r.ParcelHandler.Check)
	app.Post("/api/v1/gateway/parcels/status", r.DropBoxHandler.RequireGateway, r.ParcelHandler.Status)
	app.Post("/api/v1/device/events", handlers.RequireDeviceCertificate, r.IntrusionHandler.Upload)
	app.Put("/api/v1/device/logs/:eventId/images/:index", handlers.RequireDeviceCertificate, r.DeviceLogHandler.UploadImage)
	app.Get("/api/v1/events", r.AuthHandler.RequireSession, handlerWrapper(r.IntrusionHandler.List))
	app.Get("/api/v1/events/:id/images/:index", r.AuthHandler.RequireSession, r.IntrusionHandler.Image)
	app.Get("/api/v1/logs", r.AuthHandler.RequireSession, handlerWrapper(r.DeviceLogHandler.List))
	app.Get("/api/v1/logs/stream", r.AuthHandler.RequireSession, r.DeviceLogHandler.Stream)
	app.Get("/api/v1/logs/:id/images/:index", r.AuthHandler.RequireSession, r.DeviceLogHandler.Image)
}
