-- =============================================================================
-- fleet-track-core :: database schema (Transjakarta Specification)
-- =============================================================================

CREATE EXTENSION IF NOT EXISTS postgis;

-- vehicle_locations: primary event table
CREATE TABLE IF NOT EXISTS vehicle_locations (
    id          UUID         PRIMARY KEY  DEFAULT gen_random_uuid(),
    vehicle_id  VARCHAR(64)  NOT NULL,
    latitude    DOUBLE PRECISION NOT NULL,
    longitude   DOUBLE PRECISION NOT NULL,
    timestamp   TIMESTAMPTZ  NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_vl_vehicle_time
    ON vehicle_locations (vehicle_id, timestamp DESC);

CREATE INDEX IF NOT EXISTS idx_vl_timestamp
    ON vehicle_locations (timestamp DESC);
