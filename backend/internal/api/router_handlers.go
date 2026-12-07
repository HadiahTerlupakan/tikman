package api

import (
	"context"
	"errors"
	"fmt"
	"time"

	firebase "firebase.google.com/go/v4"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/auth"
	"github.com/tikman/olt-provisioning/internal/config"
	"github.com/tikman/olt-provisioning/internal/connectivity"
	"github.com/tikman/olt-provisioning/internal/services"
	"github.com/tikman/olt-provisioning/internal/wa"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

// handlers is every HTTP handler the router registers. It exists so that
// registering routes reads as routes: the construction below is linear
// dependency wiring, and interleaving the two made the one function nobody
// could scan.
type handlers struct {
	authHandler            *AuthHandler
	userHandler            *UserHandler
	siteHandler            *SiteHandler
	settingHandler         *SettingHandler
	dashboardHandler       *DashboardHandler
	oltHandler             *OLTHandler
	ontHandler             *ONTHandler
	metricsHandler         *MetricsHandler
	eventHandler           *EventHandler
	unconfiguredONUHandler *UnconfiguredONUHandler
	seedHandler            *SeedHandler
	configTemplateHandler  *ConfigTemplateHandler
	wireguardHandler       *WireGuardHandler
	firebaseTokenHandler   *FirebaseTokenHandler
	csHandler              *CSHandler
	csGroupHandler         *CSGroupHandler
	csPerformanceHandler   *CSPerformanceHandler
	pushHandler            *PushHandler
	provisionHandler       *ProvisionHandler
	zteProvisionHandler    *ZTEProvisionHandler
	mappingHandler         *MappingHandler
	routerHandler          *RouterHandler
	routerFlowHandler      *RouterFlowHandler
	routerPathHandler      *RouterPathHandler
	graphReportHandler     *GraphReportHandler
	portAlertHandler       *PortAlertHandler
	switchHandler          *SwitchHandler
	switchReadsHandler     *SwitchReadsHandler
	acsHandler             *ACSHandler
}

// newHandlers builds the services and handlers one API process needs, and
// returns alongside them the three things cmd/api drives itself: the push
// notifier whose Firebase sender it sets, and the listener and the graph
// report scheduler it starts.
func newHandlers(cfg *config.Config, db *gorm.DB, authStore *auth.Store, logger *zap.Logger,
	wgService *services.WireGuardService, firebaseApp *firebase.App) (
	*handlers, *services.PushNotifierService, *PushEventListener, *services.GraphReportScheduler) {

	// Created before the services because the OLT service uses it to read CLI
	// profile lists during discovery.
	commanderFactory := connectivity.NewCommanderFactoryWithEncryption(5*time.Second, cfg.EncryptionKey)

	userService := services.NewUserService(db)
	ontService := services.NewONTServiceWithEncryption(db, cfg.EncryptionKey)
	auditService := services.NewAuditService(db, logger)
	metricsService := services.NewMetricsService(db)
	configTemplateService := services.NewConfigTemplateService(db, auditService)
	routerService := services.NewRouterService(db, cfg.EncryptionKey)
	switchService := services.NewSwitchService(db, cfg.EncryptionKey)

	cs := newCSStack(cfg, db, logger, auditService, ontService, userService)
	graphReportHandler, portAlertHandler, graphReportScheduler := newGraphReports(cfg, db, logger, auditService, cs.redis)
	provisionHandler, zteProvisionHandler := newProvisioningHandlers(cfg, db, logger, auditService, configTemplateService, commanderFactory)

	return &handlers{
		authHandler:      NewAuthHandler(userService, authStore, cfg.Environment == productionEnvironment),
		userHandler:      NewUserHandler(userService, auditService),
		siteHandler:      NewSiteHandler(services.NewSiteService(db), auditService),
		settingHandler:   NewSettingHandler(services.NewSettingService(db, cfg.EncryptionKey), auditService),
		dashboardHandler: NewDashboardHandler(services.NewDashboardService(db)),
		oltHandler: NewOLTHandler(services.NewOLTServiceWithCommander(db, cfg.EncryptionKey, commanderFactory),
			services.NewOLTValidatorService(db), auditService, ontService, services.NewPollJobService(db)),
		ontHandler: NewONTHandler(ontService, metricsService, auditService,
			services.NewZTEONURemovalService(db, ontService, commanderFactory)),
		metricsHandler:         NewMetricsHandler(metricsService),
		eventHandler:           NewEventHandler(services.NewEventService(db)),
		unconfiguredONUHandler: NewUnconfiguredONUHandler(services.NewUnconfiguredONUService(db)),
		seedHandler:            NewSeedHandler(db, cfg.EncryptionKey),
		configTemplateHandler:  NewConfigTemplateHandler(configTemplateService),
		wireguardHandler:       NewWireGuardHandler(wgService, auditService),
		firebaseTokenHandler:   NewFirebaseTokenHandler(firebaseApp, logger),
		csHandler:              cs.handler,
		csGroupHandler:         cs.groups,
		csPerformanceHandler:   cs.performance,
		pushHandler:            cs.push,
		provisionHandler:       provisionHandler,
		zteProvisionHandler:    zteProvisionHandler,
		mappingHandler:         NewMappingHandler(services.NewMappingService(db)),
		routerHandler: NewRouterHandler(routerService,
			services.NewRouterPollJobService(db), services.NewRouterQueryService(db), auditService),
		routerFlowHandler: NewRouterFlowHandler(routerService, services.NewFlowQueryService(db)),
		routerPathHandler: NewRouterPathHandler(routerService,
			services.NewRouterPollService(db, routerService), services.NewFlowQueryService(db)),
		graphReportHandler: graphReportHandler,
		portAlertHandler:   portAlertHandler,
		switchHandler:      NewSwitchHandler(switchService, auditService),
		switchReadsHandler: NewSwitchReadsHandler(switchService, services.NewSwitchQueryService(db),
			services.NewSwitchPollJobService(db), services.NewSwitchProber(), auditService),
		acsHandler: newACSHandler(cfg, db, logger, auditService, cs.redis),
	}, cs.notifier, cs.listener, graphReportScheduler
}

// csStack is the CS inbox's half of the wiring: its handlers, and the two
// pieces cmd/api drives itself once Setup returns.
type csStack struct {
	handler     *CSHandler
	groups      *CSGroupHandler
	performance *CSPerformanceHandler
	push        *PushHandler
	notifier    *services.PushNotifierService
	listener    *PushEventListener
	// redis is the CS pub/sub connection, which anything else queueing group
	// messages announces them on.
	redis *redis.Client
}

func newCSStack(cfg *config.Config, db *gorm.DB, logger *zap.Logger, auditService *services.AuditService,
	ontService *services.ONTService, userService *services.UserService) csStack {

	// A dedicated connection: the CS inbox's pub/sub traffic is unrelated to the
	// session store above, and giving it its own client keeps one from being
	// starved by the other's load.
	csRedisClient := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.RedisHost, cfg.RedisPort),
		Password: cfg.RedisPassword,
	})
	csConversationService := services.NewCSConversationService(db)
	csConversationService.SetWaitLogger(logger)
	csMessageService := services.NewCSMessageService(db, csConversationService)
	csQuickReplyService := services.NewCSQuickReplyService(db)
	csAccountService := services.NewCSAccountService(db)
	csChannelService := services.NewCSChannelService(db)
	csBroadcastPostService := services.NewCSBroadcastPostService(db)
	csPurgeService := services.NewCSPurgeService(db, cfg.WAMediaDir)
	csPublisher := wa.NewPublisher(csRedisClient)
	csHandler := NewCSHandler(
		csConversationService, csMessageService, csQuickReplyService, csAccountService, csChannelService, csBroadcastPostService,
		csPurgeService, auditService, ontService, userService, csPublisher, csRedisClient,
		logger, cfg.WAMediaDir,
	)
	csHandler.calls = services.NewCSCallService(db)
	csHandler.callAccounts = cfg.WACallAccounts

	groupHandler := NewCSGroupHandler(csHandler, services.NewWAGroupService(db),
		services.NewWAGroupMessageService(db), services.NewWAGroupActionService(db), services.NewWAAvatarService(db), logger)
	performanceHandler := NewCSPerformanceHandler(services.NewCSPerformanceService(db))

	pushService := services.NewPushService(db)
	pushHandler := NewPushHandler(pushService)
	// nil Sender for now: cmd/api is the one place that knows whether a real
	// Firebase client exists, and sets it via SetSender once Setup returns —
	// Setup only wires the notifier's other dependencies.
	pushNotifier := services.NewPushNotifierService(nil, pushService, csConversationService, csMessageService)
	pushListener := NewPushEventListener(csRedisClient, pushNotifier, logger)

	return csStack{handler: csHandler, groups: groupHandler, performance: performanceHandler, push: pushHandler, notifier: pushNotifier, listener: pushListener, redis: csRedisClient}
}

