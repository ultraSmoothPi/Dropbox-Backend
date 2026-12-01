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
	ErrDropBoxNotFound       = errors.New("drop box not found")
	ErrClaimTokenInvalid     = errors.New("claim token is invalid or expired")
	ErrDropBoxAlreadyClaimed = errors.New("drop box is already onboarded")
)

type DropBoxRepository interface {
	Create(context.Context, *models.DropBox) error
	ListByOwner(context.Context, int64) ([]*models.DropBox, error)
	GetByOwner(context.Context, int64, string) (*models.DropBox, error)
	GetByDeviceTokenHash(context.Context, string) (*models.DropBox, error)
	SetClaimToken(context.Context, int64, string, string, time.Time) error
	GetPendingClaim(context.Context, string, time.Time) (*models.DropBox, error)
	ConsumeClaim(context.Context, string, time.Time, string, time.Time, string) (*models.DropBox, error)
	UpdateDeviceStatus(context.Context, string, string, time.Time) (bool, error)
	TouchLastSeen(context.Context, string, time.Time) error
	UpdateByOwner(context.Context, int64, string, string, string, time.Time) (*models.DropBox, error)
	DeleteByOwner(context.Context, int64, string) error
	GetClaimedByID(context.Context, string) (*models.DropBox, error)
}

type dropboxRepo struct{ db *gorm.DB }

func NewDropBoxRepository(db *gorm.DB) DropBoxRepository { return &dropboxRepo{db: db} }
func (r *dropboxRepo) Create(ctx context.Context, box *models.DropBox) error {
	var row dao.DropBox
	row.FromModel(box)
	if err := r.db.WithContext(ctx).Create(&row).Error; err != nil {
		return err
	}
	box.ID = row.ID
	return nil
}
func (r *dropboxRepo) ListByOwner(ctx context.Context, userID int64) ([]*models.DropBox, error) {
	var rows []dao.DropBox
	if err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	result := make([]*models.DropBox, 0, len(rows))
	for _, row := range rows {
		result = append(result, row.ToModel())
	}
	return result, nil
}
func (r *dropboxRepo) GetByOwner(ctx context.Context, userID int64, id string) (*models.DropBox, error) {
	var row dao.DropBox
	if err := r.db.WithContext(ctx).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDropBoxNotFound
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *dropboxRepo) GetByDeviceTokenHash(ctx context.Context, tokenHash string) (*models.DropBox, error) {
	var row dao.DropBox
	if err := r.db.WithContext(ctx).Where("device_api_token_hash = ?", tokenHash).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *dropboxRepo) SetClaimToken(ctx context.Context, userID int64, id, tokenHash string, expires time.Time) error {
	now := time.Now().UTC()
	result := r.db.WithContext(ctx).Model(&dao.DropBox{}).Where("user_id = ? AND id = ? AND claimed_at IS NULL", userID, id).Updates(map[string]any{"claim_token_hash": tokenHash, "claim_expires_at": expires, "status": "not_onboarded", "updated_at": now})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrDropBoxNotFound
	}
	return nil
}

func (r *dropboxRepo) UpdateDeviceStatus(ctx context.Context, id, status string, at time.Time) (bool, error) {
	result := r.db.WithContext(ctx).Model(&dao.DropBox{}).
		Where("id = ? AND claimed_at IS NOT NULL AND status IS DISTINCT FROM ?", id, status).
		Updates(map[string]any{"status": status, "last_seen_at": at, "updated_at": at})
	return result.RowsAffected > 0, result.Error
}

// TouchLastSeen records heartbeat liveness without changing the presence
// status, which remains owned by the retained status topic and broker LWT.
func (r *dropboxRepo) TouchLastSeen(ctx context.Context, id string, at time.Time) error {
	result := r.db.WithContext(ctx).Model(&dao.DropBox{}).Where("id = ? AND claimed_at IS NOT NULL", id).Updates(map[string]any{"last_seen_at": at, "updated_at": at})
	return result.Error
}

func (r *dropboxRepo) GetClaimedByID(ctx context.Context, id string) (*models.DropBox, error) {
	var row dao.DropBox
	if err := r.db.WithContext(ctx).Where("id = ? AND claimed_at IS NOT NULL", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrDropBoxNotFound
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *dropboxRepo) GetPendingClaim(ctx context.Context, tokenHash string, now time.Time) (*models.DropBox, error) {
	var row dao.DropBox
	if err := r.db.WithContext(ctx).Where("claim_token_hash = ? AND claim_expires_at > ? AND claimed_at IS NULL", tokenHash, now).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrClaimTokenInvalid
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *dropboxRepo) ConsumeClaim(ctx context.Context, tokenHash string, now time.Time, serial string, certExpiry time.Time, deviceTokenHash string) (*models.DropBox, error) {
	var result *models.DropBox
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.DropBox
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("claim_token_hash = ? AND claim_expires_at > ? AND claimed_at IS NULL", tokenHash, now).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrClaimTokenInvalid
			}
			return err
		}
		status := "offline"
		updates := map[string]any{"claim_token_hash": nil, "claim_expires_at": nil, "claimed_at": now, "certificate_serial": serial, "certificate_expires_at": certExpiry, "device_api_token_hash": deviceTokenHash, "status": status, "updated_at": now}
		if err := tx.Model(&row).Updates(updates).Error; err != nil {
			return err
		}
		row.ClaimTokenHash = nil
		row.ClaimExpiresAt = nil
		row.ClaimedAt = &now
		row.CertificateSerial = &serial
		row.CertificateExpiresAt = &certExpiry
		row.DeviceAPITokenHash = &deviceTokenHash
		row.Status = &status
		row.UpdatedAt = &now
		result = row.ToModel()
		return nil
	})
	return result, err
}

func (r *dropboxRepo) UpdateByOwner(ctx context.Context, userID int64, id, name, location string, now time.Time) (*models.DropBox, error) {
	var result *models.DropBox
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.DropBox
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDropBoxNotFound
			}
			return err
		}
		if err := tx.Model(&row).Updates(map[string]any{"name": name, "location": location, "updated_at": now}).Error; err != nil {
			return err
		}
		row.Name = &name
		row.Location = &location
		row.UpdatedAt = &now
		result = row.ToModel()
		return nil
	})
	return result, err
}

func (r *dropboxRepo) DeleteByOwner(ctx context.Context, userID int64, id string) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row dao.DropBox
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("user_id = ? AND id = ?", userID, id).First(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrDropBoxNotFound
			}
			return err
		}
		if err := tx.Where("box_id = ?", id).Delete(&dao.ParcelBox{}).Error; err != nil {
			return err
		}
		return tx.Where("user_id = ? AND id = ?", userID, id).Delete(&dao.DropBox{}).Error
	})
}
