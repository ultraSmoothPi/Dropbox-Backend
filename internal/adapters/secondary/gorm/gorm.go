package gorm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"time"

	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm/dao"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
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

// GORM passes a printf-style template plus values (e.g. "got error %v", err),
// so the message is filled in with fmt.Sprintf before logging.

func (l *GormLogger) Info(ctx context.Context, msg string, args ...interface{}) {
	log.Info().Msg("[GORM] " + fmt.Sprintf(msg, args...))
}

func (l *GormLogger) Warn(ctx context.Context, msg string, args ...interface{}) {
	log.Warn().Msg("[GORM] " + fmt.Sprintf(msg, args...))
}

func (l *GormLogger) Error(ctx context.Context, msg string, args ...interface{}) {
	log.Error().Msg("[GORM] " + fmt.Sprintf(msg, args...))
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
		log.Error().Err(err).Fields(fields).Msg("[GORM] Query error")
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

// buildDSN builds a postgres:// connection URL. net/url escapes special
// characters in the username and password (@, :, /, spaces, quotes...).
func buildDSN(db config.DatabaseConfig) string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(db.Username, db.Password),
		Host:     net.JoinHostPort(db.Host, strconv.Itoa(db.Port)),
		Path:     "/" + db.Name,
		RawQuery: url.Values{"sslmode": {db.SSLMode}}.Encode(),
	}
	return u.String()
}

// ProvideGorm creates the database connection pool.
//
// It does NOT fail when the database is unreachable at startup: the server
// starts anyway, /readyz reports 503, and the pool connects automatically as
// soon as the database comes back. This keeps the API up during database
// restarts and deploys.
func ProvideGorm(cfg *config.Config) (*gorm.DB, func(), error) {
	logger := &GormLogger{cfg: cfg}

	db, err := gorm.Open(postgres.Open(buildDSN(cfg.Database)), &gorm.Config{
		QueryFields:          true,
		TranslateError:       true,
		Logger:               logger,
		DisableAutomaticPing: true,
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
		if err := conn.Close(); err != nil {
			log.Error().Err(err).Msg("[Gorm.Cleanup] Failed to close database connection")
			return
		}
		log.Info().Msg("[Gorm.Cleanup] Database disconnected")
	}

	// A quick check so the log says whether the database is reachable right now.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := conn.PingContext(ctx); err != nil {
		log.Warn().Err(err).Msg("[gorm.ProvideGorm] Database not reachable yet; starting anyway, will reconnect automatically")
	} else {
		if err := db.AutoMigrate(
			&dao.User{},
			&dao.MQTTMessage{},
			&dao.DropBox{},
			&dao.Parcel{},
			&dao.ParcelBox{},
			&dao.IntrusionEvent{},
			&dao.DeviceLog{}); err != nil {
			_ = conn.Close()
			return nil, func() {}, err
		}
		log.Info().Msg("[gorm.ProvideGorm] Database connected")
	}

	return db, cleanup, nil
}
