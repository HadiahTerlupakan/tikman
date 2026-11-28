// Command acsd is TikMan's own TR-069 ACS: CPEs inform here, and tasks queued
// in acs_tasks run in their sessions.
//
// It refuses to start without a bootstrap credential, the networks CPEs may
// inform from and the networks Connection Requests may go to: an ACS that admits any CPE, or that calls any
// address an Inform names, is worse than none.
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/tikman/olt-provisioning/internal/acs"
	"github.com/tikman/olt-provisioning/internal/config"
	"github.com/tikman/olt-provisioning/internal/database"
	"go.uber.org/zap"
)

const (
	realm = "tikman-acs"
	// minBootstrapPassword keeps the one secret every new CPE shares from
	// being guessable.
	minBootstrapPassword = 12
	sweepInterval        = 15 * time.Second
	purgeInterval        = 24 * time.Hour
	eventRetention       = 30 * 24 * time.Hour
	authFailMax          = 20
	authFailWindow       = 5 * time.Minute
	authBan              = 10 * time.Minute
	shutdownGrace        = 10 * time.Second
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	logger, err := zap.NewProduction()
	if err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer func() { _ = logger.Sync() }()

	if cfg.ACSBootstrapUsername == "" || len(cfg.ACSBootstrapPassword) < minBootstrapPassword {
		logger.Fatal(fmt.Sprintf("ACS_BOOTSTRAP_USERNAME and an ACS_BOOTSTRAP_PASSWORD of at least %d characters are required", minBootstrapPassword))
	}
	allowed, err := acs.ParseCIDRs(cfg.ACSCRAllowedCIDRs)
	if err != nil || len(allowed) == 0 {
		logger.Fatal("ACS_CR_ALLOWED_CIDRS must list the networks Connection Requests may go to", zap.Error(err))
	}
	sources, err := acs.ParseCIDRs(cfg.ACSSourceCIDRs)
	if err != nil || len(sources) == 0 {
		logger.Fatal("ACS_SOURCE_CIDRS must list the networks CPEs inform from", zap.Error(err))
	}

	db, err := database.Connect(cfg)
	if err != nil {
		logger.Fatal(fmt.Sprintf("Failed to connect to database: %v", err))
	}
	store := &acs.Store{DB: db, Key: cfg.EncryptionKey}
	if n, err := store.RequeueSent(); err != nil {
		logger.Fatal("Requeueing tasks left sent", zap.Error(err))
	} else if n > 0 {
		logger.Info("Requeued tasks a previous run had sent", zap.Int64("tasks", n))
	}

	digest := acs.NewDigestServer(realm)
	server := &acs.Server{
		Store:    store,
		Digest:   digest,
		Limiter:  acs.NewAuthLimiter(authFailMax, authFailWindow, authBan),
		Auth:     &acs.BootstrapAuth{Store: store, Digest: digest, Username: cfg.ACSBootstrapUsername, Password: cfg.ACSBootstrapPassword},
		Logger:   logger,
		Sources:  sources,
		OnInform: acs.OnInform,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%d", cfg.RedisHost, cfg.RedisPort),
		Password: cfg.RedisPassword,
	})
	go acs.NewConnReq(store, allowed).Listen(ctx, rdb, logger)
	go every(ctx, sweepInterval, func() { server.Sweep(time.Now()) })
	go every(ctx, purgeInterval, func() {
		if _, err := store.PurgeEvents(time.Now().Add(-eventRetention)); err != nil {
			logger.Warn("Purging inform history", zap.Error(err))
		}
	})

	httpServer := &http.Server{
		Addr:              ":" + strconv.Itoa(cfg.ACSCWMPPort),
		Handler:           server,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		_ = httpServer.Shutdown(shutdown)
	}()

	logger.Info("acsd listening", zap.String("addr", httpServer.Addr))
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		logger.Fatal("CWMP listener stopped", zap.Error(err))
	}
}

func every(ctx context.Context, interval time.Duration, run func()) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}
