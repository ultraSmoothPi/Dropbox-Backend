package gorm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/rs/zerolog/log"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type GormLogger struct {
	cfg *config.Config
}

func (l *GormLogger) LogMode(level logger.LogLevel) logger.Interface {
	return l
}

func (l *GormLogger) Info(ctx context.Context, msg string, args ...interface{}) {
	log.Info().
		Str("msg", msg).
		Fields(args).
		Msg("[GORM] Gorm info")
}

func (l *GormLogger) Warn(ctx context.Context, msg string, args ...interface{}) {
	log.Warn().
		Str("msg", msg).
		Fields(args).
		Msg("[GORM] Gorm warning")
}

func (l *GormLogger) Error(ctx context.Context, msg string, args ...interface{}) {
	log.Error().
		Str("msg", msg).
		Fields(args).
		Msg("[GORM] Gorm error")
}

func (l *GormLogger) Trace(ctx context.Context, begin time.Time, fc func() (string, int64), err error) {
	elapsed := time.Since(begin)
	sql, rows := fc()

	fields := map[string]interface{}{
		"affected_rows": rows,
		"duration":      elapsed.Milliseconds(),
		"sql":           sql,
	}

	if err != nil && (!errors.Is(err, gorm.ErrRecordNotFound)) {
		log.Error().Fields(fields).Msg("[GORM] Query error")
		return
	}

	if elapsed > l.cfg.Database.SlowQueryThreshold {
		log.Warn().Fields(fields).Msg("[GORM] Slow query")
		return
	}

	if l.cfg.Database.LogMode == "debug" {
		log.Debug().Fields(fields).Msg("[GORM] Query")
	}
}

func ProvideGorm(cfg *config.Config) (*gorm.DB, func(), error) {
	dsn := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable", cfg.Database.Host, cfg.Database.Port, cfg.Database.Username, cfg.Database.Password, cfg.Database.Name)

	logger := &GormLogger{cfg: cfg}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		QueryFields:    true,
		TranslateError: true,
		Logger:         logger,
	})
	if err != nil {
		return nil, func() {}, err
	}

	conn, err := db.DB()
	if err != nil {
		return nil, func() {}, err
	}

	conn.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	conn.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	conn.SetConnMaxIdleTime(cfg.Database.MaxIdleTime)
	conn.SetConnMaxLifetime(cfg.Database.MaxLifetime)

	cleanup := func() {
		err := conn.Close()
		if err != nil {
			log.Error().Err(err).Msg("[Gorm.Cleanup] Failed to close database connection")
		}
		log.Info().Msg("[Gorm.Cleanup] Database disconnected")
	}

	log.Info().Msg("[gorm.ProvideGorm] Database connected")

	return db, cleanup, nil
}
