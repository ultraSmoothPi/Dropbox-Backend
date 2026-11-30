package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type LineHandler struct{ service *services.LineService }

func NewLineHandler(service *services.LineService) *LineHandler {
	return &LineHandler{service: service}
}

func (h *LineHandler) LIFFConfig(c *fiber.Ctx) error {
	liffID, err := h.service.LIFFID()
	if errors.Is(err, services.ErrLineNotConfigured) {
		return fiber.NewError(fiber.StatusServiceUnavailable, "LINE LIFF is not configured")
	}
	if err != nil {
		return err
	}
	return c.JSON(dto.GeneralResponse[dto.LineLIFFConfigResponseDTO]{Data: dto.LineLIFFConfigResponseDTO{LIFFID: liffID}})
}

func (h *LineHandler) StartLink(c *fiber.Ctx) error {
	userID, err := ownerID(c)
	if err != nil {
		return err
	}
	link, err := h.service.StartLink(c.UserContext(), userID)
	if errors.Is(err, services.ErrLineNotConfigured) {
		return fiber.NewError(fiber.StatusServiceUnavailable, "LINE LIFF is not configured")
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

func (h *LineHandler) CompleteLink(c *fiber.Ctx) error {
	var request dto.CompleteLineLinkRequestDTO
	if err := c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid LINE link request")
	}
	err := h.service.CompleteLink(c.UserContext(), request.Code, request.IDToken)
	if errors.Is(err, services.ErrLineLinkInvalid) {
		return fiber.NewError(fiber.StatusBadRequest, "LINE link code is invalid or expired")
	}
	if errors.Is(err, services.ErrLineAccountLinked) {
		return fiber.NewError(fiber.StatusConflict, "this LINE account is already linked")
	}
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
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
