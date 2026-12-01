package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

// LineBotHandler serves the LINE Official Account: the Messaging API webhook
// and the signed image URLs used inside notification messages. Neither route
// uses the session cookie; the webhook is authenticated by X-Line-Signature and
// images by the HMAC in the URL.
type LineBotHandler struct{ service *services.LineBotService }

func NewLineBotHandler(service *services.LineBotService) *LineBotHandler {
	return &LineBotHandler{service: service}
}

func (h *LineBotHandler) Webhook(c *fiber.Ctx) error {
	err := h.service.HandleWebhook(c.UserContext(), c.Body(), c.Get("X-Line-Signature"))
	switch {
	case errors.Is(err, services.ErrLineWebhookNotConfigured):
		return fiber.NewError(fiber.StatusServiceUnavailable, "LINE webhook is not configured")
	case errors.Is(err, services.ErrLineWebhookSignature):
		return fiber.NewError(fiber.StatusUnauthorized, "invalid LINE signature")
	case errors.Is(err, services.ErrLineWebhookPayload):
		return fiber.NewError(fiber.StatusBadRequest, "invalid LINE webhook payload")
	case err != nil:
		return err
	}
	return c.SendStatus(fiber.StatusOK)
}

func (h *LineBotHandler) Image(c *fiber.Ctx) error {
	data, contentType, err := h.service.ReadSignedImage(c.UserContext(), c.Params("token"))
	if errors.Is(err, services.ErrLineImageToken) {
		return fiber.NewError(fiber.StatusNotFound, "image not found")
	}
	if err != nil {
		log.Warn().Err(err).Msg("read LINE image")
		return fiber.NewError(fiber.StatusNotFound, "image not found")
	}
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "private, max-age=86400")
	c.Set("X-Content-Type-Options", "nosniff")
	return c.Send(data)
}
