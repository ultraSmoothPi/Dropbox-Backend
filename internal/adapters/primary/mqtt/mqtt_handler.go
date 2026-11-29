package mqtt

import (
	"context"
	"fmt"
	"strings"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/rs/zerolog/log"
)

type MessageService interface {
	ReceiveMessage(context.Context, string, []byte, byte) error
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
func (h *MQTTHandler) Subscribe() error {
	token := h.client.SubscribeMultiple(h.topics, func(_ paho.Client, message paho.Message) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := h.service.ReceiveMessage(ctx, message.Topic(), message.Payload(), message.Qos()); err != nil {
			log.Error().Err(err).Str("topic", message.Topic()).Msg("persist MQTT message")
		}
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
