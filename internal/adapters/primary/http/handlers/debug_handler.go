package handlers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type DebugHandler struct{ service *services.DebugService }

func NewDebugHandler(service *services.DebugService) *DebugHandler {
	return &DebugHandler{service: service}
}
func (h *DebugHandler) List(c *fiber.Ctx) (any, error) {
	query := dto.MQTTQueryDTO{}
	if raw := c.Query("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil {
			return nil, fiber.NewError(fiber.StatusBadRequest, "invalid limit")
		}
		query.Limit = limit
	}
	query.Topic = c.Query("topic")
	query.Search = c.Query("search")
	query.Channel = c.Query("channel")
	messages, err := h.service.ListMessages(c.UserContext(), query.ToModel())
	if err != nil {
		return nil, err
	}
	result := make([]dto.MQTTMessageDTO, 0, len(messages))
	for _, message := range messages {
		var item dto.MQTTMessageDTO
		item.FromModel(message)
		result = append(result, item)
	}
	return result, nil
}
func (h *DebugHandler) Ingest(c *fiber.Ctx) error {
	var request dto.DebugMessageRequestDTO
	if err := c.BodyParser(&request); err != nil || request.Topic == "" {
		return fiber.NewError(fiber.StatusBadRequest, "topic and payload are required")
	}
	if err := h.service.ReceiveMessage(c.UserContext(), request.Topic, []byte(request.Payload), request.QoS); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusAccepted)
}
func (h *DebugHandler) Stream(c *fiber.Ctx) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	messages, cancel := h.service.Subscribe()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer cancel()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case m, ok := <-messages:
				if !ok {
					return
				}
				data, err := json.Marshal(m)
				if err != nil {
					return
				}
				_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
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
