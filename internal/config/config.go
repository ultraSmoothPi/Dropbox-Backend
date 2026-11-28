package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"github.com/rs/zerolog/log"
)

type Config struct {
	Env     string `envconfig:"ENV" default:"local"`
	AppName string `envconfig:"APP_NAME" default:"smart-dropbox-backend"`
	Debug   bool   `envconfig:"DEBUG" default:"false"`

	HTTP     HTTPConfig     `envconfig:"HTTP"`
	Metric   MetricConfig   `envconfig:"METRIC"`
	Database DatabaseConfig `envconfig:"DB"`
}

type HTTPConfig struct {
	Port string `envconfig:"PORT" default:"8080"`
}

type MetricConfig struct {
	Port string `envconfig:"PORT" default:"2112"`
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
		log.Debug().Interface("config", masked).Msg("[Config.ProvideConfig] Config loaded")
	}

	return &cfg, nil
}
