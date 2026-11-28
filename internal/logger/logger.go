package logger

import (
	"os"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

type Logger struct {
}

func (l *Logger) Initialize(debug bool) {
	zerolog.TimeFieldFormat = zerolog.TimeFormatUnix
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr})
	if debug {
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
		log.Debug().Msg("Debug mode enabled")
	} else {
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

func NewLogger(cfg *config.Config) *Logger {
	l := &Logger{}
	l.Initialize(cfg.Debug)
	return l
}
