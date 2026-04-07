-- Enable PostGIS extension (required for GEOGRAPHY/GEOMETRY types and spatial functions)
CREATE EXTENSION IF NOT EXISTS postgis;

-- Create table vehicle_locations
CREATE TABLE IF NOT EXISTS vehicle_locations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    vehicle_id VARCHAR(255) NOT NULL,
    -- SRID 4326 is standard WGS 84 longitude/latitude
    location GEOGRAPHY(POINT, 4326) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- Create a GIST index on the location column for high-speed spatial queries
CREATE INDEX IF NOT EXISTS idx_vehicle_locations_location ON vehicle_locations USING GIST (location);

-- Composite index to optimize "latest location per vehicle" queries
CREATE INDEX IF NOT EXISTS idx_vehicle_locations_vid_ts ON vehicle_locations (vehicle_id, created_at DESC);

-- Index for temporal range queries (GET /history)
CREATE INDEX IF NOT EXISTS idx_vehicle_locations_ts ON vehicle_locations (created_at);

-- =====================================================================
-- SAMPLE QUERIES
-- =====================================================================

-- Example 1: Insert a new location record
-- ST_MakePoint takes (longitude, latitude)
-- INSERT INTO vehicle_locations (vehicle_id, location)
-- VALUES (
--     'vehicle-abc-123',
--     ST_MakePoint(106.8227, -6.1744)::geography -- Example: Jakarta Monument (Monas)
-- );

-- Example 2: Query to check if a vehicle is within 50 meters of a specific lat/lng point.
-- ST_DWithin uses meters when working with the GEOGRAPHY type.
--
-- SELECT 
--     id, 
--     vehicle_id, 
--     location, 
--     created_at
-- FROM 
--     vehicle_locations
-- WHERE 
--     ST_DWithin(
--         location, 
--         ST_MakePoint(106.8228, -6.1745)::geography, -- Target Longitude, Latitude
--         50 -- 50 meters
--     );
