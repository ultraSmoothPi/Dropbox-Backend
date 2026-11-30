package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type LineHandler struct {
	service *services.LineService
	secret  string
}

func NewLineHandler(service *services.LineService, cfg *config.Config) *LineHandler {
	return &LineHandler{service: service, secret: cfg.Line.ChannelSecret}
}

func (h *LineHandler) StartLink(c *fiber.Ctx) error {
	userID, err := ownerID(c)
	if err != nil {
		return err
	}
	link, err := h.service.StartLink(c.UserContext(), userID)
	if errors.Is(err, services.ErrLineNotConfigured) {
		return fiber.NewError(fiber.StatusServiceUnavailable, "LINE account linking is not configured")
	}
	if errors.Is(err, services.ErrLineAccountLinked) {
		return fiber.NewError(fiber.StatusConflict, "a LINE account is already linked")
	}
	if err != nil {
		return err
	}
	var response dto.LineLinkStartResponseDTO
	response.FromModel(link)
	return c.JSON(dto.GeneralResponse[dto.LineLinkStartResponseDTO]{Data: response})
}

func (h *LineHandler) Status(c *fiber.Ctx) (dto.LineLinkStatusResponseDTO, error) {
	userID, err := ownerID(c)
	if err != nil {
		return dto.LineLinkStatusResponseDTO{}, err
	}
	status, err := h.service.Status(c.UserContext(), userID)
	if err != nil {
		return dto.LineLinkStatusResponseDTO{}, err
	}
	return dto.LineLinkStatusResponseDTO{Linked: status.Linked}, nil
}

func (h *LineHandler) Unlink(c *fiber.Ctx) error {
	userID, err := ownerID(c)
	if err != nil {
		return err
	}
	if err := h.service.Unlink(c.UserContext(), userID); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *LineHandler) Webhook(c *fiber.Ctx) error {
	if h.secret == "" {
		return fiber.NewError(fiber.StatusServiceUnavailable, "LINE webhook is not configured")
	}
	body := c.Body()
	mac := hmac.New(sha256.New, []byte(h.secret))
	_, _ = mac.Write(body)
	signature, err := base64.StdEncoding.DecodeString(c.Get("x-line-signature"))
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid LINE webhook signature")
	}
	var request dto.LineWebhookRequestDTO
	if err := c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid LINE webhook")
	}
	if err := h.service.ProcessWebhook(c.UserContext(), request.ToModel()); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusOK)
}
