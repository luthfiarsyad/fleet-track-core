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

// geofenceQuery uses ST_DWithin to check whether a vehicle's last known point
// falls within radiusMeters of a target coordinate.
// ST_MakePoint($1, $2) = target (lng, lat)
// ST_MakePoint($3, $4) = vehicle (lng, lat)
// Both cast to GEOGRAPHY so that $5 is interpreted in metres.
const geofenceQuery = `
SELECT EXISTS (
	SELECT 1
	FROM (SELECT 1) AS _
	WHERE ST_DWithin(
		ST_MakePoint($1, $2)::geography,
		ST_MakePoint($3, $4)::geography,
		$5
	)
)`

// IsWithinGeofence returns true if loc is within radiusMeters of (targetLat, targetLng).
func (s *Store) IsWithinGeofence(
	ctx context.Context,
	loc VehicleLocation,
	targetLat, targetLng float64,
	radiusMeters float64,
) (bool, error) {
	var within bool
	err := s.pool.QueryRow(ctx, geofenceQuery,
		targetLng,    // $1 target longitude
		targetLat,    // $2 target latitude
		loc.Lng,      // $3 vehicle longitude
		loc.Lat,      // $4 vehicle latitude
		radiusMeters, // $5 radius in metres
	).Scan(&within)
	if err != nil {
		return false, fmt.Errorf("geofence query failed: %w", err)
	}
	return within, nil
}
