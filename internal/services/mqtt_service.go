package services

import "context"

// MQTTService routes broker ingress to the domain services that own each topic.
type MQTTService struct {
	debug     *DebugService
	dropBoxes *DropBoxService
}

func NewMQTTService(debug *DebugService, dropBoxes *DropBoxService) *MQTTService {
	return &MQTTService{debug: debug, dropBoxes: dropBoxes}
}

func (s *MQTTService) ReceiveMessage(ctx context.Context, topic string, payload []byte, qos byte) error {
	if err := s.debug.ReceiveMessage(ctx, topic, payload, qos); err != nil {
		return err
	}
	return s.dropBoxes.ReceiveMessage(ctx, topic, payload, qos)
}
