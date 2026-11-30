package handlers

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

// RequireDeviceCertificate validates the headers injected by Nginx after a
// successful mTLS handshake. The certificate common name is the drop box ID.
func RequireDeviceCertificate(c *fiber.Ctx) error {
	if c.Get("X-Device-Cert-Verify") != "SUCCESS" {
		return fiber.NewError(fiber.StatusUnauthorized, "valid device certificate required")
	}
	deviceID := certificateCommonName(c.Get("X-Device-Cert-Subject"))
	if _, err := uuid.Parse(deviceID); err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "valid device identity required")
	}
	c.Locals("authenticatedDeviceID", deviceID)
	return c.Next()
}

func certificateCommonName(subject string) string {
	for _, attribute := range strings.Split(subject, ",") {
		key, value, found := strings.Cut(strings.TrimSpace(attribute), "=")
		if found && key == "CN" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}
