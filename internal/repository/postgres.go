package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/luthfiarsyad/fleet-track-core/internal/domain"
)

type postgresRepo struct {
	pool *pgxpool.Pool
}

// NewPool creates a tuned pgxpool ready for high-volume ingestion.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("repository: parse dsn: %w", err)
	}

	cfg.MaxConns = 20
	cfg.MinConns = 5
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 10 * time.Minute
	cfg.HealthCheckPeriod = time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("repository: create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("repository: ping: %w", err)
	}

	return pool, nil
}

// NewRepository returns a domain.LocationRepository backed by PostgreSQL + PostGIS.
func NewRepository(pool *pgxpool.Pool) domain.LocationRepository {
	return &postgresRepo{pool: pool}
}

// -- Queries ------------------------------------------------------------------

// ST_MakePoint(lng, lat) — PostGIS convention is (x=longitude, y=latitude)
const saveQuery = `
INSERT INTO vehicle_locations (vehicle_id, location, created_at)
VALUES ($1, ST_MakePoint($3, $2)::geography, $4)`

// Composite index (vehicle_id, created_at DESC) makes this an index-only scan.
const latestQuery = `
SELECT id,
       vehicle_id,
       ST_Y(location::geometry) AS lat,
       ST_X(location::geometry) AS lng,
       created_at
FROM   vehicle_locations
WHERE  vehicle_id = $1
ORDER  BY created_at DESC
LIMIT  1`

// Uses idx_vl_created_at for the time range; vehicle_id filter is optional.
// Result is capped at 500 rows to protect against unbounded memory allocation.
const historyQuery = `
SELECT id,
       vehicle_id,
       ST_Y(location::geometry) AS lat,
       ST_X(location::geometry) AS lng,
       created_at
FROM   vehicle_locations
WHERE  ($1::varchar IS NULL OR vehicle_id = $1)
  AND  created_at >= $2
  AND  created_at <= $3
ORDER  BY created_at ASC
LIMIT  500`

// ST_DWithin on GEOGRAPHY automatically interprets the radius in metres.
// GIST index (idx_vl_location_gist) makes this sub-millisecond for 50m queries.
const geofenceQuery = `
SELECT EXISTS (
    SELECT 1
    WHERE  ST_DWithin(
               ST_MakePoint($1, $2)::geography,
               ST_MakePoint($3, $4)::geography,
               $5
           )
)`

// -- Implementations ----------------------------------------------------------

func (r *postgresRepo) Save(ctx context.Context, loc domain.VehicleLocation) error {
	_, err := r.pool.Exec(ctx, saveQuery,
		loc.VehicleID,   // $1
		loc.Lat,         // $2  — ST_MakePoint takes (lng, lat)
		loc.Lng,         // $3
		loc.Timestamp,   // $4
	)
	if err != nil {
		return fmt.Errorf("repository: save: %w", err)
	}
	return nil
}

func (r *postgresRepo) GetLatest(ctx context.Context, vehicleID string) (*domain.VehicleLocation, error) {
	var loc domain.VehicleLocation
	err := r.pool.QueryRow(ctx, latestQuery, vehicleID).
		Scan(&loc.ID, &loc.VehicleID, &loc.Lat, &loc.Lng, &loc.Timestamp)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("repository: get latest: %w", err)
	}
	return &loc, nil
}

func (r *postgresRepo) GetHistory(ctx context.Context, vehicleID string, start, end time.Time) ([]domain.VehicleLocation, error) {
	// Pass nil when vehicleID is empty so the nullable $1::varchar IS NULL check works.
	var vid interface{}
	if vehicleID != "" {
		vid = vehicleID
	}

	rows, err := r.pool.Query(ctx, historyQuery, vid, start, end)
	if err != nil {
		return nil, fmt.Errorf("repository: get history: %w", err)
	}
	defer rows.Close()

	locs := make([]domain.VehicleLocation, 0, 64)
	for rows.Next() {
		var loc domain.VehicleLocation
		if err := rows.Scan(&loc.ID, &loc.VehicleID, &loc.Lat, &loc.Lng, &loc.Timestamp); err != nil {
			return nil, fmt.Errorf("repository: scan history: %w", err)
		}
		locs = append(locs, loc)
	}
	return locs, rows.Err()
}

func (r *postgresRepo) IsWithinGeofence(ctx context.Context, loc domain.VehicleLocation, cfg domain.GeofenceConfig) (bool, error) {
	var within bool
	err := r.pool.QueryRow(ctx, geofenceQuery,
		cfg.TargetLng,    // $1 target longitude
		cfg.TargetLat,    // $2 target latitude
		loc.Lng,          // $3 vehicle longitude
		loc.Lat,          // $4 vehicle latitude
		cfg.RadiusMeters, // $5 radius in metres
	).Scan(&within)
	if err != nil {
		return false, fmt.Errorf("repository: geofence check: %w", err)
	}
	return within, nil
}
