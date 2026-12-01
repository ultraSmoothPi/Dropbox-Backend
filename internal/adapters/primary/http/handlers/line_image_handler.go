package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type LineImageHandler struct{ alerts *services.LineAlertService }

func NewLineImageHandler(alerts *services.LineAlertService) *LineImageHandler {
	return &LineImageHandler{alerts: alerts}
}

func (h *LineImageHandler) Read(c *fiber.Ctx) error {
	preview := c.Query("preview") == "1"
	data, contentType, err := h.alerts.ReadNotificationImage(c.UserContext(), c.Params("token"), preview)
	if errors.Is(err, services.ErrLineImageNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "image not found")
	}
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "public, max-age=86400")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}
