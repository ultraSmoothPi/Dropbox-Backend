package handlers

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type ParcelHandler struct{ service *services.ParcelService }

func NewParcelHandler(service *services.ParcelService) *ParcelHandler {
	return &ParcelHandler{service: service}
}

func (h *ParcelHandler) Create(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	var request dto.CreateParcelRequestDTO
	if err = c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	parcel, err := h.service.Create(c.UserContext(), owner, request.ToModel())
	if errors.Is(err, services.ErrInvalidParcel) {
		return fiber.NewError(fiber.StatusBadRequest, "trackingId is required, at least one box must be assigned, and description/carrier must fit their limits")
	}
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(fiber.StatusBadRequest, "one or more boxes were not found or are not yours")
	}
	if errors.Is(err, repositories.ErrParcelExists) {
		return fiber.NewError(fiber.StatusConflict, "tracking id already exists")
	}
	if err != nil {
		return err
	}
	var response dto.ParcelResponseDTO
	response.FromModel(parcel)
	return c.Status(fiber.StatusCreated).JSON(dto.GeneralResponse[dto.ParcelResponseDTO]{Data: response})
}

func (h *ParcelHandler) List(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	parcels, err := h.service.List(c.UserContext(), owner)
	if err != nil {
		return err
	}
	result := make([]dto.ParcelResponseDTO, 0, len(parcels))
	for _, parcel := range parcels {
		var response dto.ParcelResponseDTO
		response.FromModel(parcel)
		result = append(result, response)
	}
	return c.JSON(dto.GeneralResponse[[]dto.ParcelResponseDTO]{Data: result})
}

func (h *ParcelHandler) Update(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	var request dto.UpdateParcelRequestDTO
	if err = c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	parcel, err := h.service.Update(c.UserContext(), owner, c.Params("id"), request.ToModel())
	if errors.Is(err, services.ErrInvalidParcel) {
		if request.TrackingID == nil && request.BoxIDs == nil {
			return fiber.NewError(fiber.StatusBadRequest, "description and carrier must fit their limits")
		}
		return fiber.NewError(fiber.StatusBadRequest, "trackingId, boxIds, description, or carrier is invalid")
	}
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(fiber.StatusBadRequest, "one or more boxes were not found or are not yours")
	}
	if errors.Is(err, repositories.ErrParcelNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "parcel not found")
	}
	if errors.Is(err, repositories.ErrParcelNotEditable) {
		return fiber.NewError(fiber.StatusConflict, "tracking number and boxes can no longer be changed")
	}
	if errors.Is(err, repositories.ErrParcelExists) {
		return fiber.NewError(fiber.StatusConflict, "tracking id already exists")
	}
	if err != nil {
		return err
	}
	var response dto.ParcelResponseDTO
	response.FromModel(parcel)
	return c.JSON(dto.GeneralResponse[dto.ParcelResponseDTO]{Data: response})
}

func (h *ParcelHandler) Check(c *fiber.Ctx) error {
	box, ok := c.Locals(gatewayDropBoxKey).(*models.DropBox)
	if !ok || box == nil || box.ID == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid device token")
	}
	var request dto.ParcelCheckRequestDTO
	if err := c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	trackingID := strings.TrimSpace(request.TrackingID)
	parcel, err := h.service.Check(c.UserContext(), trackingID, *box.ID)
	if errors.Is(err, services.ErrInvalidParcel) {
		return fiber.NewError(fiber.StatusBadRequest, "trackingId is required and must be 128 characters or fewer")
	}
	if errors.Is(err, repositories.ErrParcelNotFound) {
		response := dto.ParcelCheckResponseDTO{TrackingID: trackingID, Valid: false}
		return c.JSON(dto.GeneralResponse[dto.ParcelCheckResponseDTO]{Data: response})
	}
	if err != nil {
		return err
	}
	response := dto.ParcelCheckResponseDTO{TrackingID: trackingID, Status: parcel.Status}
	response.Valid = parcel.Status != nil && *parcel.Status == models.ParcelStatusWaiting
	return c.JSON(dto.GeneralResponse[dto.ParcelCheckResponseDTO]{Data: response})
}

func (h *ParcelHandler) Status(c *fiber.Ctx) error {
	box, ok := c.Locals(gatewayDropBoxKey).(*models.DropBox)
	if !ok || box == nil || box.ID == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid device token")
	}
	var request dto.GatewayStatusRequestDTO
	if err := c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	parcel, err := h.service.SetStatus(c.UserContext(), request.TrackingID, request.Status, *box.ID)
	if errors.Is(err, services.ErrInvalidParcel) {
		return fiber.NewError(fiber.StatusBadRequest, "trackingId and status (complete or fail) are required")
	}
	if errors.Is(err, repositories.ErrParcelNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "tracking id not found")
	}
	if errors.Is(err, repositories.ErrParcelWrongBox) {
		return fiber.NewError(fiber.StatusConflict, "parcel is not assigned to this box")
	}
	if errors.Is(err, repositories.ErrParcelNotEditable) {
		return fiber.NewError(fiber.StatusConflict, "parcel is already finalized")
	}
	if err != nil {
		return err
	}
	var response dto.ParcelResponseDTO
	response.FromModel(parcel)
	return c.JSON(dto.GeneralResponse[dto.ParcelResponseDTO]{Data: response})
}

func (h *ParcelHandler) Delete(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	err = h.service.Delete(c.UserContext(), owner, c.Params("id"))
	if errors.Is(err, services.ErrInvalidParcel) {
		return fiber.NewError(fiber.StatusBadRequest, "invalid parcel")
	}
	if errors.Is(err, repositories.ErrParcelNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "parcel not found")
	}
	if errors.Is(err, repositories.ErrParcelNotEditable) {
		return fiber.NewError(fiber.StatusConflict, "only waiting parcels can be deleted")
	}
	if err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}
