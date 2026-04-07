// cmd/api — REST API server.
// Responsibility: dependency wiring and graceful shutdown only.
// No business logic lives here.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v3"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
	"github.com/luthfiarsyad/fleet-track-core/internal/queue"
	"github.com/luthfiarsyad/fleet-track-core/internal/repository"
	"github.com/luthfiarsyad/fleet-track-core/internal/service"
	handler "github.com/luthfiarsyad/fleet-track-core/internal/transport/http"
)

type config struct {
	databaseURL string
	port        string
}

func loadConfig() (config, error) {
	cfg := config{
		databaseURL: os.Getenv("DATABASE_URL"),
		port:        envOr("PORT", "8080"),
	}
	if cfg.databaseURL == "" {
		return config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	cfg, err := loadConfig()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	// -- Database pool -------------------------------------------------------
	dbCtx, dbCancel := context.WithTimeout(context.Background(), 15*time.Second)
	pool, err := repository.NewPool(dbCtx, cfg.databaseURL)
	dbCancel()
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()
	log.Info("database connected")

	// -- Dependency graph ----------------------------------------------------
	repo := repository.NewRepository(pool)
	// API binary does not publish alerts. NoopPublisher avoids nil guards.
	svc := service.NewLocationService(repo, queue.NewNoopPublisher(), domain.GeofenceConfig{}, log)
	h := handler.NewHandler(svc, log)

	// -- Fiber app -----------------------------------------------------------
	app := fiber.New(fiber.Config{
		ErrorHandler: handler.ErrorHandler,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	})

	h.RegisterRoutes(app)

	// -- Start server in background -----------------------------------------
	go func() {
		log.Info("api server starting", "port", cfg.port)
		if err := app.Listen(":" + cfg.port); err != nil {
			log.Error("server", "err", err)
		}
	}()

	// -- Graceful shutdown ---------------------------------------------------
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Info("shutdown signal received", "signal", sig)

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()

	if err := app.ShutdownWithContext(shutCtx); err != nil {
		log.Error("shutdown", "err", err)
	}

	log.Info("api server stopped")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
