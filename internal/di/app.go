package di

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/metric"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/logger"
)

type Application struct {
	Config     *config.Config
	Logger     *logger.Logger
	HTTPServer *http.Fiber
	Metric     *metric.MetricServer
}
