package services

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"sync"
)

type DebugService struct {
	repo        repositories.DebugRepository
	mu          sync.RWMutex
	subscribers map[chan *models.MQTTMessage]struct{}
}

func NewDebugService(repo repositories.DebugRepository) *DebugService {
	return &DebugService{repo: repo, subscribers: make(map[chan *models.MQTTMessage]struct{})}
}
func (s *DebugService) ReceiveMessage(ctx context.Context, topic string, payload []byte, qos byte) error {
	id, body, at, q := uuid.NewString(), string(payload), time.Now().UTC(), qos
	message := &models.MQTTMessage{ID: &id, Topic: &topic, Payload: &body, Time: &at, QoS: &q}
	if err := s.repo.StoreMessage(ctx, message); err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ch := range s.subscribers {
		select {
		case ch <- message:
		default:
		}
	}
	return nil
}
func (s *DebugService) ListMessages(ctx context.Context, query *models.MQTTQuery) ([]*models.MQTTMessage, error) {
	return s.repo.ListMessages(ctx, query)
}
func (s *DebugService) Subscribe() (<-chan *models.MQTTMessage, func()) {
	ch := make(chan *models.MQTTMessage, 64)
	s.mu.Lock()
	s.subscribers[ch] = struct{}{}
	s.mu.Unlock()
	var once sync.Once
	cancel := func() { once.Do(func() { s.mu.Lock(); delete(s.subscribers, ch); close(ch); s.mu.Unlock() }) }
	return ch, cancel
}
