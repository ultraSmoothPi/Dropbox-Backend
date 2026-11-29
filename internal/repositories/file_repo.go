package repositories

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/google/uuid"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
)

type AvatarStorage interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	Delete(ctx context.Context, key string) error
}

type FileRepository interface {
	StoreAvatar(ctx context.Context, upload *models.AvatarUpload) (*models.StoredFile, error)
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

func (r *fileRepo) Delete(ctx context.Context, file *models.StoredFile) error {
	if file == nil || file.Path == nil || strings.TrimSpace(*file.Path) == "" {
		return nil
	}
	return r.storage.Delete(ctx, *file.Path)
}
