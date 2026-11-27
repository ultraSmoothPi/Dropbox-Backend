package repositories

import "context"

type GeneralRepository interface {
	Readiness(ctx context.Context) error
}

type generalRepository struct {
}

func (s *generalRepository) Readiness(ctx context.Context) error {
	return nil
}

func NewGeneralRepository() GeneralRepository {
	return &generalRepository{}
}
