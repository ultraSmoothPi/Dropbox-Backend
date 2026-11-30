package mqtt

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/google/uuid"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

const logAckQoS = 1

type MessageService interface {
	ReceiveMessage(context.Context, string, []byte, byte) error
	RecordOutbound(context.Context, string, []byte, byte) error
}

// MQTTHandler owns primary-adapter subscriptions and forwards broker ingress
// to the service layer, following the handler lifecycle used by Nimbus Backend.
type MQTTHandler struct {
	client  paho.Client
	service MessageService
	topics  map[string]byte
}

func NewMQTTHandler(client paho.Client, service MessageService, topics string, qos byte) *MQTTHandler {
	subscriptions := map[string]byte{}
	for topic := range strings.SplitSeq(topics, ",") {
		topic = strings.TrimSpace(topic)
		if topic != "" {
			subscriptions[topic] = qos
		}
	}
	if len(subscriptions) == 0 {
		subscriptions["#"] = qos
	}
	return &MQTTHandler{client: client, service: service, topics: subscriptions}
}

// publishLogAck confirms a stored device log on dropbox/{boxId}/logs/ack so the
// box can clear its local outbox. Publishing is asynchronous so the paho
// callback is not blocked by a QoS 1 handshake.
func (h *MQTTHandler) publishLogAck(topic string, payload []byte) {
	ackTopic, ackPayload, ok := buildLogAck(topic, payload, time.Now().UTC())
	if !ok || h.client == nil || !h.client.IsConnected() {
		return
	}
	token := h.client.Publish(ackTopic, logAckQoS, false, ackPayload)
	go func() {
		token.WaitTimeout(5 * time.Second)
		if err := token.Error(); err != nil {
			log.Error().Err(err).Str("topic", ackTopic).Msg("publish MQTT log acknowledgement")
			return
		}
		recordCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := h.service.RecordOutbound(recordCtx, ackTopic, ackPayload, logAckQoS); err != nil {
			log.Error().Err(err).Str("topic", ackTopic).Msg("record outbound MQTT acknowledgement")
		}
	}()
}

// buildLogAck derives the acknowledgement topic and payload for a validated
// dropbox/{boxId}/logs message. It returns ok=false for any other topic.
func buildLogAck(topic string, payload []byte, now time.Time) (string, []byte, bool) {
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] != "dropbox" || parts[2] != "logs" {
		return "", nil, false
	}
	if _, err := uuid.Parse(parts[1]); err != nil {
		return "", nil, false
	}
	var envelope struct {
		EventID string `json:"eventId"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return "", nil, false
	}
	if _, err := uuid.Parse(envelope.EventID); err != nil {
		return "", nil, false
	}
	encoded, err := json.Marshal(models.LogAck{
		Version:  1,
		BoxID:    parts[1],
		EventID:  envelope.EventID,
		Status:   "stored",
		StoredAt: now.UTC(),
	})
	if err != nil {
		return "", nil, false
	}
	return "dropbox/" + parts[1] + "/logs/ack", encoded, true
}

func (h *MQTTHandler) Subscribe() error {
	token := h.client.SubscribeMultiple(h.topics, func(_ paho.Client, message paho.Message) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.service.ReceiveMessage(ctx, message.Topic(), message.Payload(), message.Qos()); err != nil {
			log.Error().Err(err).Str("topic", message.Topic()).Msg("persist MQTT message")
			return
		}
		h.publishLogAck(message.Topic(), message.Payload())
	})
	token.Wait()
	return token.Error()
}
func (h *MQTTHandler) Unsubscribe() error {
	topics := make([]string, 0, len(h.topics))
	for topic := range h.topics {
		topics = append(topics, topic)
	}
	token := h.client.Unsubscribe(topics...)
	token.Wait()
	return token.Error()
}
func (h *MQTTHandler) Register() error {
	if h.client == nil || h.service == nil {
		return fmt.Errorf("MQTT handler is not initialized")
	}
	token := h.client.Connect()
	go func() {
		token.Wait()
		if err := token.Error(); err != nil {
			log.Error().Err(err).Msg("connect MQTT broker")
		}
	}()
	return nil
}
func (h *MQTTHandler) Cleanup() error {
	if h.client == nil {
		return nil
	}
	var unsubscribeErr error
	if h.client.IsConnected() {
		unsubscribeErr = h.Unsubscribe()
	}
	h.client.Disconnect(250)
	return unsubscribeErr
}
