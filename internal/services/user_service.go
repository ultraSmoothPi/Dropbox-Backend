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
	ErrInvalidProfile      = errors.New("invalid profile update")
	ErrUserExists          = errors.New("user already exists")
	ErrUserNotFound        = errors.New("user not found")
)

type UserService interface {
	Authenticate(context.Context, *models.LoginCredentials) (*models.User, error)
	GetByID(context.Context, int64) (*models.User, error)
	Register(context.Context, *models.RegistrationCredentials) (*models.User, error)
	UpdateProfile(context.Context, int64, *models.ProfileUpdate) (*models.User, error)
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
func (s *userService) GetByID(ctx context.Context, id int64) (*models.User, error) {
	if id <= 0 {
		return nil, ErrUserNotFound
	}
	return s.repo.GetUserByID(ctx, id)
}
func (s *userService) UpdateProfile(ctx context.Context, id int64, input *models.ProfileUpdate) (*models.User, error) {
	if id <= 0 || input == nil {
		return nil, ErrInvalidProfile
	}
	user, err := s.repo.GetUserByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, ErrUserNotFound
	}

	var uploaded *models.StoredFile
	if input.Avatar != nil {
		uploaded, err = s.files.StoreAvatar(ctx, input.Avatar)
		if err != nil {
			return nil, err
		}
	}

	if input.Username != nil {
		username := strings.TrimSpace(*input.Username)
		if username == "" || len(username) > 64 {
			if uploaded != nil {
				_ = s.files.Delete(context.WithoutCancel(ctx), uploaded)
			}
			return nil, ErrInvalidProfile
		}
		user.Username = &username
	}

	now := time.Now().UTC()
	user.UpdatedAt = &now
	previousAvatar := user.AvatarPath
	if uploaded != nil {
		avatarPath := ""
		if uploaded.Path != nil {
			avatarPath = *uploaded.Path
		}
		user.AvatarPath = &avatarPath
	}
	if err := s.repo.UpdateUser(ctx, user); err != nil {
		if uploaded != nil {
			_ = s.files.Delete(context.WithoutCancel(ctx), uploaded)
		}
		return nil, err
	}
	if uploaded != nil && previousAvatar != nil && *previousAvatar != "" {
		_ = s.files.Delete(context.WithoutCancel(ctx), &models.StoredFile{Path: previousAvatar})
	}
	return user, nil
}
func (s *userService) Register(ctx context.Context, input *models.RegistrationCredentials) (*models.User, error) {
	if input == nil || input.Username == nil || input.Email == nil || input.Password == nil {
		return nil, ErrInvalidRegistration
	}
	username := strings.TrimSpace(*input.Username)
	email := strings.ToLower(strings.TrimSpace(*input.Email))
	password := *input.Password
	address, err := mail.ParseAddress(email)
	if username == "" || len(username) > 64 || err != nil || address.Address != email || len(password) < 8 || len(password) > 72 {
		return nil, ErrInvalidRegistration
	}
	if input.Avatar != nil && (input.Avatar.ContentType == nil || input.Avatar.Data == nil || len(*input.Avatar.Data) == 0) {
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
	var file *models.StoredFile
	if input.Avatar != nil {
		file, err = s.files.StoreAvatar(ctx, input.Avatar)
		if err != nil {
			return nil, err
		}
	}
	now := time.Now().UTC()
	avatarPath := ""
	if file != nil && file.Path != nil {
		avatarPath = *file.Path
	}
	passwordHash := string(hash)
	user := &models.User{Username: &username, Email: &email, PasswordHash: &passwordHash, AvatarPath: &avatarPath, CreatedAt: &now, UpdatedAt: &now}
	if err = s.repo.CreateUser(ctx, user); err != nil {
		if file != nil {
			_ = s.files.Delete(context.WithoutCancel(ctx), file)
		}
		if errors.Is(err, repositories.ErrDuplicateUser) {
			return nil, ErrUserExists
		}
		return nil, err
	}
	return user, nil
}
