package di

import (
	"github.com/google/wire"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http/handlers"
	primarymqtt "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/mqtt"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/certificate_authority"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gemini"
	adaptergorm "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/gorm"
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/secondary/line_messaging"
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
	wire.Bind(new(services.CertificateIssuer), new(*certificate_authority.CertificateAuthority)),
	wire.Bind(new(gemini.Analyzer), new(*gemini.Client)),
	wire.Bind(new(services.LineIdentity), new(*line_messaging.Client)),
	wire.Bind(new(services.LineNotifier), new(*line_messaging.Client)),
	wire.Bind(new(services.LineMessenger), new(*line_messaging.Client)),
	wire.Bind(new(services.DeviceLogNotifier), new(*services.LineNotifyService)),
	wire.Bind(new(primarymqtt.MessageService), new(*services.MQTTService)),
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
	certificate_authority.NewCertificateAuthority,
	gemini.NewClient,
	line_messaging.NewFromConfig,
)

var HandlerSet = wire.NewSet(
	wire.Struct(new(http.Router), "*"),
	handlers.NewGeneralHandler,
	handlers.NewAuthHandler,
	handlers.NewDebugHandler,
	handlers.NewDropBoxHandler,
	handlers.NewParcelHandler,
	handlers.NewIntrusionHandler,
	handlers.NewLineHandler,
	handlers.NewDeviceLogHandler,
	handlers.NewLineBotHandler,
)

var ServiceSet = wire.NewSet(
	services.NewGeneralService,
	services.NewUserService,
	services.NewDebugService,
	services.NewDropBoxService,
	services.NewParcelService,
	services.NewMQTTService,
	services.NewIntrusionService,
	services.NewLineService,
	services.NewDeviceLogService,
	services.NewLineImageSigner,
	services.NewLineNotifyService,
	services.NewLineBotService,
)

var RepositorySet = wire.NewSet(
	repositories.NewGeneralRepository,
	repositories.NewUserRepository,
	repositories.NewFileRepository,
	repositories.NewDebugRepository,
	repositories.NewDropBoxRepository,
	repositories.NewParcelRepository,
	repositories.NewIntrusionEventRepository,
	repositories.NewDeviceLogRepository,
)
