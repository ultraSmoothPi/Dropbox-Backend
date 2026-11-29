package repositories

import (
	"context"
	"errors"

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
