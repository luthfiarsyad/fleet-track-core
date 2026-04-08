package service

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
)

// LocationService is the application's business-logic contract.
// Defined in the service package — transport layers depend on this interface, not concrete types.
type LocationService interface {
	Ingest(ctx context.Context, loc domain.VehicleLocation) error
	GetLatest(ctx context.Context, vehicleID string) (*domain.VehicleLocation, error)
	GetHistory(ctx context.Context, vehicleID string, start, end time.Time) ([]domain.VehicleLocation, error)
}

type locationService struct {
	repo      domain.LocationRepository
	publisher domain.AlertPublisher
	geofence  domain.GeofenceConfig
	log       *slog.Logger
}

// NewLocationService wires dependencies via constructor injection.
// All parameters are required — no optional/nil dependencies.
func NewLocationService(
	repo domain.LocationRepository,
	publisher domain.AlertPublisher,
	geofence domain.GeofenceConfig,
	log *slog.Logger,
) LocationService {
	return &locationService{
		repo:      repo,
		publisher: publisher,
		geofence:  geofence,
		log:       log,
	}
}

// Ingest is the core write path:
//  1. Persist location → repository
//  2. ST_DWithin geofence check → repository
//  3. If breach → publish alert → queue
//
// Steps 2 and 3 are non-fatal: a failed alert never loses the location record.
func (s *locationService) Ingest(ctx context.Context, loc domain.VehicleLocation) error {
	if err := s.repo.Save(ctx, loc); err != nil {
		return fmt.Errorf("service: ingest: %w", err)
	}

	s.log.Info("location persisted", "vehicle_id", loc.VehicleID, "lat", loc.Lat, "lng", loc.Lng)

	within, err := s.repo.IsWithinGeofence(ctx, loc, s.geofence)
	if err != nil {
		// Log and continue — location is already persisted.
		s.log.Warn("geofence check failed",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
		return nil
	}

	if !within {
		return nil
	}

	s.log.Info("geofence breach detected",
		"vehicle_id", loc.VehicleID,
		"lat", loc.Lat,
		"lng", loc.Lng,
	)

	alert := domain.GeofenceAlert{
		VehicleID: loc.VehicleID,
		Event:     "geofence_entry",
		Location: domain.LocationSubStruct{
			Latitude:  loc.Lat,
			Longitude: loc.Lng,
		},
		Timestamp: loc.Timestamp.Unix(),
	}

	if err := s.publisher.Publish(ctx, alert); err != nil {
		// Log and continue — do NOT fail the request because RabbitMQ is slow.
		s.log.Error("alert publish failed",
			"vehicle_id", loc.VehicleID,
			"err", err,
		)
	}

	return nil
}

func (s *locationService) GetLatest(ctx context.Context, vehicleID string) (*domain.VehicleLocation, error) {
	return s.repo.GetLatest(ctx, vehicleID)
}

func (s *locationService) GetHistory(ctx context.Context, vehicleID string, start, end time.Time) ([]domain.VehicleLocation, error) {
	return s.repo.GetHistory(ctx, vehicleID, start, end)
}
