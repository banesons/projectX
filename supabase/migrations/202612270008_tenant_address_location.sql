-- 0008_tenant_address_location.sql
-- Add structured address and GPS geofence location fields to core.tenants
-- so gate.sites and pos.outlets inherit workspace defaults automatically.

ALTER TABLE core.tenants
    ADD COLUMN IF NOT EXISTS address_line1 TEXT,
    ADD COLUMN IF NOT EXISTS address_line2 TEXT,
    ADD COLUMN IF NOT EXISTS city TEXT,
    ADD COLUMN IF NOT EXISTS state TEXT,
    ADD COLUMN IF NOT EXISTS pincode TEXT,
    ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS geofence_radius_m INT NOT NULL DEFAULT 200
        CHECK (geofence_radius_m BETWEEN 50 AND 5000);

-- Backfill demo-sandbox tenant with Mumbai address & coordinates
UPDATE core.tenants
SET address_line1     = COALESCE(address_line1, 'Pratap CHS Complex, Vakola Pipeline Road'),
    address_line2     = COALESCE(address_line2, 'Santacruz East'),
    city              = COALESCE(city, 'Mumbai'),
    state             = COALESCE(state, 'Maharashtra'),
    pincode           = COALESCE(pincode, '400055'),
    latitude          = 19.077444,
    longitude         = 72.848778,
    geofence_radius_m = 200
WHERE slug = 'demo-sandbox';

-- Align demo Main Campus site address & GPS with the demo workspace
UPDATE gate.sites s
SET address           = 'Pratap CHS Complex, Vakola Pipeline Road, Santacruz East, Mumbai, Maharashtra 400055',
    latitude          = 19.077444,
    longitude         = 72.848778,
    geofence_radius_m = 200
FROM core.tenants t
WHERE s.tenant_id = t.tenant_id
  AND t.slug = 'demo-sandbox'
  AND (s.code = 'MAIN' OR s.name = 'Main Campus');
