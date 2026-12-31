-- 202612260006_core_units_and_gate_v2.sql
-- Reusable Core Spatial Units & Household/Unit Memberships + Web Push + Gate v2 Zero-OTP Flows
-- Preserves locked core.users contract without alteration.

-- ============================================================================
-- 1. Reusable Spatial Units (core.units)
-- ============================================================================
CREATE TABLE core.units (
    unit_id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    block_tower    TEXT NOT NULL DEFAULT 'Main',
    floor          TEXT NOT NULL DEFAULT 'G',
    unit_code      TEXT NOT NULL,
    name           TEXT NOT NULL,
    unit_type      TEXT NOT NULL DEFAULT 'flat' CHECK (unit_type IN ('flat', 'villa', 'shop', 'office', 'dock', 'other')),
    occupancy_mode TEXT NOT NULL DEFAULT 'owner' CHECK (occupancy_mode IN ('owner', 'tenant', 'vacant')),
    is_active      BOOLEAN NOT NULL DEFAULT true,
    metadata       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, unit_code)
);

CREATE INDEX idx_core_units_lookup ON core.units (tenant_id, block_tower, floor, unit_code);

CREATE TRIGGER trg_core_units_updated_at
    BEFORE UPDATE ON core.units
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

ALTER TABLE core.units ENABLE ROW LEVEL SECURITY;

CREATE POLICY core_units_tenant_isolation ON core.units
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- 2. Reusable Unit Memberships (core.unit_memberships)
-- ============================================================================
CREATE TABLE core.unit_memberships (
    unit_membership_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    unit_id            UUID NOT NULL REFERENCES core.units(unit_id) ON DELETE CASCADE,
    user_id            UUID NOT NULL REFERENCES core.users(user_id) ON DELETE CASCADE,
    role               TEXT NOT NULL CHECK (role IN ('member_admin', 'member', 'tenant_admin', 'tenant')),
    can_approve        BOOLEAN NOT NULL DEFAULT true,
    notify_enabled     BOOLEAN NOT NULL DEFAULT true,
    is_active          BOOLEAN NOT NULL DEFAULT true,
    move_in_date       DATE,
    move_out_date      DATE,
    metadata           JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (unit_id, user_id)
);

CREATE INDEX idx_core_unit_memberships_unit_role ON core.unit_memberships (tenant_id, unit_id, role) WHERE is_active = true;
CREATE INDEX idx_core_unit_memberships_user ON core.unit_memberships (user_id) WHERE is_active = true;

CREATE TRIGGER trg_core_unit_memberships_updated_at
    BEFORE UPDATE ON core.unit_memberships
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

ALTER TABLE core.unit_memberships ENABLE ROW LEVEL SECURITY;

CREATE POLICY core_unit_memberships_tenant_isolation ON core.unit_memberships
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id() OR user_id = core.current_user_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- 3. Zero-Cost Web Push Subscriptions (core.push_subscriptions)
-- ============================================================================
CREATE TABLE core.push_subscriptions (
    subscription_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    user_id         UUID NOT NULL REFERENCES core.users(user_id) ON DELETE CASCADE,
    endpoint        TEXT NOT NULL,
    p256dh          TEXT NOT NULL,
    auth_key        TEXT NOT NULL,
    user_agent      TEXT,
    is_active       BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (user_id, endpoint)
);

CREATE INDEX idx_core_push_subscriptions_tenant_user ON core.push_subscriptions (tenant_id, user_id) WHERE is_active = true;

ALTER TABLE core.push_subscriptions ENABLE ROW LEVEL SECURITY;

CREATE POLICY core_push_subscriptions_tenant_isolation ON core.push_subscriptions
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id() OR user_id = core.current_user_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- 4. Gate Schema Upgrades (gate.*)
-- ============================================================================
ALTER TABLE gate.destinations
    ADD COLUMN IF NOT EXISTS unit_id UUID REFERENCES core.units(unit_id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_gate_destinations_unit ON gate.destinations (unit_id) WHERE unit_id IS NOT NULL;

ALTER TABLE gate.gates
    ADD COLUMN IF NOT EXISTS qr_mode TEXT NOT NULL DEFAULT 'both' CHECK (qr_mode IN ('static', 'dynamic', 'both')),
    ADD COLUMN IF NOT EXISTS static_qr_token TEXT UNIQUE DEFAULT replace(gen_random_uuid()::text, '-', ''),
    ADD COLUMN IF NOT EXISTS qr_secret TEXT NOT NULL DEFAULT replace(gen_random_uuid()::text || gen_random_uuid()::text, '-', ''),
    ADD COLUMN IF NOT EXISTS static_requires_pin BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE gate.passes
    ADD COLUMN IF NOT EXISTS unit_id UUID REFERENCES core.units(unit_id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS gate_id UUID REFERENCES gate.gates(gate_id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS poll_token TEXT,
    ADD COLUMN IF NOT EXISTS entry_mode TEXT NOT NULL DEFAULT 'gate_qr_request' CHECK (entry_mode IN ('gate_qr_request', 'preapproved_code', 'frequent_staff')),
    ADD COLUMN IF NOT EXISTS max_uses INT,
    ADD COLUMN IF NOT EXISTS used_count INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS approval_expires_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS schedule JSONB NOT NULL DEFAULT '{}'::jsonb;

ALTER TABLE gate.passes DROP CONSTRAINT IF EXISTS passes_status_check;
ALTER TABLE gate.passes ADD CONSTRAINT passes_status_check
    CHECK (status IN ('pending', 'approved', 'rejected', 'checked_in', 'checked_out', 'expired', 'cancelled', 'timed_out'));

CREATE INDEX IF NOT EXISTS idx_gate_passes_unit ON gate.passes (unit_id) WHERE unit_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_gate_passes_site_code ON gate.passes (tenant_id, site_id, pass_code);

ALTER TABLE gate.gate_events DROP CONSTRAINT IF EXISTS gate_events_event_type_check;
ALTER TABLE gate.gate_events ADD CONSTRAINT gate_events_event_type_check
    CHECK (event_type IN ('pass_created', 'approved', 'rejected', 'checked_in', 'checked_out', 'cancelled', 'denied', 'timed_out'));

CREATE TABLE gate.pass_units (
    pass_id         UUID NOT NULL REFERENCES gate.passes(pass_id) ON DELETE CASCADE,
    unit_id         UUID NOT NULL REFERENCES core.units(unit_id) ON DELETE CASCADE,
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    notify_on_entry BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    PRIMARY KEY (pass_id, unit_id)
);

CREATE INDEX idx_gate_pass_units_unit ON gate.pass_units (tenant_id, unit_id);

ALTER TABLE gate.pass_units ENABLE ROW LEVEL SECURITY;

CREATE POLICY gate_pass_units_tenant_isolation ON gate.pass_units
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());
