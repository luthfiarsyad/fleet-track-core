package service

import (
	"context"
	"testing"
	"time"

	"log/slog"
	"os"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// MockLocationRepository is a mock implementation of domain.LocationRepository
type MockLocationRepository struct {
	mock.Mock
}

func (m *MockLocationRepository) Save(ctx context.Context, loc domain.VehicleLocation) error {
	args := m.Called(ctx, loc)
	return args.Error(0)
}

func (m *MockLocationRepository) GetLatest(ctx context.Context, vehicleID string) (*domain.VehicleLocation, error) {
	args := m.Called(ctx, vehicleID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*domain.VehicleLocation), args.Error(1)
}

func (m *MockLocationRepository) GetHistory(ctx context.Context, vehicleID string, start, end time.Time) ([]domain.VehicleLocation, error) {
	args := m.Called(ctx, vehicleID, start, end)
	return args.Get(0).([]domain.VehicleLocation), args.Error(1)
}

func (m *MockLocationRepository) IsWithinGeofence(ctx context.Context, loc domain.VehicleLocation, cfg domain.GeofenceConfig) (bool, error) {
	args := m.Called(ctx, loc, cfg)
	return args.Bool(0), args.Error(1)
}

// MockAlertPublisher is a mock implementation of domain.AlertPublisher
type MockAlertPublisher struct {
	mock.Mock
}

func (m *MockAlertPublisher) Publish(ctx context.Context, alert domain.GeofenceAlert) error {
	args := m.Called(ctx, alert)
	return args.Error(0)
}

func (m *MockAlertPublisher) Close() error {
	args := m.Called()
	return args.Error(0)
}

func TestLocationService_Ingest(t *testing.T) {
	ctx := context.Background()
	// Use a discarded logger or text logger to keep tests quiet
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	cfg := domain.GeofenceConfig{TargetLat: -6.1, TargetLng: 106.8, RadiusMeters: 500}

	loc := domain.VehicleLocation{
		VehicleID: "B1234XYZ",
		Lat:       -6.1001,
		Lng:       106.8001,
		Timestamp: time.Now(),
	}

	t.Run("Success Flow: Location saved, is within geofence, and alert is published", func(t *testing.T) {
		repo := new(MockLocationRepository)
		publisher := new(MockAlertPublisher)
		svc := NewLocationService(repo, publisher, cfg, logger)

		// 1. Expect location to be saved
		repo.On("Save", ctx, loc).Return(nil)
		
		// 2. Expect geofence check to return true (breach)
		repo.On("IsWithinGeofence", ctx, loc, cfg).Return(true, nil)
		
		// 3. Expect alert to be published
		publisher.On("Publish", ctx, mock.MatchedBy(func(a domain.GeofenceAlert) bool {
			return a.VehicleID == loc.VehicleID && a.Event == "geofence_entry" && a.Location.Latitude == loc.Lat
		})).Return(nil)

		// Execute
		err := svc.Ingest(ctx, loc)

		// Assert
		require.NoError(t, err)
		repo.AssertExpectations(t)
		publisher.AssertExpectations(t)
	})

	t.Run("Success Flow No Alert: Location saved, but is outside geofence, so alert is NOT published", func(t *testing.T) {
		repo := new(MockLocationRepository)
		publisher := new(MockAlertPublisher)
		svc := NewLocationService(repo, publisher, cfg, logger)

		// 1. Expect location to be saved
		repo.On("Save", ctx, loc).Return(nil)
		
		// 2. Expect geofence check to return false (no breach)
		repo.On("IsWithinGeofence", ctx, loc, cfg).Return(false, nil)
		
		// Note: No publisher.Publish expectation means it should not be called.

		// Execute
		err := svc.Ingest(ctx, loc)

		// Assert
		require.NoError(t, err)
		repo.AssertExpectations(t)
		publisher.AssertNotCalled(t, "Publish", mock.Anything, mock.Anything)
	})
}
