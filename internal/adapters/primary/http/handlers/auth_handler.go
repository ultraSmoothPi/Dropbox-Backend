package handlers

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/dto"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/models"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

const (
	accessTokenCookie = "dropbox_access_token"
	accessTokenIssuer = "smart-dropbox-api"
	accessTokenTTL    = 12 * time.Hour
	sessionClaimsKey  = "session_claims"
)

type AuthHandler struct {
	service       services.UserService
	secret        []byte
	secureCookie  bool
	avatarBaseURL string
}

type jwtHeader struct {
	Algorithm string `json:"alg"`
	Type      string `json:"typ"`
}
type jwtClaims struct {
	Subject    string `json:"sub"`
	Email      string `json:"email"`
	Username   string `json:"username,omitempty"`
	AvatarPath string `json:"avatarPath,omitempty"`
	Issuer     string `json:"iss"`
	IssuedAt   int64  `json:"iat"`
	ExpiresAt  int64  `json:"exp"`
}

func NewAuthHandler(service services.UserService, cfg *config.Config) *AuthHandler {
	secret := []byte(cfg.JWTSecret)
	if len(secret) < 32 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			panic("cannot initialize JWT signing key")
		}
	}
	avatarBaseURL, _ := url.JoinPath(cfg.SeaweedFS.PublicURL, cfg.SeaweedFS.RootPath)
	return &AuthHandler{service: service, secret: secret, secureCookie: cfg.Env == "prod", avatarBaseURL: avatarBaseURL}
}

func (h *AuthHandler) Login(c *fiber.Ctx) error {
	var request dto.LoginRequestDTO
	if err := c.BodyParser(&request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "invalid request")
	}
	user, err := h.service.Authenticate(c.UserContext(), request.ToModel())
	if errors.Is(err, services.ErrInvalidCredentials) {
		return fiber.NewError(fiber.StatusUnauthorized, "invalid email or password")
	}
	if err != nil {
		return err
	}
	if user.ID == nil || user.Email == nil {
		return fiber.NewError(fiber.StatusInternalServerError, "invalid user record")
	}

	now := time.Now().UTC()
	token, expires := h.issueJWT(user, now, now.Add(accessTokenTTL))
	if token == "" {
		return fiber.NewError(fiber.StatusInternalServerError, "could not create session")
	}
	sameSite := "Lax"
	if h.secureCookie {
		sameSite = "None"
	}
	c.Cookie(&fiber.Cookie{Name: accessTokenCookie, Value: token, Path: "/", HTTPOnly: true, Secure: h.secureCookie, SameSite: sameSite, Expires: expires, MaxAge: int(accessTokenTTL.Seconds())})
	response := h.userResponse(user)
	return c.JSON(dto.GeneralResponse[dto.LoginResponseDTO]{Data: response})
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	avatar, err := h.avatarUpload(c, true)
	if err != nil {
		return err
	}
	request := dto.RegisterRequestDTO{Username: c.FormValue("username"), Email: c.FormValue("email"), Password: c.FormValue("password")}
	user, err := h.service.Register(c.UserContext(), request.ToModel(avatar))
	if errors.Is(err, services.ErrInvalidRegistration) {
		return fiber.NewError(fiber.StatusBadRequest, "username, valid email, password (8–72 characters), and avatar are required")
	}
	if errors.Is(err, services.ErrUserExists) {
		return fiber.NewError(fiber.StatusConflict, "an account with this email already exists")
	}
	if err != nil {
		return err
	}
	if user.ID == nil || user.Email == nil {
		return fiber.NewError(fiber.StatusInternalServerError, "could not create account")
	}
	now := time.Now().UTC()
	token, expires := h.issueJWT(user, now, now.Add(accessTokenTTL))
	if token == "" {
		return fiber.NewError(fiber.StatusInternalServerError, "could not create session")
	}
	sameSite := "Lax"
	if h.secureCookie {
		sameSite = "None"
	}
	c.Cookie(&fiber.Cookie{Name: accessTokenCookie, Value: token, Path: "/", HTTPOnly: true, Secure: h.secureCookie, SameSite: sameSite, Expires: expires, MaxAge: int(accessTokenTTL.Seconds())})
	response := dto.RegisterResponseDTO(h.userResponse(user))
	return c.Status(fiber.StatusCreated).JSON(dto.GeneralResponse[dto.RegisterResponseDTO]{Data: response})
}

func (h *AuthHandler) Logout(c *fiber.Ctx) error {
	sameSite := "Lax"
	if h.secureCookie {
		sameSite = "None"
	}
	c.Cookie(&fiber.Cookie{Name: accessTokenCookie, Value: "", Path: "/", HTTPOnly: true, Secure: h.secureCookie, SameSite: sameSite, Expires: time.Unix(0, 0), MaxAge: -1})
	return c.SendStatus(fiber.StatusNoContent)
}

func (h *AuthHandler) Session(c *fiber.Ctx) error {
	claims, err := h.validateJWT(tokenFromRequest(c))
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	user, err := h.service.GetByID(c.UserContext(), id)
	if err != nil {
		return err
	}
	if user == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	return c.JSON(dto.GeneralResponse[dto.LoginResponseDTO]{Data: h.userResponse(user)})
}

