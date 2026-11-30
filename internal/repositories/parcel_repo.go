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
	ErrParcelWrongBox    = errors.New("parcel is assigned to a different box")
)

type ParcelRepository interface {
	Create(context.Context, *models.Parcel) error
	ListByOwner(context.Context, int64) ([]*models.Parcel, error)
	GetByOwner(context.Context, int64, string) (*models.Parcel, error)
	GetByTrackingIDForBox(context.Context, string, string) (*models.Parcel, error)
	UpdateByOwner(context.Context, int64, string, *models.UpdateParcelInput, time.Time) (*models.Parcel, error)
	SetStatusByTrackingID(context.Context, string, string, string, time.Time) (*models.Parcel, error)
	DeleteIfWaiting(context.Context, int64, string) error
}

type parcelRepo struct{ db *gorm.DB }

func NewParcelRepository(db *gorm.DB) ParcelRepository { return &parcelRepo{db: db} }

func parcelBoxLinks(parcelID string, boxIDs []string) []dao.ParcelBox {
	links := make([]dao.ParcelBox, 0, len(boxIDs))
	for _, boxID := range boxIDs {
		id := boxID
		links = append(links, dao.ParcelBox{ParcelID: &parcelID, BoxID: &id})
	}
	return links
}

func (r *parcelRepo) Create(ctx context.Context, parcel *models.Parcel) error {
	var row dao.Parcel
	row.FromModel(parcel)
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrDuplicatedKey) {
				return ErrParcelExists
			}
			return err
		}
		if row.ID == nil {
			return ErrParcelNotFound
		}
		links := parcelBoxLinks(*row.ID, parcel.BoxIDs)
		if len(links) == 0 {
			return nil
		}
		return tx.Create(&links).Error
	})
	if err != nil {
		return err
	}
	parcel.ID = row.ID
	return nil
}

func (r *parcelRepo) ListByOwner(ctx context.Context, userID int64) ([]*models.Parcel, error) {
	var rows []dao.Parcel
	if err := r.db.WithContext(ctx).Preload("Boxes").Where("user_id = ?", userID).Order("created_at DESC").Find(&rows).Error; err != nil {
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
	if err := r.db.WithContext(ctx).Preload("Boxes").Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrParcelNotFound
		}
		return nil, err
	}
	return row.ToModel(), nil
}

func (r *parcelRepo) GetByTrackingIDForBox(ctx context.Context, trackingID, boxID string) (*models.Parcel, error) {
	var row dao.Parcel
	err := r.db.WithContext(ctx).Preload("Boxes").
		Where("tracking_id = ?", trackingID).
		Where("NOT EXISTS (SELECT 1 FROM parcel_boxes pb WHERE pb.parcel_id = parcels.id) OR EXISTS (SELECT 1 FROM parcel_boxes pb WHERE pb.parcel_id = parcels.id AND pb.box_id = ?)", boxID).
		First(&row).Error
	if err != nil {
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
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Boxes").Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrParcelNotFound
			}
			return err
		}
		waiting := row.Status != nil && *row.Status == models.ParcelStatusWaiting
		if (input.TrackingID != nil || input.BoxIDs != nil) && !waiting {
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
		if input.BoxIDs != nil {
			if err := tx.Where("parcel_id = ?", id).Delete(&dao.ParcelBox{}).Error; err != nil {
				return err
			}
			links := parcelBoxLinks(id, *input.BoxIDs)
			if len(links) > 0 {
				if err := tx.Create(&links).Error; err != nil {
					return err
				}
			}
			row.Boxes = links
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
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Boxes").Where("tracking_id = ?", trackingID).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrParcelNotFound
			}
			return err
		}
		if row.ID != nil {
			var total int64
			if err := tx.Model(&dao.ParcelBox{}).Where("parcel_id = ?", *row.ID).Count(&total).Error; err != nil {
				return err
			}
			if total > 0 {
				var match int64
				if err := tx.Model(&dao.ParcelBox{}).Where("parcel_id = ? AND box_id = ?", *row.ID, boxID).Count(&match).Error; err != nil {
					return err
				}
				if match == 0 {
					return ErrParcelWrongBox
				}
			}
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
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.Parcel
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrParcelNotFound
			}
			return err
		}
		if row.Status == nil || *row.Status != models.ParcelStatusWaiting {
			return ErrParcelNotEditable
		}
		if err := tx.Where("parcel_id = ?", id).Delete(&dao.ParcelBox{}).Error; err != nil {
			return err
		}
		return tx.Where("id = ?", id).Delete(&dao.Parcel{}).Error
	})
}
