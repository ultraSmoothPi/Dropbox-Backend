package repositories

import (
	"context"

	"gorm.io/gorm"
)

// GeneralRepository holds health checks against the backend's dependencies.
type GeneralRepository interface {
	// Readiness returns an error if the database cannot be reached.
	Readiness(ctx context.Context) error
}

type generalRepository struct {
	db *gorm.DB
}

func (r *generalRepository) Readiness(ctx context.Context) error {
	sqlDB, err := r.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

func NewGeneralRepository(db *gorm.DB) GeneralRepository {
	return &generalRepository{db: db}
}
