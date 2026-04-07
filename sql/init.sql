-- =============================================================================
-- fleet-track-core :: database schema
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS postgis;

-- vehicle_locations: primary event-sourced table
-- location is stored as GEOGRAPHY(POINT, 4326) — distances are in metres by default
CREATE TABLE IF NOT EXISTS vehicle_locations (
    id          UUID         PRIMARY KEY  DEFAULT gen_random_uuid(),
    vehicle_id  VARCHAR(64)  NOT NULL,
    location    GEOGRAPHY(POINT, 4326) NOT NULL,
    created_at  TIMESTAMPTZ  NOT NULL     DEFAULT NOW()
);

-- Composite B-tree: covers "latest-per-vehicle" query entirely (index-only scan)
-- ORDER BY created_at DESC + LIMIT 1 hits this index, no table heap access needed.
CREATE INDEX IF NOT EXISTS idx_vl_vehicle_time
    ON vehicle_locations (vehicle_id, created_at DESC);

-- GIST spatial index: enables sub-millisecond ST_DWithin 50m radius lookups
CREATE INDEX IF NOT EXISTS idx_vl_location_gist
    ON vehicle_locations USING GIST (location);

-- B-tree on created_at alone: covers time-range history scans that span vehicles
CREATE INDEX IF NOT EXISTS idx_vl_created_at
    ON vehicle_locations (created_at DESC);
