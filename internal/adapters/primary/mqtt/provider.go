package mqtt

import (
	"fmt"
	"time"

	paho "github.com/eclipse/paho.mqtt.golang"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

func NewPrimaryMQTTHandler(cfg *config.Config, service MessageService) (*MQTTHandler, error) {
	if cfg.MQTT.BrokerURL == "" {
		return nil, nil
	}
	var handler *MQTTHandler
	options := paho.NewClientOptions().AddBroker(cfg.MQTT.BrokerURL).SetClientID(cfg.MQTT.ClientID).SetAutoReconnect(true).SetConnectRetry(true).SetConnectRetryInterval(5 * time.Second)
	options.SetOnConnectHandler(func(client paho.Client) {
		if handler != nil {
			handler.client = client
			if err := handler.Subscribe(); err != nil {
				log.Error().Err(err).Msg("subscribe MQTT topics")
			}
		}
	})
	if cfg.MQTT.Username != "" {
		options.SetUsername(cfg.MQTT.Username)
		options.SetPassword(cfg.MQTT.Password)
	}
	client := paho.NewClient(options)
	handler = NewMQTTHandler(client, service, cfg.MQTT.Topics, cfg.MQTT.QoS)
	if err := handler.Register(); err != nil {
		return nil, fmt.Errorf("connect MQTT primary adapter: %w", err)
	}
	return handler, nil
}
