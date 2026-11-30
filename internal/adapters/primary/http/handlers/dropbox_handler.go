package handlers

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

const gatewayDropBoxKey = "gatewayDropBox"

type DropBoxHandler struct{ service *services.DropBoxService }

func NewDropBoxHandler(s *services.DropBoxService) *DropBoxHandler {
	return &DropBoxHandler{service: s}
}
func ownerID(c *fiber.Ctx) (int64, error) {
	v := c.Locals("authenticatedUserID")
	id, ok := v.(int64)
	if !ok || id < 1 {
		return 0, fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	return id, nil
}
func (h *DropBoxHandler) RequireGateway(c *fiber.Ctx) error {
	token := ""
	if parts := strings.Fields(c.Get(fiber.HeaderAuthorization)); len(parts) == 2 && strings.EqualFold(parts[0], "Bearer") {
		token = parts[1]
	}
	if token == "" {
		token = c.Get("X-Device-Token")
	}
	box, err := h.service.AuthenticateDevice(c.UserContext(), token)
	if errors.Is(err, services.ErrInvalidDeviceToken) {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid device token")
	}
	if err != nil {
		return err
	}
	c.Locals(gatewayDropBoxKey, box)
	return c.Next()
}

func (h *DropBoxHandler) Create(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	var req dto.CreateDropBoxRequestDTO
	if err = c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	box, err := h.service.Create(c.UserContext(), owner, req.ToModel())
	if errors.Is(err, services.ErrInvalidDropBox) {
		return fiber.NewError(400, "name is required and location must be 200 characters or fewer")
	}
	if err != nil {
		return err
	}
	var out dto.DropBoxResponseDTO
	out.FromModel(box)
	return c.Status(201).JSON(dto.GeneralResponse[dto.DropBoxResponseDTO]{Data: out})
}
func (h *DropBoxHandler) List(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	boxes, err := h.service.List(c.UserContext(), owner)
	if err != nil {
		return err
	}
	out := make([]dto.DropBoxResponseDTO, 0, len(boxes))
	for _, b := range boxes {
		var d dto.DropBoxResponseDTO
		d.FromModel(b)
		out = append(out, d)
	}
	return c.JSON(dto.GeneralResponse[[]dto.DropBoxResponseDTO]{Data: out})
}
func (h *DropBoxHandler) Update(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	var req dto.UpdateDropBoxRequestDTO
	if err = c.BodyParser(&req); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	box, err := h.service.Update(c.UserContext(), owner, c.Params("id"), req.ToModel())
	if errors.Is(err, services.ErrInvalidDropBox) {
		return fiber.NewError(fiber.StatusBadRequest, "name is required and location must be 200 characters or fewer")
	}
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "drop box not found")
	}
	if err != nil {
		return err
	}
	var out dto.DropBoxResponseDTO
	out.FromModel(box)
	return c.JSON(dto.GeneralResponse[dto.DropBoxResponseDTO]{Data: out})
}

func (h *DropBoxHandler) Delete(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	err = h.service.Delete(c.UserContext(), owner, c.Params("id"))
	if errors.Is(err, services.ErrInvalidDropBox) {
		return fiber.NewError(fiber.StatusBadRequest, "invalid drop box")
	}
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "drop box not found")
	}
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *DropBoxHandler) Onboard(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	box, token, err := h.service.StartOnboarding(c.UserContext(), owner, c.Params("id"))
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(404, "drop box not found")
	}
	if errors.Is(err, repositories.ErrDropBoxAlreadyClaimed) {
		return fiber.NewError(409, "drop box is already onboarded")
	}
	if err != nil {
		return err
	}
	var d dto.DropBoxResponseDTO
	d.FromModel(box)
	out := dto.OnboardingResponseDTO{DropBox: d, Token: token.Token, ExpiresAt: token.ExpiresAt}
	return c.JSON(dto.GeneralResponse[dto.OnboardingResponseDTO]{Data: out})
}
func (h *DropBoxHandler) Claim(c *fiber.Ctx) error {
	var req dto.ClaimDeviceRequestDTO
	if err := c.BodyParser(&req); err != nil {
		return fiber.NewError(400, "invalid request")
	}
	device, err := h.service.Claim(c.UserContext(), req.ToModel())
	if errors.Is(err, services.ErrInvalidDropBox) {
		return fiber.NewError(400, "token and CSR are required")
	}
	if errors.Is(err, repositories.ErrClaimTokenInvalid) {
		return fiber.NewError(410, "claim token is invalid or expired")
	}
	if err != nil {
		return err
	}
	var out dto.ClaimedDeviceResponseDTO
	out.FromModel(device)
	return c.JSON(dto.GeneralResponse[dto.ClaimedDeviceResponseDTO]{Data: out})
}
