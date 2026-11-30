package repositories

import (
	"context"
	"strings"

	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm/dao"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"gorm.io/gorm"
)

type DebugRepository interface {
	StoreMessage(context.Context, *models.MQTTMessage) error
	ListMessages(context.Context, *models.MQTTQuery) ([]*models.MQTTMessage, error)
}

type debugRepo struct{ db *gorm.DB }

func NewDebugRepository(db *gorm.DB) DebugRepository { return &debugRepo{db: db} }
func (r *debugRepo) StoreMessage(ctx context.Context, message *models.MQTTMessage) error {
	var row dao.MQTTMessage
	row.FromModel(message)
	return r.db.WithContext(ctx).Create(&row).Error
}
func (r *debugRepo) ListMessages(ctx context.Context, query *models.MQTTQuery) ([]*models.MQTTMessage, error) {
	limit := 100
	if query != nil && query.Limit != nil {
		limit = *query.Limit
	}
	if limit < 1 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	stmt := r.db.WithContext(ctx).Model(&dao.MQTTMessage{})
	if query != nil && query.Topic != nil && strings.TrimSpace(*query.Topic) != "" {
		stmt = stmt.Where("topic ILIKE ?", "%"+strings.TrimSpace(*query.Topic)+"%")
	}
	if query != nil && query.Search != nil && strings.TrimSpace(*query.Search) != "" {
		term := "%" + strings.TrimSpace(*query.Search) + "%"
		stmt = stmt.Where("(topic ILIKE ? OR payload ILIKE ?)", term, term)
	}
	if query != nil && query.Channel != nil {
		switch strings.TrimSpace(*query.Channel) {
		case "logs", "status", "heartbeat":
			stmt = stmt.Where("topic LIKE ?", "dropbox/%/"+strings.TrimSpace(*query.Channel))
		case "ack":
			stmt = stmt.Where("topic LIKE ?", "dropbox/%/logs/ack")
		}
	}
	var rows []dao.MQTTMessage
	if err := stmt.Order("time DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	messages := make([]*models.MQTTMessage, 0, len(rows))
	for _, row := range rows {
		messages = append(messages, row.ToModel())
	}
	return messages, nil
}
