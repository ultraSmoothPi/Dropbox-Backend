package di

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	adapterhttp "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/metric"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/logger"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
	"github.com/google/wire"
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
