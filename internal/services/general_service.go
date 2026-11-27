package services

import (
	"context"

	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
)

type GeneralService interface {
	Liveness(ctx context.Context) error
	Readiness(ctx context.Context) error
}

type generalService struct {
	generalRepository repositories.GeneralRepository
}

func (s *generalService) Liveness(ctx context.Context) error {
	return nil
}

func (s *generalService) Readiness(ctx context.Context) error {
	return s.generalRepository.Readiness(ctx)
}

func NewGeneralService(
	generalRepository repositories.GeneralRepository,
) GeneralService {
	return &generalService{
		generalRepository: generalRepository,
	}
}
