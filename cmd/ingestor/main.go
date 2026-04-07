// cmd/ingestor — MQTT subscriber + geofence engine.
// Responsibility: dependency wiring and graceful shutdown only.
// No business logic lives here.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
	"github.com/luthfiarsyad/fleet-track-core/internal/queue"
	"github.com/luthfiarsyad/fleet-track-core/internal/repository"
	"github.com/luthfiarsyad/fleet-track-core/internal/service"
	mqttsub "github.com/luthfiarsyad/fleet-track-core/internal/transport/mqtt"
)

type config struct {
	databaseURL      string
	rabbitMQURL      string
	geofenceExchange string
	mqttBrokerURL    string
	mqttClientID     string
	mqttTopic        string
	geofenceLat      float64
	geofenceLng      float64
	geofenceRadiusM  float64
}

func loadConfig() (config, error) {
	cfg := config{
		databaseURL:      os.Getenv("DATABASE_URL"),
		rabbitMQURL:      os.Getenv("RABBITMQ_URL"),
		geofenceExchange: envOr("GEOFENCE_EXCHANGE", "geofence_alerts"),
		mqttBrokerURL:    envOr("MQTT_BROKER_URL", "tcp://localhost:1883"),
		mqttClientID:     envOr("MQTT_CLIENT_ID", "fleet-ingestor"),
		mqttTopic:        envOr("MQTT_TOPIC", "fleet/vehicle/+/location"),
		geofenceLat:      mustFloat("GEOFENCE_LAT", -6.1754),
		geofenceLng:      mustFloat("GEOFENCE_LNG", 106.8272),
		geofenceRadiusM:  mustFloat("GEOFENCE_RADIUS_M", 50),
	}
	if cfg.databaseURL == "" {
		return config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if cfg.rabbitMQURL == "" {
		return config{}, fmt.Errorf("RABBITMQ_URL is required")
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

	// -- RabbitMQ publisher --------------------------------------------------
	publisher, err := queue.NewRabbitMQPublisher(cfg.rabbitMQURL, cfg.geofenceExchange, log)
	if err != nil {
		log.Error("rabbitmq", "err", err)
		os.Exit(1)
	}
	defer publisher.Close()

	// -- Dependency graph ----------------------------------------------------
	geofence := domain.GeofenceConfig{
		TargetLat:    cfg.geofenceLat,
		TargetLng:    cfg.geofenceLng,
		RadiusMeters: cfg.geofenceRadiusM,
	}

	repo := repository.NewRepository(pool)
	svc := service.NewLocationService(repo, publisher, geofence, log)

	// -- MQTT subscriber -----------------------------------------------------
	sub, err := mqttsub.NewSubscriber(cfg.mqttBrokerURL, cfg.mqttClientID, cfg.mqttTopic, svc, log)
	if err != nil {
		log.Error("mqtt", "err", err)
		os.Exit(1)
	}

	if err := sub.Start(1); err != nil {
		log.Error("mqtt subscribe", "err", err)
		os.Exit(1)
	}

	log.Info("ingestor ready",
		"broker", cfg.mqttBrokerURL,
		"topic", cfg.mqttTopic,
		"geofence_radius_m", cfg.geofenceRadiusM,
	)

	// -- Graceful shutdown ---------------------------------------------------
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit
	log.Info("shutdown signal received", "signal", sig)

	// Allow in-flight Paho handlers (goroutines) to finish.
	time.Sleep(500 * time.Millisecond)
	sub.Stop()

	log.Info("ingestor stopped")
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func mustFloat(key string, def float64) float64 {
	s := os.Getenv(key)
	if s == "" {
		return def
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return def
	}
	return v
}
