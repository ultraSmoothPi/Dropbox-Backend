package handlers

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type DeviceLogHandler struct{ service *services.DeviceLogService }

func NewDeviceLogHandler(service *services.DeviceLogService) *DeviceLogHandler {
	return &DeviceLogHandler{service: service}
}

func (h *DeviceLogHandler) UploadImage(c *fiber.Ctx) error {
	boxID, ok := c.Locals("authenticatedDeviceID").(string)
	if !ok || boxID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "valid device certificate required")
	}
	eventID := strings.TrimSpace(c.Params("eventId"))
	index, err := strconv.Atoi(c.Params("index"))
	if err != nil || index < 0 || index >= 5 {
		return fiber.NewError(fiber.StatusBadRequest, "image index must be between 0 and 4")
	}
	kind := strings.TrimSpace(c.Query("kind", "parcel"))
	header, err := c.FormFile("image")
	if err != nil || header == nil {
		return fiber.NewError(fiber.StatusBadRequest, "multipart image upload required")
	}
	if header.Size < 1 || header.Size > 3<<20 {
		return fiber.NewError(fiber.StatusRequestEntityTooLarge, "each image must be 3 MB or smaller")
	}
	file, err := header.Open()
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "could not read image")
	}
	data, readErr := io.ReadAll(io.LimitReader(file, (3<<20)+1))
	_ = file.Close()
	if readErr != nil || len(data) > 3<<20 {
		return fiber.NewError(fiber.StatusBadRequest, "could not read image")
	}
	config, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
	if decodeErr != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
		return fiber.NewError(fiber.StatusBadRequest, "image must be a valid JPEG or PNG")
	}
	contentType := map[string]string{"jpeg": "image/jpeg", "png": "image/png"}[format]
	if contentType == "" {
		return fiber.NewError(fiber.StatusBadRequest, "image must be JPEG or PNG")
	}
	image := &models.EventImage{ContentType: &contentType, Data: &data}
	stored, err := h.service.StoreImage(c.UserContext(), boxID, eventID, kind, index, image)
	if errors.Is(err, services.ErrInvalidLogImage) {
		return fiber.NewError(fiber.StatusBadRequest, "invalid event id, kind, index, or image")
	}
	if err != nil {
		return err
	}
	return c.Status(fiber.StatusOK).JSON(dto.GeneralResponse[dto.DeviceLogImageUploadResponseDTO]{Data: dto.DeviceLogImageUploadResponseDTO{
		Key: stored.Key, Kind: stored.Kind, ContentType: stored.ContentType, Size: stored.Size, SHA256: stored.SHA256,
	}})
}

func (h *DeviceLogHandler) List(c *fiber.Ctx) ([]dto.DeviceLogResponseDTO, error) {
	owner, err := ownerID(c)
	if err != nil {
		return nil, err
	}
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	logs, err := h.service.List(c.UserContext(), owner, limit)
	if err != nil {
		return nil, err
	}
	result := make([]dto.DeviceLogResponseDTO, 0, len(logs))
	for _, log := range logs {
		var item dto.DeviceLogResponseDTO
		item.FromModel(log)
		result = append(result, item)
	}
	return result, nil
}

func (h *DeviceLogHandler) Stream(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	logs, cancel := h.service.Subscribe()
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer cancel()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case log, ok := <-logs:
				if !ok {
					return
				}
				if log.UserID == nil || *log.UserID != owner {
					continue
				}
				var item dto.DeviceLogResponseDTO
				item.FromModel(log)
				data, err := json.Marshal(item)
				if err != nil {
					return
				}
				_, _ = fmt.Fprintf(w, "id: %s\ndata: %s\n\n", item.ID, data)
				if w.Flush() != nil {
					return
				}
			case <-ticker.C:
				_, _ = fmt.Fprint(w, ": keepalive\n\n")
				if w.Flush() != nil {
					return
				}
			}
		}
	})
	return nil
}

func (h *DeviceLogHandler) Image(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	index, err := strconv.Atoi(c.Params("index"))
	if err != nil || index < 0 {
		return fiber.NewError(fiber.StatusNotFound, "log image not found")
	}
	data, contentType, err := h.service.ReadImage(c.UserContext(), owner, c.Params("id"), index)
	if errors.Is(err, repositories.ErrDeviceLogNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "log image not found")
	}
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(data)
}
