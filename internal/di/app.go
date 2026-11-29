package di

import (
	"github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/http"
	primarymqtt "github.com/ultrasmoothpi/dropbox-backend/internal/adapters/primary/mqtt"
	"github.com/ultrasmoothpi/dropbox-backend/internal/config"
	"github.com/ultrasmoothpi/dropbox-backend/internal/logger"
	"github.com/ultrasmoothpi/dropbox-backend/internal/services"
)

type Application struct {
	Config          *config.Config
	Logger          *logger.Logger
	HTTPServer      *http.Fiber
	MQTTHandler     *primarymqtt.MQTTHandler
	IntrusionWorker *services.IntrusionService
}
