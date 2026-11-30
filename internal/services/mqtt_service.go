package services

import "context"

// MQTTService routes broker ingress to the domain services that own each topic.
type MQTTService struct {
	debug     *DebugService
	logs      *DeviceLogService
	dropBoxes *DropBoxService
}

func NewMQTTService(debug *DebugService, logs *DeviceLogService, dropBoxes *DropBoxService) *MQTTService {
	return &MQTTService{debug: debug, logs: logs, dropBoxes: dropBoxes}
}

func (s *MQTTService) ReceiveMessage(ctx context.Context, topic string, payload []byte, qos byte) error {
	if err := s.debug.ReceiveMessage(ctx, topic, payload, qos); err != nil {
		return err
	}
	if err := s.logs.ReceiveMessage(ctx, topic, payload, qos); err != nil {
		return err
	}
	return s.dropBoxes.ReceiveMessage(ctx, topic, payload, qos)
}

// RecordOutbound stores a message the backend published so the debug console
// can show the full MQTT conversation, including log acknowledgements.
func (s *MQTTService) RecordOutbound(ctx context.Context, topic string, payload []byte, qos byte) error {
	return s.debug.ReceiveMessage(ctx, topic, payload, qos)
}
