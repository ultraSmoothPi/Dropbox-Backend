package repositories

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type AvatarStorage interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
	Get(ctx context.Context, key string) ([]byte, error)
	PublicURL(key string) string
}

type FileRepository interface {
	StoreAvatar(ctx context.Context, upload *models.AvatarUpload) (*models.StoredFile, error)
	StoreEventImage(ctx context.Context, boxID, eventID string, index int, upload *models.EventImage) (*models.StoredFile, error)
	StoreLogImage(ctx context.Context, boxID, eventID, kind string, index int, upload *models.EventImage) (*models.StoredFile, error)
	Read(ctx context.Context, key string) ([]byte, error)
	PublicURL(key string) string
	Delete(ctx context.Context, file *models.StoredFile) error
}

type fileRepo struct{ storage AvatarStorage }

func NewFileRepository(storage AvatarStorage) FileRepository { return &fileRepo{storage: storage} }

func (r *fileRepo) StoreAvatar(ctx context.Context, upload *models.AvatarUpload) (*models.StoredFile, error) {
	if upload == nil || upload.ContentType == nil || upload.Data == nil {
		return nil, errors.New("avatar image is required")
	}
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/gif": ".gif"}[*upload.ContentType]
	if extension == "" {
		return nil, errors.New("avatar must be a JPEG, PNG, or GIF image")
	}
	key := path.Join("avatars", uuid.NewString()+extension)
	if err := r.storage.Put(ctx, key, *upload.ContentType, *upload.Data); err != nil {
		return nil, err
	}
	return &models.StoredFile{Path: &key}, nil
}

func (r *fileRepo) StoreEventImage(ctx context.Context, boxID, eventID string, index int, upload *models.EventImage) (*models.StoredFile, error) {
	if upload == nil || upload.ContentType == nil || upload.Data == nil || index < 0 {
		return nil, errors.New("event image is required")
	}
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}[*upload.ContentType]
	if extension == "" {
		return nil, errors.New("event images must be JPEG or PNG")
	}
	key := path.Join("events", boxID, eventID, fmt.Sprintf("frame-%02d%s", index+1, extension))
	if err := r.storage.Put(ctx, key, *upload.ContentType, *upload.Data); err != nil {
		return nil, err
	}
	return &models.StoredFile{Path: &key}, nil
}

func (r *fileRepo) StoreLogImage(ctx context.Context, boxID, eventID, kind string, index int, upload *models.EventImage) (*models.StoredFile, error) {
	if upload == nil || upload.ContentType == nil || upload.Data == nil || index < 0 {
		return nil, errors.New("log image is required")
	}
	extension := map[string]string{"image/jpeg": ".jpg", "image/png": ".png"}[*upload.ContentType]
	if extension == "" {
		return nil, errors.New("log images must be JPEG or PNG")
	}
	key := path.Join("logs", boxID, eventID, fmt.Sprintf("%s-%02d%s", kind, index, extension))
	if err := r.storage.Put(ctx, key, *upload.ContentType, *upload.Data); err != nil {
		return nil, err
	}
	return &models.StoredFile{Path: &key}, nil
}

func (r *fileRepo) Read(ctx context.Context, key string) ([]byte, error) {
	return r.storage.Get(ctx, key)
}
func (r *fileRepo) PublicURL(key string) string { return r.storage.PublicURL(key) }

func (r *fileRepo) Delete(ctx context.Context, file *models.StoredFile) error {
	if file == nil || file.Path == nil || strings.TrimSpace(*file.Path) == "" {
		return nil
	}
	return r.storage.Delete(ctx, *file.Path)
}
