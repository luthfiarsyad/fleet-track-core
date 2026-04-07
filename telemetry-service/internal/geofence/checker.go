package geofence

import (
	"context"
	"log/slog"
	"time"

	"github.com/fleet-track-bs/telemetry-service/internal/db"
	"github.com/fleet-track-bs/telemetry-service/internal/rabbitmq"
)

// Checker evaluates whether a vehicle location triggers a geofence alert.
type Checker struct {
	store     *db.Store
	publisher *rabbitmq.Publisher
	logger    *slog.Logger

	targetLat   float64
	targetLng   float64
	radiusMeters float64
}

// NewChecker constructs a Checker with the given spatial target and radius.
func NewChecker(
	store *db.Store,
	publisher *rabbitmq.Publisher,
	logger *slog.Logger,
	targetLat, targetLng, radiusMeters float64,
) *Checker {
	return &Checker{
		store:        store,
		publisher:    publisher,
		logger:       logger,
		targetLat:    targetLat,
		targetLng:    targetLng,
		radiusMeters: radiusMeters,
	}
}

// Check runs a spatial query to determine if loc is within the configured
// geofence radius. If so, it publishes an alert to RabbitMQ.
// This is designed to be called after a successful DB insert.
func (c *Checker) Check(ctx context.Context, loc db.VehicleLocation) {
	// Use a tight deadline — this must not block the MQTT message handler
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	within, err := c.store.IsWithinGeofence(checkCtx, loc, c.targetLat, c.targetLng, c.radiusMeters)
	if err != nil {
		c.logger.Error("geofence check failed",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
		return
	}

	if !within {
		c.logger.Debug("vehicle outside geofence",
			"vehicle_id", loc.VehicleID,
			"lat", loc.Lat,
			"lng", loc.Lng,
		)
		return
	}

	c.logger.Info("⚠ vehicle inside geofence — publishing alert",
		"vehicle_id", loc.VehicleID,
		"lat", loc.Lat,
		"lng", loc.Lng,
		"target_lat", c.targetLat,
		"target_lng", c.targetLng,
		"radius_m", c.radiusMeters,
	)

	alert := rabbitmq.AlertPayload{
		VehicleID: loc.VehicleID,
		Lat:       loc.Lat,
		Lng:       loc.Lng,
		Timestamp: loc.Timestamp,
		Event:     "GEOFENCE_ENTERED",
	}

	pubCtx, pubCancel := context.WithTimeout(ctx, 5*time.Second)
	defer pubCancel()

	if err := c.publisher.PublishAlert(pubCtx, alert); err != nil {
		c.logger.Error("failed to publish geofence alert",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
	}
}
