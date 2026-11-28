package gorm

import (
	"net/url"
	"testing"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

// A password full of special characters must survive the trip into the
// connection URL and back without being cut off or changed.
func TestBuildDSNEscapesSpecialCharacters(t *testing.T) {
	cfg := config.DatabaseConfig{
		Host:     "db.internal",
		Port:     5432,
		Username: "app user",
		Password: `p@ss:w/rd?#% 'x"`,
		Name:     "smart_dropbox",
		SSLMode:  "require",
	}

	parsed, err := url.Parse(buildDSN(cfg))
	if err != nil {
		t.Fatalf("DSN is not a valid URL: %v", err)
	}

	password, _ := parsed.User.Password()
	checks := map[string][2]string{
		"username": {parsed.User.Username(), cfg.Username},
		"password": {password, cfg.Password},
		"host":     {parsed.Host, "db.internal:5432"},
		"database": {parsed.Path, "/smart_dropbox"},
		"sslmode":  {parsed.Query().Get("sslmode"), "require"},
	}
	for name, c := range checks {
		if c[0] != c[1] {
			t.Errorf("%s = %q, want %q", name, c[0], c[1])
		}
	}
}
