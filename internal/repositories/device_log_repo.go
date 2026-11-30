package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm/dao"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrDeviceLogNotFound = errors.New("device log not found")

type DeviceLogRepository interface {
	Create(context.Context, *models.DeviceLog) (bool, error)
	GetByOwner(context.Context, int64, string) (*models.DeviceLog, error)
	ListByOwner(context.Context, int64, int) ([]*models.DeviceLog, error)
	HasRecent(context.Context, string, string, time.Time) (bool, error)
}

type deviceLogRepo struct{ db *gorm.DB }

func NewDeviceLogRepository(db *gorm.DB) DeviceLogRepository { return &deviceLogRepo{db: db} }

func (r *deviceLogRepo) Create(ctx context.Context, log *models.DeviceLog) (bool, error) {
	var row dao.DeviceLog
	row.FromModel(log)
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected == 1, nil
}

func (r *deviceLogRepo) GetByOwner(ctx context.Context, ownerID int64, id string) (*models.DeviceLog, error) {
	var row dao.DeviceLog
	err := r.db.WithContext(ctx).
		Joins("JOIN drop_boxes ON drop_boxes.id = device_logs.drop_box_id").
		Where("drop_boxes.user_id = ? AND device_logs.id = ?", ownerID, id).
		First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrDeviceLogNotFound
	}
	if err != nil {
		return nil, err
	}
	return row.ToModel(), nil
}

func (r *deviceLogRepo) ListByOwner(ctx context.Context, ownerID int64, limit int) ([]*models.DeviceLog, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	var rows []dao.DeviceLog
	err := r.db.WithContext(ctx).
		Joins("JOIN drop_boxes ON drop_boxes.id = device_logs.drop_box_id").
		Where("drop_boxes.user_id = ?", ownerID).
		Order("device_logs.occurred_at DESC").
		Limit(limit).
		Find(&rows).Error
	if err != nil {
		return nil, err
	}
	logs := make([]*models.DeviceLog, 0, len(rows))
	for _, row := range rows {
		logs = append(logs, row.ToModel())
	}
	return logs, nil
}

func (r *deviceLogRepo) HasRecent(ctx context.Context, boxID, logType string, since time.Time) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&dao.DeviceLog{}).
		Where("drop_box_id = ? AND type = ? AND occurred_at >= ?", boxID, logType, since).
		Count(&count).Error
	return count > 0, err
}
