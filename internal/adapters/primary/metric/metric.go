package metric

import (
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/adaptor"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/zerolog/log"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
)

type MetricServer struct {
	metricServer *fiber.App
	cfg          *config.Config
}

func (m *MetricServer) Start() error {
	log.Info().Str("port", m.cfg.Metric.Port).Msg("[MetricServer.Start] Starting Metric server")
	return m.metricServer.Listen(":" + m.cfg.Metric.Port)
}

func NewMetricServer(
	cfg *config.Config,
	registry *prometheus.Registry,
) (*MetricServer, func(), error) {
	fiberConfig := fiber.Config{
		AppName:               cfg.AppName + "-metrics",
		DisableStartupMessage: true,
	}
	metricApp := fiber.New(fiberConfig)

	promOptions := promhttp.HandlerOpts{
		Registry:      registry,
		ErrorHandling: promhttp.ContinueOnError,
	}
	promHandler := promhttp.HandlerFor(registry, promOptions)
	handler := adaptor.HTTPHandler(promHandler)

	metricApp.Get("/metrics", handler)

	cleanup := func() {
		if err := metricApp.ShutdownWithTimeout(5 * time.Second); err != nil {
			log.Error().Err(err).Msg("[MetricServer.NewMetricServer] Failed to shutdown Metric server")
		}
	}

	metricServer := &MetricServer{
		metricServer: metricApp,
		cfg:          cfg,
	}

	return metricServer, cleanup, nil
}
