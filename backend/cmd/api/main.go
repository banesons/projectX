package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"projectx/backend/internal/config"
	"projectx/backend/internal/core"
	"projectx/backend/internal/db"
	"projectx/backend/internal/middleware"
	"projectx/backend/internal/modules/gate"
	"projectx/backend/internal/modules/pos"
	"projectx/backend/internal/server"
	"projectx/backend/internal/storage"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, err := db.NewStoreWithOptions(ctx, cfg.DatabaseURL, db.PoolOptions{
		MaxConns:       cfg.DBMaxConns,
		SimpleProtocol: cfg.DBSimpleProtocol,
	})
	if err != nil {
		logger.Error("failed to connect to postgres", "error", err)
		os.Exit(1)
	}
	defer store.Close()

	coreRepo := core.NewPostgresRepository(store)
	coreSvc := core.NewService(coreRepo)
	coreSvc.SetVAPIDPublicKey(cfg.VAPIDPublicKey)

	sseHub := core.NewSSEHub()
	webPush := core.NewWebPushNotifier(coreRepo, cfg.VAPIDPublicKey, cfg.VAPIDPrivateKey, cfg.VAPIDSubject, logger)
	coreSvc.SetPushDispatchers(sseHub, webPush)
	notifier := core.NewCompositeNotifier(sseHub, webPush)

	gateSvc := gate.NewService(gate.NewPostgresRepository(store), coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)
	gateSvc.SetAuditLogger(coreSvc)
	gateSvc.SetNotifier(notifier, sseHub)
	gateSvc.SetStorage(storage.NewSupabaseStorage(cfg.SupabaseURL, cfg.SupabaseServiceRoleKey, "visitor-photos"))
	gateSvc.SetBypassGeofence(cfg.GateBypassGeofence)
	gateSvc.StartMidnightAutoCheckoutWorker(ctx, 5*time.Minute, logger)

	posSvc := pos.NewService(pos.NewPostgresRepository(store), coreSvc)
	posSvc.SetSSEHub(sseHub)

	verifier := middleware.NewSupabaseVerifier(cfg.SupabaseURL, cfg.SupabaseJWTSecret)

	handler := server.NewRouter(server.Dependencies{
		Logger:        logger,
		CORSOrigins:   cfg.CORSAllowedOrigins,
		TokenVerifier: verifier,
		CoreService:   coreSvc,
		GateService:   gateSvc,
		POSService:    posSvc,
		ReadinessCheck: func(c context.Context) error {
			return store.Pool.Ping(c)
		},
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		logger.Info("projectx api starting", "port", cfg.Port, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down api server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
