package di

import (
	"github.com/google/wire"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
	primarymqtt "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/mqtt"
	adaptergorm "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/seaweed_fs"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/logger"
	"github.com/ultrasmoothpi/dropbox-backend/internal/repositories"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

var MainBindingSet = wire.NewSet(
	ConfigSet,
	LoggerSet,
	AdapterSet,
	HandlerSet,
	ServiceSet,
	RepositorySet,
	wire.Bind(new(repositories.AvatarStorage), new(*seaweed_fs.Client)),
	wire.Bind(new(primarymqtt.MessageService), new(*services.DebugService)),
	wire.Struct(new(Application), "*"),
)

var ConfigSet = wire.NewSet(
	config.NewConfig,
)

var LoggerSet = wire.NewSet(
	logger.NewLogger,
)

var AdapterSet = wire.NewSet(
	http.NewFiber,
	seaweed_fs.NewFromConfig,
	primarymqtt.NewPrimaryMQTTHandler,
	adaptergorm.ProvideGorm,
)

var HandlerSet = wire.NewSet(
	wire.Struct(new(http.Router), "*"),
	handlers.NewGeneralHandler,
	handlers.NewAuthHandler,
	handlers.NewDebugHandler,
)

var ServiceSet = wire.NewSet(
	services.NewGeneralService,
	services.NewUserService,
	services.NewDebugService,
)

var RepositorySet = wire.NewSet(
	repositories.NewGeneralRepository,
	repositories.NewUserRepository,
	repositories.NewFileRepository,
	repositories.NewDebugRepository,
)
