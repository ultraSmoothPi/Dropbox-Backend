package handlers

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type GeneralHandler struct {
	generalService services.GeneralService
}

// Liveness answers "is the process running?". It never touches the database,
// so a slow database does not make the server look dead.
func (h *GeneralHandler) Liveness(c *fiber.Ctx) (*dto.LivenessResponse, error) {
	if err := h.generalService.Liveness(c.UserContext()); err != nil {
		return nil, err
	}
	return &dto.LivenessResponse{Status: "ok"}, nil
}

// readinessTimeout caps how long /readyz waits for the database, so a frozen
// database makes the check fail fast instead of hanging.
const readinessTimeout = 2 * time.Second

// Readiness answers "can the server do real work?". It returns 503 when the
// database is unreachable or does not answer within readinessTimeout.
func (h *GeneralHandler) Readiness(c *fiber.Ctx) (*dto.ReadinessResponse, error) {
	ctx, cancel := context.WithTimeout(c.UserContext(), readinessTimeout)
	defer cancel()

	if err := h.generalService.Readiness(ctx); err != nil {
		log.Warn().Err(err).Msg("[GeneralHandler.Readiness] Database not ready")
		return nil, fiber.NewError(fiber.StatusServiceUnavailable, "database is not reachable")
	}
	return &dto.ReadinessResponse{Status: "ok"}, nil
}

func NewGeneralHandler(
	generalService services.GeneralService,
) *GeneralHandler {
	return &GeneralHandler{
		generalService: generalService,
	}
}