// newGraphReports builds the report page's handlers and the daily scheduler
// cmd/api runs around one sender, so the reports and the port notices both
// announce queued messages on the CS pub/sub connection.
func newGraphReports(cfg *config.Config, db *gorm.DB, logger *zap.Logger,
	auditService *services.AuditService, redisClient *redis.Client,
) (*GraphReportHandler, *PortAlertHandler, *services.GraphReportScheduler) {
	sender := services.NewGraphReportSender(db, services.NewSettingService(db, cfg.EncryptionKey),
		cfg.WAMediaDir, wa.NewGroupQueueNotifier(redisClient, logger))
	reports := NewGraphReportHandler(services.NewGraphReportService(db), sender, services.NewTelegramChatService(db), auditService)
	alerts := NewPortAlertHandler(services.NewPortAlertService(db, sender, logger),
		services.NewPortAlertDestinationService(db), auditService)
	return reports, alerts, services.NewGraphReportScheduler(db, sender, logger)
}

func newProvisioningHandlers(cfg *config.Config, db *gorm.DB, logger *zap.Logger,
	auditService *services.AuditService, configTemplateService *services.ConfigTemplateService,
	commanderFactory services.CommanderFactory) (*ProvisionHandler, *ZTEProvisionHandler) {

	// Provisioning pipeline: the factory above creates per-OLT commanders since
	// each OLT has its own address and credentials.
	provisionJobService := services.NewJobService(db, auditService)
	snapshotService := services.NewSnapshotServiceWithCommander(db, connectivity.DriverFor, logger, commanderFactory)
	rollbackEngine := services.NewRollbackEngineForOLTs(commanderFactory, logger)
	ontProvisioningService := services.NewOntProvisioningServiceWithTemplates(db, provisionJobService, snapshotService, commanderFactory, rollbackEngine, auditService, logger, configTemplateService)
	provisionHandler := NewProvisionHandler(ontProvisioningService)
	zteProvisioner := services.NewZTEGPONRegisterService(db, provisionJobService, snapshotService, commanderFactory, rollbackEngine, logger).WithEncryptionKey(cfg.EncryptionKey)
	zteProvisionHandler := NewZTEProvisionHandler(zteProvisioner, provisionJobService)

	return provisionHandler, zteProvisionHandler
}

// newACSHandler wires the ACS pages. Waking a device is a publish acsd
// listens for; the api itself never speaks CWMP.
func newACSHandler(cfg *config.Config, db *gorm.DB, logger *zap.Logger, auditService *services.AuditService, redisClient *redis.Client) *ACSHandler {
	store := &acs.Store{DB: db, Key: cfg.EncryptionKey}
	return NewACSHandler(services.NewACSDeviceService(db, store, acsWake(redisClient), auditService, logger))
}

// errACSNotListening is a wake no acsd received: the task waits for an inform.
var errACSNotListening = errors.New("acsd is not subscribed to " + acs.WakeChannel)

// acsWake publishes a device id for acsd. A publish nobody receives is not a
// wake, so a stopped acsd reports woken: false instead of "ONT dipanggil".
func acsWake(redisClient *redis.Client) func(ctx context.Context, id uuid.UUID) error {
	return func(ctx context.Context, id uuid.UUID) error {
		n, err := redisClient.Publish(ctx, acs.WakeChannel, id.String()).Result()
		if err == nil && n == 0 {
			err = errACSNotListening
		}
		return err
	}
}