func (h *AuthHandler) UpdateProfile(c *fiber.Ctx) error {
	claims, ok := c.Locals(sessionClaimsKey).(*jwtClaims)
	if !ok || claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	avatar, err := h.avatarUpload(c, false)
	if err != nil {
		return err
	}
	var username *string
	if value := strings.TrimSpace(c.FormValue("username")); value != "" {
		username = &value
	}
	user, err := h.service.UpdateProfile(c.UserContext(), id, &models.ProfileUpdate{Username: username, Avatar: avatar})
	if errors.Is(err, services.ErrInvalidProfile) {
		return fiber.NewError(fiber.StatusBadRequest, "username must be between 1 and 64 characters")
	}
	if errors.Is(err, services.ErrUserNotFound) {
		return fiber.NewError(fiber.StatusNotFound, "user not found")
	}
	if err != nil {
		return err
	}
	return c.JSON(dto.GeneralResponse[dto.LoginResponseDTO]{Data: h.userResponse(user)})
}

func (h *AuthHandler) avatarUpload(c *fiber.Ctx, required bool) (*models.AvatarUpload, error) {
	const maxAvatarBytes = 5 << 20
	avatarFile, err := c.FormFile("avatar")
	if err != nil || avatarFile.Size == 0 {
		if required {
			return nil, fiber.NewError(fiber.StatusBadRequest, "avatar image is required and must be 5 MB or smaller")
		}
		return nil, nil
	}
	if avatarFile.Size > maxAvatarBytes {
		return nil, fiber.NewError(fiber.StatusBadRequest, "avatar image must be 5 MB or smaller")
	}
	file, err := avatarFile.Open()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusBadRequest, "invalid avatar image")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil || len(data) > maxAvatarBytes {
		return nil, fiber.NewError(fiber.StatusBadRequest, "avatar image is too large")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 4096 || config.Height > 4096 {
		return nil, fiber.NewError(fiber.StatusBadRequest, "avatar must be a valid JPEG, PNG, or GIF image")
	}
	contentType := map[string]string{"jpeg": "image/jpeg", "png": "image/png", "gif": "image/gif"}[format]
	if contentType == "" {
		return nil, fiber.NewError(fiber.StatusBadRequest, "avatar must be a JPEG, PNG, or GIF image")
	}
	return &models.AvatarUpload{ContentType: &contentType, Data: &data}, nil
}

func (h *AuthHandler) userResponse(user *models.User) dto.LoginResponseDTO {
	var response dto.LoginResponseDTO
	response.FromModel(user)
	response.AvatarURL = nil
	if user.AvatarPath != nil && *user.AvatarPath != "" {
		if avatarURL, err := url.JoinPath(h.avatarBaseURL, *user.AvatarPath); err == nil {
			response.AvatarURL = &avatarURL
		}
	}
	return response
}

func (h *AuthHandler) issueJWT(user *models.User, issued, expires time.Time) (string, time.Time) {
	header, err := json.Marshal(jwtHeader{Algorithm: "HS256", Type: "JWT"})
	if err != nil {
		return "", time.Time{}
	}
	username, avatarPath := "", ""
	if user.Username != nil {
		username = *user.Username
	}
	if user.AvatarPath != nil {
		avatarPath = *user.AvatarPath
	}
	claims, err := json.Marshal(jwtClaims{Subject: strconv.FormatInt(*user.ID, 10), Email: *user.Email, Username: username, AvatarPath: avatarPath, Issuer: accessTokenIssuer, IssuedAt: issued.Unix(), ExpiresAt: expires.Unix()})
	if err != nil {
		return "", time.Time{}
	}
	unsigned := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(claims)
	mac := hmac.New(sha256.New, h.secret)
	_, _ = mac.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), expires
}

func (h *AuthHandler) RequireSession(c *fiber.Ctx) error {
	claims, err := h.validateJWT(tokenFromRequest(c))
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	id, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "authentication required")
	}
	c.Locals("authenticatedUserID", id)
	return c.Next()
}

func tokenFromRequest(c *fiber.Ctx) string {
	if token := c.Cookies(accessTokenCookie); token != "" {
		return token
	}
	authorization := strings.Fields(c.Get(fiber.HeaderAuthorization))
	if len(authorization) == 2 && strings.EqualFold(authorization[0], "Bearer") {
		return authorization[1]
	}
	return ""
}

func (h *AuthHandler) validateJWT(token string) (*jwtClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid JWT")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, h.secret)
	_, _ = mac.Write([]byte(unsigned))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(signature, mac.Sum(nil)) {
		return nil, errors.New("invalid signature")
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("invalid header")
	}
	var header jwtHeader
	if json.Unmarshal(headerBytes, &header) != nil || header.Algorithm != "HS256" || header.Type != "JWT" {
		return nil, errors.New("invalid header")
	}
	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("invalid claims")
	}
	var claims jwtClaims
	if json.Unmarshal(claimsBytes, &claims) != nil || claims.Issuer != accessTokenIssuer || claims.Email == "" || claims.IssuedAt > time.Now().Add(time.Minute).Unix() || claims.ExpiresAt <= time.Now().Unix() {
		return nil, errors.New("expired or invalid claims")
	}
	if _, err := strconv.ParseInt(claims.Subject, 10, 64); err != nil {
		return nil, errors.New("invalid subject")
	}
	return &claims, nil
}
