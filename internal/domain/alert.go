package domain

import (
	"context"
)

// GeofenceAlert matches the Transjakarta technical test specification.
type GeofenceAlert struct {
	VehicleID string            `json:"vehicle_id"`
	Event     string            `json:"event"` // e.g., "geofence_entry"
	Location  LocationSubStruct `json:"location"`
	Timestamp int64             `json:"timestamp"`
}

type LocationSubStruct struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

// AlertPublisher defines the contract for publishing geofence breach events.
type AlertPublisher interface {
	Publish(ctx context.Context, alert GeofenceAlert) error
	Close() error
}
