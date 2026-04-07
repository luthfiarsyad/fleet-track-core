package domain

import (
	"context"
	"time"
)

// GeofenceAlert is the event emitted when a vehicle breaches a geofence boundary.
type GeofenceAlert struct {
	VehicleID string    `json:"vehicle_id"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Timestamp time.Time `json:"timestamp"`
	Event     string    `json:"event"`
}

// AlertPublisher defines the contract for publishing geofence breach events.
// The queue package fulfils this interface.
type AlertPublisher interface {
	Publish(ctx context.Context, alert GeofenceAlert) error
	Close() error
}
