package handlers

import (
	"bytes"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type IntrusionHandler struct {
	service *services.IntrusionService
	cfg     *config.Config
}

func NewIntrusionHandler(service *services.IntrusionService, cfg *config.Config) *IntrusionHandler {
	return &IntrusionHandler{service: service, cfg: cfg}
}

func (h *IntrusionHandler) RequireDeviceCertificate(c *fiber.Ctx) error {
	deviceID := ""
	if c.Get("X-Device-Cert-Verify") == "SUCCESS" {
		deviceID = certificateCommonName(c.Get("X-Device-Cert-Subject"))
	} else if h.cfg.Env == "local" {
		// Local development has no TLS-terminating proxy. Permit the webcam
		// simulator to identify its claimed box only over a loopback connection.
		remoteIP := net.ParseIP(c.IP())
		if remoteIP != nil && remoteIP.IsLoopback() {
			deviceID = c.Get("X-Local-Device-ID")
		}
	}
	if _, err := uuid.Parse(deviceID); err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "valid device identity required")
	}
	c.Locals("authenticatedDeviceID", deviceID)
	return c.Next()
}

func certificateCommonName(subject string) string {
	for _, attribute := range strings.Split(subject, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(attribute), "=")
		if found && key == "CN" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (h *IntrusionHandler) Upload(c *fiber.Ctx) error {
	deviceID, ok := c.Locals("authenticatedDeviceID").(string)
	if !ok || deviceID == "" {
		return fiber.NewError(fiber.StatusUnauthorized, "valid device certificate required")
	}
	form, err := c.MultipartForm()
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "multipart event upload required")
	}
	files := form.File["images"]
	if len(files) < 1 || len(files) > 5 {
		return fiber.NewError(fiber.StatusBadRequest, "upload between one and five event images")
	}
	images := make([]*models.EventImage, 0, len(files))
	var total int64
	for _, header := range files {
		if header.Size < 1 || header.Size > 3<<20 {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "each image must be 3 MB or smaller")
		}
		total += header.Size
		if total > 8<<20 {
			return fiber.NewError(fiber.StatusRequestEntityTooLarge, "event images must total 8 MB or less")
		}
		file, openErr := header.Open()
		if openErr != nil {
			return fiber.NewError(fiber.StatusBadRequest, "could not read event image")
		}
		data, readErr := io.ReadAll(io.LimitReader(file, (3<<20)+1))
		_ = file.Close()
		if readErr != nil || len(data) > 3<<20 {
			return fiber.NewError(fiber.StatusBadRequest, "could not read event image")
		}
		config, format, decodeErr := image.DecodeConfig(bytes.NewReader(data))
		if decodeErr != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
			return fiber.NewError(fiber.StatusBadRequest, "event image must be a valid JPEG or PNG")
		}
		contentType := map[string]string{"jpeg": "image/jpeg", "png": "image/png"}[format]
		if contentType == "" {
			return fiber.NewError(fiber.StatusBadRequest, "event image must be JPEG or PNG")
		}
		images = append(images, &models.EventImage{ContentType: &contentType, Data: &data})
	}
	request := dto.CreateIntrusionEventRequestDTO{EventID: c.FormValue("eventId"), DropBoxID: deviceID, CapturedAt: c.FormValue("capturedAt"), Detector: c.FormValue("detector"), MotionScore: 0}
	score, err := strconv.ParseFloat(c.FormValue("motionScore"), 64)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid motion score")
	}
	request.MotionScore = score
	input, err := request.ToModel(images)
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid event timestamp")
	}
	event, err := h.service.Upload(c.UserContext(), input)
	if errors.Is(err, services.ErrInvalidIntrusionEvent) {
		return fiber.NewError(fiber.StatusBadRequest, "invalid event details")
	}
	if errors.Is(err, repositories.ErrDropBoxNotFound) {
		return fiber.NewError(fiber.StatusForbidden, "device is not registered")
	}
	if errors.Is(err, services.ErrIntrusionEventConflict) {
		return fiber.NewError(fiber.StatusConflict, "event identifier belongs to another device")
	}
	if err != nil {
		return err
	}
	var response dto.IntrusionEventResponseDTO
	response.FromModel(event)
	return c.Status(fiber.StatusAccepted).JSON(dto.GeneralResponse[dto.IntrusionEventResponseDTO]{Data: response})
}

func (h *IntrusionHandler) List(c *fiber.Ctx) ([]dto.IntrusionEventResponseDTO, error) {
	owner, err := ownerID(c)
	if err != nil {
		return nil, err
	}
	limit, _ := strconv.Atoi(c.Query("limit", "50"))
	events, err := h.service.List(c.UserContext(), owner, limit)
	if err != nil {
		return nil, err
	}
	response := make([]dto.IntrusionEventResponseDTO, 0, len(events))
	for _, event := range events {
		var row dto.IntrusionEventResponseDTO
		row.FromModel(event)
		response = append(response, row)
	}
	return response, nil
}

func (h *IntrusionHandler) Image(c *fiber.Ctx) error {
	owner, err := ownerID(c)
	if err != nil {
		return err
	}
	index, err := strconv.Atoi(c.Params("index"))
	if err != nil || index < 0 {
		return fiber.NewError(fiber.StatusNotFound, "event image not found")
	}
	data, contentType, err := h.service.ReadImage(c.UserContext(), owner, c.Params("id"), index)
	if errors.Is(err, repositories.ErrIntrusionEventNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "event image not found")
	}
	if err != nil {
		return err
	}
	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "private, no-store")
	return c.Send(data)
}
