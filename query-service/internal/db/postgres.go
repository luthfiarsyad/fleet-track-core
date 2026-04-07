package db

import (
	"context"
	"fmt"
	"time"

	"github.com/fleet-track-bs/query-service/internal/models"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	pool *pgxpool.Pool
}

func NewPool(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping db: %w", err)
	}

	return &Store{pool: pool}, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

// GetLatestLocation fetches the most recent record for a specific vehicle.
// Optimized via the (vehicle_id, created_at DESC) index.
func (s *Store) GetLatestLocation(ctx context.Context, vehicleID string) (*models.VehicleLocation, error) {
	query := `
		SELECT id, vehicle_id, ST_Y(location::geometry) as lat, ST_X(location::geometry) as lng, created_at
		FROM vehicle_locations
		WHERE vehicle_id = $1
		ORDER BY created_at DESC
		LIMIT 1
	`
	var loc models.VehicleLocation
	err := s.pool.QueryRow(ctx, query, vehicleID).Scan(&loc.ID, &loc.VehicleID, &loc.Lat, &loc.Lng, &loc.Timestamp)
	if err != nil {
		return nil, err
	}
	return &loc, nil
}

// GetLocationHistory fetches records within a time range.
// Optimized via index on created_at. Capped results at 1000 to prevent OOM on high-volume ranges.
func (s *Store) GetLocationHistory(ctx context.Context, start, end time.Time) ([]models.VehicleLocation, error) {
	query := `
		SELECT id, vehicle_id, ST_Y(location::geometry) as lat, ST_X(location::geometry) as lng, created_at
		FROM vehicle_locations
		WHERE created_at >= $1 AND created_at <= $2
		ORDER BY created_at ASC
		LIMIT 1000
	`
	rows, err := s.pool.Query(ctx, query, start, end)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var locations []models.VehicleLocation
	for rows.Next() {
		var loc models.VehicleLocation
		if err := rows.Scan(&loc.ID, &loc.VehicleID, &loc.Lat, &loc.Lng, &loc.Timestamp); err != nil {
			return nil, err
		}
		locations = append(locations, loc)
	}
	return locations, nil
}
