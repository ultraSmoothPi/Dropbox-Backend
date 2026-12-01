package repositories

import (
	"context"
	"errors"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm/dao"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"gorm.io/gorm"
)

var ErrDuplicateUser = errors.New("duplicate user")

type UserRepository interface {
	GetUser(ctx context.Context, email string) (*models.User, error)
	GetUserByID(ctx context.Context, id int64) (*models.User, error)
	CreateUser(ctx context.Context, user *models.User) error
	UpdateUser(ctx context.Context, user *models.User) error
	StartLineLink(ctx context.Context, userID int64, codeHash string, expires time.Time) error
	CompleteLineLink(ctx context.Context, codeHash, lineUserID string, now time.Time) error
	UnlinkLineUser(ctx context.Context, userID int64) error
	GetUserByLineUserID(ctx context.Context, lineUserID string) (*models.User, error)
	UnlinkLineUserID(ctx context.Context, lineUserID string) error
}

type userRepo struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) UserRepository { return &userRepo{db: db} }
func (r *userRepo) GetUser(ctx context.Context, email string) (*models.User, error) {
	var row dao.User
	if err := r.db.WithContext(ctx).Where("email = ?", email).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *userRepo) GetUserByID(ctx context.Context, id int64) (*models.User, error) {
	var row dao.User
	if err := r.db.WithContext(ctx).Where("id = ?", id).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row.ToModel(), nil
}
func (r *userRepo) CreateUser(ctx context.Context, user *models.User) error {
	var row dao.User
	row.FromModel(user)
	err := r.db.WithContext(ctx).Create(&row).Error
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return ErrDuplicateUser
	}
	if err == nil {
		user.ID = row.ID
	}
	return err
}
func (r *userRepo) UpdateUser(ctx context.Context, user *models.User) error {
	var row dao.User
	row.FromModel(user)
	return r.db.WithContext(ctx).Save(&row).Error
}

var (
	ErrLineAccountAlreadyLinked = errors.New("line account is already linked")
	ErrLineLinkExpired          = errors.New("line link session expired")
)

func (r *userRepo) StartLineLink(ctx context.Context, userID int64, codeHash string, expires time.Time) error {
	result := r.db.WithContext(ctx).Model(&dao.User{}).Where("id = ? AND line_user_id IS NULL", userID).Updates(map[string]any{
		"line_link_code_hash": codeHash, "line_link_expires_at": expires, "updated_at": time.Now().UTC(),
	})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrLineAccountAlreadyLinked
	}
	return nil
}

func (r *userRepo) CompleteLineLink(ctx context.Context, codeHash, lineUserID string, now time.Time) error {
	result := r.db.WithContext(ctx).Model(&dao.User{}).Where("line_link_code_hash = ? AND line_link_expires_at > ? AND line_user_id IS NULL", codeHash, now).Updates(map[string]any{
		"line_user_id": lineUserID, "line_link_code_hash": nil, "line_link_expires_at": nil, "updated_at": now,
	})
	if errors.Is(result.Error, gorm.ErrDuplicatedKey) {
		return ErrLineAccountAlreadyLinked
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrLineLinkExpired
	}
	return nil
}

func (r *userRepo) UnlinkLineUser(ctx context.Context, userID int64) error {
	return r.db.WithContext(ctx).Model(&dao.User{}).Where("id = ?", userID).Updates(map[string]any{
		"line_user_id": nil, "line_link_code_hash": nil, "line_link_expires_at": nil, "updated_at": time.Now().UTC(),
	}).Error
}

func (r *userRepo) GetUserByLineUserID(ctx context.Context, lineUserID string) (*models.User, error) {
	var row dao.User
	if err := r.db.WithContext(ctx).Where("line_user_id = ?", lineUserID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row.ToModel(), nil
}

// UnlinkLineUserID removes a LINE account by its LINE user ID, used when the
// user blocks the official account.
func (r *userRepo) UnlinkLineUserID(ctx context.Context, lineUserID string) error {
	return r.db.WithContext(ctx).Model(&dao.User{}).Where("line_user_id = ?", lineUserID).Updates(map[string]any{
		"line_user_id": nil, "line_link_code_hash": nil, "line_link_expires_at": nil, "updated_at": time.Now().UTC(),
	}).Error
}
