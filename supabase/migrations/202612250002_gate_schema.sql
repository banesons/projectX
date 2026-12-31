-- 0002_gate_schema.sql
-- Vertical 1: Gate Management (sites, gates, destinations, passes, gate_events)

CREATE SCHEMA IF NOT EXISTS gate;

CREATE TABLE gate.sites (
    site_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    code        TEXT NOT NULL,
    address     TEXT,
    timezone    TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    metadata    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_gate_sites_tenant ON gate.sites (tenant_id);

CREATE TRIGGER trg_gate_sites_updated_at
    BEFORE UPDATE ON gate.sites
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE gate.gates (
    gate_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    site_id     UUID NOT NULL REFERENCES gate.sites(site_id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    code        TEXT NOT NULL,
    gate_type   TEXT NOT NULL DEFAULT 'mixed' CHECK (gate_type IN ('entry', 'exit', 'mixed', 'vehicle', 'pedestrian')),
    is_active   BOOLEAN NOT NULL DEFAULT true,
    metadata    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, site_id, code)
);

CREATE INDEX idx_gate_gates_tenant_site ON gate.gates (tenant_id, site_id);

CREATE TRIGGER trg_gate_gates_updated_at
    BEFORE UPDATE ON gate.gates
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE gate.destinations (
    destination_id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    site_id          UUID NOT NULL REFERENCES gate.sites(site_id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    code             TEXT NOT NULL,
    destination_type TEXT NOT NULL DEFAULT 'unit',
    host_user_id     UUID REFERENCES core.users(user_id),
    is_active        BOOLEAN NOT NULL DEFAULT true,
    metadata         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, site_id, code)
);

CREATE INDEX idx_gate_destinations_tenant_site ON gate.destinations (tenant_id, site_id);

CREATE TRIGGER trg_gate_destinations_updated_at
    BEFORE UPDATE ON gate.destinations
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE gate.passes (
    pass_id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    site_id         UUID NOT NULL REFERENCES gate.sites(site_id) ON DELETE CASCADE,
    destination_id  UUID REFERENCES gate.destinations(destination_id),
    visitor_user_id UUID NOT NULL REFERENCES core.users(user_id),
    host_user_id    UUID REFERENCES core.users(user_id),

    -- Historical snapshots captured at pass creation time
    visitor_name    TEXT NOT NULL,
    visitor_mobile  TEXT,

    pass_code       TEXT NOT NULL,
    pass_type       TEXT NOT NULL DEFAULT 'visitor' CHECK (pass_type IN ('visitor', 'delivery', 'cab', 'contractor', 'staff', 'vip')),
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected', 'checked_in', 'checked_out', 'expired', 'cancelled')),
    purpose         TEXT,
    vehicle_number  TEXT,
    valid_from      TIMESTAMPTZ NOT NULL DEFAULT now(),
    valid_until     TIMESTAMPTZ NOT NULL,
    approved_by     UUID REFERENCES core.users(user_id),
    approved_at     TIMESTAMPTZ,
    checked_in_at   TIMESTAMPTZ,
    checked_out_at  TIMESTAMPTZ,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by      UUID REFERENCES core.users(user_id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, pass_code),
    CONSTRAINT chk_gate_pass_validity CHECK (valid_until > valid_from)
);

CREATE INDEX idx_gate_passes_tenant_status ON gate.passes (tenant_id, status, created_at DESC);
CREATE INDEX idx_gate_passes_tenant_site ON gate.passes (tenant_id, site_id, created_at DESC);
CREATE INDEX idx_gate_passes_visitor ON gate.passes (visitor_user_id);

CREATE TRIGGER trg_gate_passes_updated_at
    BEFORE UPDATE ON gate.passes
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE gate.gate_events (
    event_id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    site_id         UUID NOT NULL REFERENCES gate.sites(site_id),
    gate_id         UUID REFERENCES gate.gates(gate_id),
    pass_id         UUID REFERENCES gate.passes(pass_id),
    destination_id  UUID REFERENCES gate.destinations(destination_id),
    visitor_user_id UUID NOT NULL REFERENCES core.users(user_id),
    guard_user_id   UUID REFERENCES core.users(user_id),

    -- Historical snapshots captured at event time
    visitor_name    TEXT NOT NULL,
    visitor_mobile  TEXT,

    event_type      TEXT NOT NULL CHECK (event_type IN ('pass_created', 'approved', 'rejected', 'checked_in', 'checked_out', 'cancelled', 'denied')),
    notes           TEXT,
    metadata        JSONB NOT NULL DEFAULT '{}'::jsonb,
    occurred_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_gate_events_tenant_occurred ON gate.gate_events (tenant_id, occurred_at DESC);
CREATE INDEX idx_gate_events_pass ON gate.gate_events (pass_id, occurred_at DESC);

-- ============================================================================
-- RLS Defense-in-Depth for gate.*
-- ============================================================================
ALTER TABLE gate.sites ENABLE ROW LEVEL SECURITY;
ALTER TABLE gate.gates ENABLE ROW LEVEL SECURITY;
ALTER TABLE gate.destinations ENABLE ROW LEVEL SECURITY;
ALTER TABLE gate.passes ENABLE ROW LEVEL SECURITY;
ALTER TABLE gate.gate_events ENABLE ROW LEVEL SECURITY;

CREATE POLICY gate_sites_tenant_isolation ON gate.sites
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY gate_gates_tenant_isolation ON gate.gates
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY gate_destinations_tenant_isolation ON gate.destinations
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY gate_passes_tenant_isolation ON gate.passes
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY gate_events_tenant_isolation ON gate.gate_events
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());
