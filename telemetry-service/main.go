package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fleet-track-bs/telemetry-service/config"
	"github.com/fleet-track-bs/telemetry-service/internal/db"
	"github.com/fleet-track-bs/telemetry-service/internal/mqtt"
)

func main() {
	// -- Structured logger (JSON in prod, text for dev) ---------------------
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	}))
	slog.SetDefault(logger)

	logger.Info("starting telemetry-service")

	// -- Load configuration -------------------------------------------------
	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load configuration", "err", err)
		os.Exit(1)
	}

	// -- Connect to PostgreSQL via pgxpool -----------------------------------
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	store, err := db.NewPool(ctx, cfg.DatabaseURL)
	cancel()
	if err != nil {
		logger.Error("failed to connect to postgres", "err", err)
		os.Exit(1)
	}
	defer func() {
		logger.Info("closing database pool")
		store.Close()
	}()
	logger.Info("connected to PostgreSQL")

	// -- Connect to MQTT broker & subscribe ---------------------------------
	subscriber, err := mqtt.NewSubscriber(cfg.MQTTBroker, cfg.MQTTClientID, store, logger)
	if err != nil {
		logger.Error("failed to connect to MQTT broker", "err", err)
		os.Exit(1)
	}

	if err := subscriber.Subscribe(cfg.MQTTTopic, cfg.MQTTQOS); err != nil {
		logger.Error("failed to subscribe to MQTT topic", "err", err)
		os.Exit(1)
	}

	// -- Graceful shutdown --------------------------------------------------
	// Block until we receive an OS signal (Ctrl+C / SIGTERM from Docker/k8s)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	sig := <-quit
	logger.Info("shutdown signal received", "signal", sig)

	// Give in-flight MQTT message handlers a moment to finish
	logger.Info("draining in-flight messages...")
	time.Sleep(1 * time.Second)

	subscriber.Disconnect()
	logger.Info("telemetry-service stopped cleanly")
}
