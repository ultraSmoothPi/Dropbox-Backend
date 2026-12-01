package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"github.com/rs/zerolog/log"
)

type Config struct {
	Env       string `envconfig:"ENV" default:"local"`
	AppName   string `envconfig:"APP_NAME" default:"smart-dropbox-backend"`
	Debug     bool   `envconfig:"DEBUG" default:"false"`
	JWTSecret string `envconfig:"JWT_SECRET"`
	WebOrigin string `envconfig:"WEB_ORIGIN" default:"http://localhost:3000"`
	// WebURL is the frontend base used in links sent to users (LINE buttons).
	// Empty means the first entry of WEB_ORIGIN.
	WebURL string `envconfig:"WEB_URL"`
	// PublicAPIURL is this API's externally reachable base URL. LINE fetches
	// notification images from it, so it must be HTTPS in production.
	PublicAPIURL string `envconfig:"PUBLIC_API_URL" default:"http://localhost:8080"`

	HTTP         HTTPConfig      `envconfig:"HTTP"`
	MQTT         MQTTConfig      `envconfig:"MQTT"`
	Database     DatabaseConfig  `envconfig:"DB"`
	SeaweedFS    SeaweedFSConfig `envconfig:"SEAWEED_FS"`
	Device       DeviceConfig    `envconfig:"DEVICE"`
	GeminiAPIKey string          `envconfig:"GEMINI_API_KEY"`
	GeminiModel  string          `envconfig:"GEMINI_MODEL" default:"gemini-3.5-flash-lite"`
	Line         LineConfig      `envconfig:"LINE"`
}

type LineConfig struct {
	ChannelAccessToken string `envconfig:"CHANNEL_ACCESS_TOKEN"`
	LoginChannelID     string `envconfig:"LOGIN_CHANNEL_ID"`
	LIFFID             string `envconfig:"LIFF_ID"`
	// ChannelSecret verifies the X-Line-Signature header of webhook calls.
	ChannelSecret string `envconfig:"CHANNEL_SECRET"`
	// ImageSigningKey signs the short-lived image URLs embedded in LINE
	// messages. Empty falls back to JWT_SECRET.
	ImageSigningKey string        `envconfig:"IMAGE_SIGNING_KEY"`
	ImageURLTTL     time.Duration `envconfig:"IMAGE_URL_TTL" default:"168h"`
	// AlertCooldown is the minimum gap between repeated person.detected or
	// box.tampered notifications for the same box (both fire in bursts).
	AlertCooldown time.Duration `envconfig:"ALERT_COOLDOWN" default:"5m"`
}

type HTTPConfig struct {
	Port string `envconfig:"PORT" default:"8080"`
}

type MQTTConfig struct {
	BrokerURL string `envconfig:"BROKER_URL"`
	ClientID  string `envconfig:"CLIENT_ID" default:"smart-dropbox-backend"`
	Username  string `envconfig:"USERNAME"`
	Password  string `envconfig:"PASSWORD"`
	Topics    string `envconfig:"TOPICS" default:"dropbox/+/logs,dropbox/+/status,dropbox/+/heartbeat"`
	QoS       byte   `envconfig:"QOS" default:"1"`
	MTLSURL   string `envconfig:"MTLS_URL" default:"mqtts://localhost:8884"`
}

type DeviceConfig struct {
	CACertPath string        `envconfig:"CA_CERT_PATH"`
	CAKeyPath  string        `envconfig:"CA_KEY_PATH"`
	CertTTL    time.Duration `envconfig:"CERT_TTL" default:"2160h"`
	ClaimTTL   time.Duration `envconfig:"CLAIM_TTL" default:"10m"`
}

type SeaweedFSConfig struct {
	FilerURL  string `envconfig:"FILER_URL" default:"http://localhost:8888"`
	PublicURL string `envconfig:"PUBLIC_URL" default:"http://localhost:8888"`
	RootPath  string `envconfig:"ROOT_PATH" default:"/smart-dropbox"`
}

type DatabaseConfig struct {
	Host     string `envconfig:"HOST" default:"localhost"`
	Port     int    `envconfig:"PORT" default:"5432"`
	Username string `envconfig:"USERNAME" default:"postgres"`
	Password string `envconfig:"PASSWORD" default:"postgres"`
	Name     string `envconfig:"NAME" default:"postgres"`
	SSLMode  string `envconfig:"SSLMODE" default:"disable"`

	MaxOpenConns int           `envconfig:"MAX_OPEN_CONNS" default:"25"`
	MaxIdleConns int           `envconfig:"MAX_IDLE_CONNS" default:"25"`
	MaxLifetime  time.Duration `envconfig:"MAX_LIFETIME" default:"5m"`
	MaxIdleTime  time.Duration `envconfig:"MAX_IDLE_TIME" default:"5m"`

	SlowQueryThreshold time.Duration `envconfig:"SLOW_QUERY_THRESHOLD" default:"200ms"`
	LogMode            string        `envconfig:"LOG_MODE" default:"warn"`
}

func NewConfig() (*Config, error) {
	env := os.Getenv("ENV")
	if env == "" {
		env = "local"
	}

	if env != "prod" {
		_, b, _, _ := runtime.Caller(0)
		basePath := filepath.Dir(b)
		err := godotenv.Load(fmt.Sprintf("%v/../.env.%v", basePath, env))
		if err != nil {
			err = godotenv.Load()
			if err != nil {
				return nil, err
			}
		}
	}

	var cfg Config
	envconfig.MustProcess("", &cfg)

	if cfg.Env == "" {
		cfg.Env = "local"
	}

	if cfg.Env == "local" {
		// Log a copy with secrets hidden; logs end up in chats and screenshots.
		masked := cfg
		masked.Database.Password = "***"
		masked.JWTSecret = "***"
		masked.MQTT.Password = "***"
		masked.GeminiAPIKey = "***"
		masked.Line.ChannelAccessToken = "***"
		masked.Line.ChannelSecret = "***"
		masked.Line.ImageSigningKey = "***"
		log.Debug().Interface("config", masked).Msg("[Config.ProvideConfig] Config loaded")
	}
	if cfg.Env == "prod" && len(cfg.JWTSecret) < 32 {
		return nil, fmt.Errorf("JWT_SECRET must be at least 32 characters in prod")
	}

	return &cfg, nil
}

// FrontendURL returns the frontend base URL without a trailing slash.
func (c *Config) FrontendURL() string {
	url := strings.TrimSpace(c.WebURL)
	if url == "" {
		url = strings.TrimSpace(strings.Split(c.WebOrigin, ",")[0])
	}
	return strings.TrimRight(url, "/")
}
