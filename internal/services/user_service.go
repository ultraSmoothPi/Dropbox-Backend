package services

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrInvalidCredentials  = errors.New("invalid credentials")
	ErrInvalidRegistration = errors.New("invalid registration")
	ErrUserExists          = errors.New("user already exists")
)

type UserService interface {
	Authenticate(context.Context, *models.LoginCredentials) (*models.User, error)
	Register(context.Context, *models.RegistrationCredentials) (*models.User, error)
}
type userService struct {
	repo  repositories.UserRepository
	files repositories.FileRepository
}

func NewUserService(repo repositories.UserRepository, files repositories.FileRepository) UserService {
	return &userService{repo: repo, files: files}
}
func (s *userService) Authenticate(ctx context.Context, credentials *models.LoginCredentials) (*models.User, error) {
	if credentials == nil || credentials.Email == nil || credentials.Password == nil || *credentials.Email == "" || *credentials.Password == "" {
		return nil, ErrInvalidCredentials
	}
	email := strings.ToLower(strings.TrimSpace(*credentials.Email))
	user, err := s.repo.GetUser(ctx, email)
	if err != nil {
		return nil, err
	}
	if user == nil || user.PasswordHash == nil || bcrypt.CompareHashAndPassword([]byte(*user.PasswordHash), []byte(*credentials.Password)) != nil {
		return nil, ErrInvalidCredentials
	}
	return user, nil
}
func (s *userService) Register(ctx context.Context, input *models.RegistrationCredentials) (*models.User, error) {
	if input == nil || input.Username == nil || input.Email == nil || input.Password == nil || input.Avatar == nil {
		return nil, ErrInvalidRegistration
	}
	username := strings.TrimSpace(*input.Username)
	email := strings.ToLower(strings.TrimSpace(*input.Email))
	password := *input.Password
	address, err := mail.ParseAddress(email)
	if username == "" || len(username) > 64 || err != nil || address.Address != email || len(password) < 8 || len(password) > 72 || input.Avatar.ContentType == nil || input.Avatar.Data == nil || len(*input.Avatar.Data) == 0 {
		return nil, ErrInvalidRegistration
	}
	existing, err := s.repo.GetUser(ctx, email)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrUserExists
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	file, err := s.files.StoreAvatar(ctx, input.Avatar)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	avatarPath := ""
	if file.Path != nil {
		avatarPath = *file.Path
	}
	passwordHash := string(hash)
	user := &models.User{Username: &username, Email: &email, PasswordHash: &passwordHash, AvatarPath: &avatarPath, CreatedAt: &now, UpdatedAt: &now}
	if err = s.repo.CreateUser(ctx, user); err != nil {
		_ = s.files.Delete(context.WithoutCancel(ctx), file)
		if errors.Is(err, repositories.ErrDuplicateUser) {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return user, nil
}
