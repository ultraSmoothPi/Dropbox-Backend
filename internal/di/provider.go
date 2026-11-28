package di

import (
	"github.com/google/wire"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	adapterhttp "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/metric"
	adaptergorm "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/logger"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

var MainBindingSet = wire.NewSet(
	ConfigSet,
	LoggerSet,
	MetricSet,
	AdapterSet,
	HandlerSet,
	ServiceSet,
	RepositorySet,
	wire.Struct(new(Application), "*"),
)

var ConfigSet = wire.NewSet(
	config.NewConfig,
)

var LoggerSet = wire.NewSet(
	logger.NewLogger,
)

var MetricSet = wire.NewSet(
	metric.NewRegistry,
)

var AdapterSet = wire.NewSet(
	adapterhttp.NewFiber,
	metric.NewMetricServer,
	adaptergorm.ProvideGorm,
)

var HandlerSet = wire.NewSet(
	wire.Struct(new(http.Router), "*"),
	handlers.NewGeneralHandler,
)

var ServiceSet = wire.NewSet(
	services.NewGeneralService,
)

var RepositorySet = wire.NewSet(
	repositories.NewGeneralRepository,
)
