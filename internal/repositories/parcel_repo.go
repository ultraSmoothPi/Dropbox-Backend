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

var (
	ErrParcelNotFound    = errors.New("parcel not found")
	ErrParcelExists      = errors.New("parcel already exists")
	ErrParcelNotEditable = errors.New("parcel can no longer be updated")
)

type ParcelRepository interface {
	Create(context.Context, *models.Parcel) error
	ListByOwner(context.Context, int64) ([]*models.Parcel, error)
	GetByOwner(context.Context, int64, string) (*models.Parcel, error)
	GetByTrackingID(context.Context, string) (*models.Parcel, error)
	UpdateByOwner(context.Context, int64, string, *models.UpdateParcelInput, time.Time) (*models.Parcel, error)
	SetStatusByTrackingID(context.Context, string, string, string, time.Time) (*models.Parcel, error)
	DeleteIfWaiting(context.Context, int64, string) error
}

type parcelRepo struct{ db *gorm.DB }

func NewParcelRepository(db *gorm.DB) ParcelRepository { return &parcelRepo{db: db} }

func (r *parcelRepo) Create(ctx context.Context, parcel *models.Parcel) error {
	var row dao.Parcel
	row.FromModel(parcel)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrParcelExists
		}
		return err
	}
	parcel.ID = row.ID
	return nil
}

func (r *parcelRepo) ListByOwner(ctx context.Context, userID int64) ([]*models.Parcel, error) {
	var rows []dao.Parcel
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	parcels := make([]*models.Parcel, 0, len(rows))
	for _, row := range rows {
		parcels = append(parcels, row.ToModel())
	}
	return parcels, nil
}

func (r *parcelRepo) GetByOwner(ctx context.Context, userID int64, id string) (*models.Parcel, error) {
	var row dao.Parcel
	if err := r.db.WithContext(ctx).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrParcelNotFound
		}
		return nil, err
	}
	return row.ToModel(), nil
}

func (r *parcelRepo) GetByTrackingID(ctx context.Context, trackingID string) (*models.Parcel, error) {
	var row dao.Parcel
	if err := r.db.WithContext(ctx).Where("tracking_id = ?", trackingID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrParcelNotFound
		}
		return nil, err
	}
	return row.ToModel(), nil
}

func (r *parcelRepo) UpdateByOwner(ctx context.Context, userID int64, id string, input *models.UpdateParcelInput, now time.Time) (*models.Parcel, error) {
	var result *models.Parcel
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.Parcel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrParcelNotFound
			}
			return err
		}
		if input.TrackingID != nil && (row.Status == nil || *row.Status != models.ParcelStatusWaiting) {
			return ErrParcelNotEditable
		}
		updates := map[string]any{"updated_at": now}
		if input.TrackingID != nil {
			updates["tracking_id"] = *input.TrackingID
			row.TrackingID = input.TrackingID
		}
		if input.Description != nil {
			updates["description"] = *input.Description
			row.Description = input.Description
		}
		if input.Carrier != nil {
			updates["carrier"] = *input.Carrier
			row.Carrier = input.Carrier
		}
		if err := tx.Model(&row).Updates(updates).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrParcelExists
			}
			return err
		}
		row.UpdatedAt = &now
		result = row.ToModel()
		return nil
	})
	return result, err
}

func (r *parcelRepo) SetStatusByTrackingID(ctx context.Context, trackingID, status, boxID string, now time.Time) (*models.Parcel, error) {
	var result *models.Parcel
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.Parcel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("tracking_id = ?", trackingID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrParcelNotFound
			}
			return err
		}
		if row.Status == nil || *row.Status != models.ParcelStatusWaiting {
			return ErrParcelNotEditable
		}
		updates := map[string]any{"status": status, "updated_at": now}
		if status == models.ParcelStatusComplete {
			updates["completed_by_box_id"] = boxID
		}
		if err := tx.Model(&row).Updates(updates).Error; err != nil {
			return err
		}
		row.Status = &status
		row.UpdatedAt = &now
		if status == models.ParcelStatusComplete {
			row.CompletedByBoxID = &boxID
		}
		result = row.ToModel()
		return nil
	})
	return result, err
}

func (r *parcelRepo) DeleteIfWaiting(ctx context.Context, userID int64, id string) error {
	result := r.db.WithContext(ctx).Where("user_id = ? AND id = ? AND status = ?", userID, id, models.ParcelStatusWaiting).Delete(&dao.Parcel{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrParcelNotEditable
	}
	return nil
}
