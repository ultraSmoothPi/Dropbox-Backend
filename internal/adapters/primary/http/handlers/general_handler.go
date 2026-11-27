package handlers

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
	"github.com/gofiber/fiber/v2"
)

type GeneralHandler struct {
	generalService services.GeneralService
}

func (h *GeneralHandler) Liveness(c *fiber.Ctx) (*dto.LivenessResponse, error) {
	ctx := c.Context()
	err := h.generalService.Liveness(ctx)
	if err != nil {
		return &dto.LivenessResponse{}, err
	}

	return &dto.LivenessResponse{}, nil
}

func (h *GeneralHandler) Readiness(c *fiber.Ctx) (*dto.ReadinessResponse, error) {
	ctx := c.Context()
	err := h.generalService.Readiness(ctx)
	if err != nil {
		return &dto.ReadinessResponse{}, err
	}

	return &dto.ReadinessResponse{}, nil
}

func NewGeneralHandler(
	generalService services.GeneralService,
) *GeneralHandler {
	return &GeneralHandler{
		generalService: generalService,
	}
}
