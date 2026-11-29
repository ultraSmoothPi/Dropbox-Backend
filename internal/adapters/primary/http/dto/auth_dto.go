package dto

import "github.com/ultrasmoothpi/dropbox-backend/internal/models"

type LoginRequestDTO struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (d LoginRequestDTO) ToModel() *models.LoginCredentials {
	return &models.LoginCredentials{Email: &d.Email, Password: &d.Password}
}

type RegisterRequestDTO struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (d RegisterRequestDTO) ToModel(avatar *models.AvatarUpload) *models.RegistrationCredentials {
	return &models.RegistrationCredentials{Username: &d.Username, Email: &d.Email, Password: &d.Password, Avatar: avatar}
}

type LoginResponseDTO struct {
	ID        *int64  `json:"id"`
	Username  *string `json:"username"`
	Email     *string `json:"email"`
	AvatarURL *string `json:"avatarUrl"`
}

func (d *LoginResponseDTO) FromModel(user *models.User) {
	d.ID = user.ID
	d.Username = user.Username
	d.Email = user.Email
	d.AvatarURL = user.AvatarPath
}

type RegisterResponseDTO = LoginResponseDTO
