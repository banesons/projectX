-- 0007_gate_privacy_geofence_exports.sql
-- Gate Privacy, Admin Visitor Data Export Requests, Midnight Auto-Checkout & Geofence Auto-Checkout

-- ============================================================================
-- 1. Site Geofence Coordinates (gate.sites)
-- ============================================================================
ALTER TABLE gate.sites
    ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS geofence_radius_m INT NOT NULL DEFAULT 200 CHECK (geofence_radius_m BETWEEN 50 AND 5000);

UPDATE gate.sites
SET latitude = 19.0822,
    longitude = 72.8417,
    geofence_radius_m = 200
WHERE code = 'MAIN' OR name = 'Main Campus';

-- ============================================================================
-- 2. Pass Geofence & Checkout Metadata (gate.passes)
-- ============================================================================
ALTER TABLE gate.passes
    ADD COLUMN IF NOT EXISTS checkout_reason TEXT CHECK (checkout_reason IN ('guard_manual', 'auto_midnight', 'auto_geofence', 'occupant_manual')),
    ADD COLUMN IF NOT EXISTS last_location_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS outside_geofence_strikes INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS idx_gate_passes_checked_in
    ON gate.passes (status, checked_in_at)
    WHERE status = 'checked_in';

-- ============================================================================
-- 3. Society Admin Data Export Requests (gate.data_export_requests)
-- ============================================================================
CREATE TABLE gate.data_export_requests (
    request_id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id            UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    requested_by_user_id UUID NOT NULL REFERENCES core.users(user_id),
    from_date            DATE NOT NULL,
    to_date              DATE NOT NULL,
    unit_id              UUID REFERENCES core.units(unit_id) ON DELETE SET NULL,
    reason               TEXT NOT NULL,
    status               TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'fulfilled', 'rejected')),
    reviewed_by_user_id  UUID REFERENCES core.users(user_id),
    reviewed_at          TIMESTAMPTZ,
    review_notes         TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_gate_export_date_range CHECK (to_date >= from_date)
);

CREATE INDEX idx_gate_export_requests_tenant ON gate.data_export_requests (tenant_id, status, created_at DESC);
CREATE INDEX idx_gate_export_requests_status ON gate.data_export_requests (status, created_at DESC);

CREATE TRIGGER trg_gate_data_export_requests_updated_at
    BEFORE UPDATE ON gate.data_export_requests
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

ALTER TABLE gate.data_export_requests ENABLE ROW LEVEL SECURITY;

CREATE POLICY gate_data_export_requests_isolation ON gate.data_export_requests
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());
