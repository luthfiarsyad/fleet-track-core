package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Store wraps a pgxpool connection pool.
type Store struct {
	pool *pgxpool.Pool
}

// NewPool creates and validates a new PostgreSQL connection pool.
func NewPool(ctx context.Context, databaseURL string) (*Store, error) {
	poolConfig, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse database URL: %w", err)
	}

	// Pool tuning
	poolConfig.MaxConns = 10
	poolConfig.MinConns = 2
	poolConfig.MaxConnLifetime = 1 * time.Hour
	poolConfig.MaxConnIdleTime = 30 * time.Minute
	poolConfig.HealthCheckPeriod = 1 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	// Validate connectivity
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	return &Store{pool: pool}, nil
}

// Close releases all connections in the pool.
func (s *Store) Close() {
	s.pool.Close()
}

// VehicleLocation represents a parsed MQTT payload ready to be stored.
type VehicleLocation struct {
	VehicleID string
	Lat       float64
	Lng       float64
	Timestamp time.Time
}

const insertQuery = `
INSERT INTO vehicle_locations (vehicle_id, location, created_at)
VALUES (
	$1,
	ST_MakePoint($3, $2)::geography,
	$4
)`

// InsertLocation persists a single vehicle location record.
// Note: ST_MakePoint expects (longitude, latitude) — i.e. (Lng, Lat).
func (s *Store) InsertLocation(ctx context.Context, loc VehicleLocation) error {
	_, err := s.pool.Exec(ctx, insertQuery,
		loc.VehicleID, // $1 vehicle_id
		loc.Lat,       // $2 latitude
		loc.Lng,       // $3 longitude (ST_MakePoint(lng, lat))
		loc.Timestamp, // $4 created_at
	)
	if err != nil {
		return fmt.Errorf("failed to insert vehicle location: %w", err)
	}
	return nil
}
