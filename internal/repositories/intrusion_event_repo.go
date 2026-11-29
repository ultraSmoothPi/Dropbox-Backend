package repositories

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm/dao"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type IntrusionEventRepository interface {
	CreateUploading(context.Context, *models.IntrusionEvent) (bool, error)
	GetByID(context.Context, string) (*models.IntrusionEvent, error)
	GetByOwner(context.Context, int64, string) (*models.IntrusionEvent, error)
	MarkQueued(context.Context, string, []string) error
	MarkUploadFailed(context.Context, string, string) error
	ListByOwner(context.Context, int64, int) ([]*models.IntrusionEvent, error)
	ClaimNext(context.Context, time.Time) (*models.IntrusionEvent, error)
	Complete(context.Context, string, *models.IntrusionAnalysis, string, time.Time) error
	Fail(context.Context, string, string, time.Time, bool) error
}

var ErrIntrusionEventConflict = errors.New("event id belongs to another box")

type intrusionEventRepo struct{ db *gorm.DB }

func NewIntrusionEventRepository(db *gorm.DB) IntrusionEventRepository {
	return &intrusionEventRepo{db: db}
}

func (r *intrusionEventRepo) CreateUploading(ctx context.Context, event *models.IntrusionEvent) (bool, error) {
	var row dao.IntrusionEvent
	row.FromModel(event)
	result := r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
	if result.Error != nil {
		return false, result.Error
	}
	if result.RowsAffected == 1 {
		return true, nil
	}
	var existing dao.IntrusionEvent
	if err := r.db.WithContext(ctx).Where("id = ? AND drop_box_id = ?", *event.ID, *event.DropBoxID).First(&existing).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, ErrIntrusionEventConflict
		}
		return false, err
	}
	return false, nil
}

func (r *intrusionEventRepo) GetByID(ctx context.Context, id string) (*models.IntrusionEvent, error) {
	var row dao.IntrusionEvent
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		return nil, err
	}
	return row.ToModel(), nil
}

func (r *intrusionEventRepo) GetByOwner(ctx context.Context, ownerID int64, eventID string) (*models.IntrusionEvent, error) {
	var row dao.IntrusionEvent
	err := r.db.WithContext(ctx).Joins("JOIN drop_boxes ON drop_boxes.id = intrusion_events.drop_box_id").Where("drop_boxes.user_id = ? AND intrusion_events.id = ?", ownerID, eventID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrIntrusionEventNotFound
	}
	if err != nil {
		return nil, err
	}
	return row.ToModel(), nil
}

var ErrIntrusionEventNotFound = errors.New("intrusion event not found")

func (r *intrusionEventRepo) MarkQueued(ctx context.Context, id string, paths []string) error {
	encoded, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	status := "queued"
	result := r.db.WithContext(ctx).Model(&dao.IntrusionEvent{}).Where("id = ? AND status = 'uploading'", id).Updates(map[string]any{"image_paths": string(encoded), "status": status, "updated_at": now, "last_error": nil})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("event is not in upload state")
	}
	return nil
}

func (r *intrusionEventRepo) MarkUploadFailed(ctx context.Context, id, message string) error {
	now := time.Now().UTC()
	return r.db.WithContext(ctx).Model(&dao.IntrusionEvent{}).Where("id = ? AND status = 'uploading'", id).Updates(map[string]any{"last_error": message, "updated_at": now}).Error
}

func (r *intrusionEventRepo) ListByOwner(ctx context.Context, ownerID int64, limit int) ([]*models.IntrusionEvent, error) {
	if limit < 1 || limit > 100 {
		limit = 50
	}
	var rows []dao.IntrusionEvent
	err := r.db.WithContext(ctx).Joins("JOIN drop_boxes ON drop_boxes.id = intrusion_events.drop_box_id").Where("drop_boxes.user_id = ?", ownerID).Order("intrusion_events.captured_at DESC").Limit(limit).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	events := make([]*models.IntrusionEvent, 0, len(rows))
	for _, row := range rows {
		events = append(events, row.ToModel())
	}
	return events, nil
}

func (r *intrusionEventRepo) ClaimNext(ctx context.Context, now time.Time) (*models.IntrusionEvent, error) {
	var result *models.IntrusionEvent
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.IntrusionEvent
		stale := now.Add(-5 * time.Minute)
		query := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where("(status = 'queued' AND (next_attempt_at IS NULL OR next_attempt_at <= ?)) OR (status = 'processing' AND processing_started_at < ?)", now, stale).Order("created_at ASC").First(&row)
		if errors.Is(query.Error, gorm.ErrRecordNotFound) {
			return nil
		}
		if query.Error != nil {
			return query.Error
		}
		status := "processing"
		attempts := 0
		if row.Attempts != nil {
			attempts = *row.Attempts
		}
		attempts++
		row.Attempts = &attempts
		row.Status = &status
		row.ProcessingStartedAt = &now
		row.UpdatedAt = &now
		if err := tx.Model(&row).Updates(map[string]any{"status": status, "attempts": attempts, "processing_started_at": now, "updated_at": now}).Error; err != nil {
			return err
		}
		result = row.ToModel()
		return nil
	})
	return result, err
}

func (r *intrusionEventRepo) Complete(ctx context.Context, id string, analysis *models.IntrusionAnalysis, model string, now time.Time) error {
	status := "complete"
	result := r.db.WithContext(ctx).Model(&dao.IntrusionEvent{}).Where("id = ? AND status = 'processing'", id).Updates(map[string]any{"status": status, "person_detected": analysis.PersonDetected, "suspicious": analysis.Suspicious, "action": analysis.Action, "confidence": analysis.Confidence, "summary": analysis.Summary, "model": model, "last_error": nil, "next_attempt_at": nil, "processing_started_at": nil, "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return errors.New("event is no longer being processed")
	}
	return nil
}

func (r *intrusionEventRepo) Fail(ctx context.Context, id, message string, next time.Time, retry bool) error {
	status := "failed"
	if retry {
		status = "queued"
	}
	return r.db.WithContext(ctx).Model(&dao.IntrusionEvent{}).Where("id = ? AND status = 'processing'", id).Updates(map[string]any{"status": status, "last_error": message, "next_attempt_at": next, "processing_started_at": nil, "updated_at": time.Now().UTC()}).Error
}
