package domain

import (
	"context"
	"time"
)

// VehicleLocation is the core domain entity. It is technology-agnostic.
type VehicleLocation struct {
	ID        string    `json:"id"`
	VehicleID string    `json:"vehicle_id"`
	Lat       float64   `json:"lat"`
	Lng       float64   `json:"lng"`
	Timestamp time.Time `json:"timestamp"`
}

// GeofenceConfig holds the parameters for a circular geofence boundary.
type GeofenceConfig struct {
	TargetLat    float64
	TargetLng    float64
	RadiusMeters float64
}

// LocationRepository defines the data-access contract.
// The repository package fulfils this interface; domain has no knowledge of the implementation.
type LocationRepository interface {
	Save(ctx context.Context, loc VehicleLocation) error
	GetLatest(ctx context.Context, vehicleID string) (*VehicleLocation, error)
	GetHistory(ctx context.Context, vehicleID string, start, end time.Time) ([]VehicleLocation, error)
	IsWithinGeofence(ctx context.Context, loc VehicleLocation, cfg GeofenceConfig) (bool, error)
}
