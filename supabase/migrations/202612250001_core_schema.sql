-- 0001_core_schema.sql
-- Locked Master Database Contract (core.users) + Multi-Tenant Core Schema + RLS Helpers

CREATE SCHEMA IF NOT EXISTS core;

-- Shared updated_at trigger helper
CREATE OR REPLACE FUNCTION core.set_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pg_catalog
AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$;

-- ============================================================================
-- LOCKED CONTRACT: core.users
-- Do NOT add vertical-specific columns or tenant roles to core.users.
-- ============================================================================
CREATE TABLE core.users (
    user_id       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    auth_user_id  UUID UNIQUE REFERENCES auth.users(id), -- NULL for walk-in guests/customers
    user_name     TEXT NOT NULL,
    user_mobile   TEXT,
    user_email    TEXT,

    is_active     BOOLEAN NOT NULL DEFAULT true,   -- false = globally disabled/blocked
    is_verified   BOOLEAN NOT NULL DEFAULT false,  -- true = mobile/email verified via OTP/link
    is_user       BOOLEAN NOT NULL DEFAULT false,  -- true = registered platform user; false = guest/customer only

    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_user_contact CHECK (user_mobile IS NOT NULL OR user_email IS NOT NULL),
    CONSTRAINT chk_registered_has_auth CHECK (is_user = false OR auth_user_id IS NOT NULL)
);

CREATE UNIQUE INDEX uq_users_mobile ON core.users (user_mobile) WHERE user_mobile IS NOT NULL;
CREATE UNIQUE INDEX uq_users_email  ON core.users (lower(user_email)) WHERE user_email IS NOT NULL;

CREATE TRIGGER trg_core_users_updated_at
    BEFORE UPDATE ON core.users
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

-- ============================================================================
-- Tenancy, Memberships, Enabled Modules, Audit Logs, Idempotency
-- ============================================================================
CREATE TABLE core.tenants (
    tenant_id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    legal_name  TEXT,
    gstin       TEXT,
    state_code  TEXT,
    timezone    TEXT NOT NULL DEFAULT 'Asia/Kolkata',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    settings    JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT chk_tenant_slug CHECK (slug ~ '^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$')
);

CREATE TRIGGER trg_core_tenants_updated_at
    BEFORE UPDATE ON core.tenants
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE core.tenant_memberships (
    membership_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    user_id       UUID NOT NULL REFERENCES core.users(user_id) ON DELETE CASCADE,
    role          TEXT NOT NULL CHECK (role IN ('owner', 'admin', 'manager', 'guard', 'host', 'cashier', 'kitchen', 'viewer')),
    is_active     BOOLEAN NOT NULL DEFAULT true,
    metadata      JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, user_id)
);

CREATE INDEX idx_tenant_memberships_user ON core.tenant_memberships (user_id) WHERE is_active = true;
CREATE INDEX idx_tenant_memberships_tenant ON core.tenant_memberships (tenant_id);

CREATE TRIGGER trg_core_tenant_memberships_updated_at
    BEFORE UPDATE ON core.tenant_memberships
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE core.tenant_modules (
    tenant_module_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    module_key       TEXT NOT NULL CHECK (module_key ~ '^[a-z][a-z0-9_]{1,31}$'),
    is_enabled       BOOLEAN NOT NULL DEFAULT true,
    config           JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, module_key)
);

CREATE INDEX idx_tenant_modules_tenant ON core.tenant_modules (tenant_id) WHERE is_enabled = true;

CREATE TRIGGER trg_core_tenant_modules_updated_at
    BEFORE UPDATE ON core.tenant_modules
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE core.audit_logs (
    audit_id      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    actor_user_id UUID REFERENCES core.users(user_id),
    module_key    TEXT NOT NULL,
    action        TEXT NOT NULL,
    entity_type   TEXT NOT NULL,
    entity_id     UUID,
    payload       JSONB NOT NULL DEFAULT '{}'::jsonb,
    ip_address    TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_logs_tenant_created ON core.audit_logs (tenant_id, created_at DESC);

CREATE TABLE core.idempotency_keys (
    idempotency_id  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    actor_user_id   UUID REFERENCES core.users(user_id),
    idempotency_key TEXT NOT NULL,
    method          TEXT NOT NULL,
    path            TEXT NOT NULL,
    request_hash    TEXT NOT NULL,
    response_status INT,
    response_body   JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL DEFAULT (now() + interval '24 hours'),

    UNIQUE (tenant_id, method, path, idempotency_key)
);

CREATE INDEX idx_idempotency_expires ON core.idempotency_keys (expires_at);

-- ============================================================================
-- RLS Context Helpers & Defense-in-Depth Policies
-- ============================================================================
CREATE OR REPLACE FUNCTION core.current_tenant_id()
RETURNS UUID
LANGUAGE sql
STABLE
SET search_path = pg_catalog
AS $$
    SELECT NULLIF(current_setting('app.current_tenant_id', true), '')::uuid;
$$;

CREATE OR REPLACE FUNCTION core.current_user_id()
RETURNS UUID
LANGUAGE sql
STABLE
SET search_path = core, auth, pg_catalog
AS $$
    SELECT COALESCE(
        NULLIF(current_setting('app.current_user_id', true), '')::uuid,
        (SELECT u.user_id FROM core.users u WHERE u.auth_user_id = auth.uid() LIMIT 1)
    );
$$;

CREATE OR REPLACE FUNCTION core.is_tenant_member(p_tenant_id UUID)
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = core, public
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM core.tenant_memberships tm
        WHERE tm.tenant_id = p_tenant_id
          AND tm.user_id = core.current_user_id()
          AND tm.is_active = true
    );
$$;

ALTER TABLE core.users ENABLE ROW LEVEL SECURITY;
ALTER TABLE core.tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE core.tenant_memberships ENABLE ROW LEVEL SECURITY;
ALTER TABLE core.tenant_modules ENABLE ROW LEVEL SECURITY;
ALTER TABLE core.audit_logs ENABLE ROW LEVEL SECURITY;
ALTER TABLE core.idempotency_keys ENABLE ROW LEVEL SECURITY;

-- core.users: self or shared tenant members
CREATE POLICY core_users_select ON core.users
    FOR SELECT
    USING (
        auth_user_id = auth.uid()
        OR user_id = core.current_user_id()
        OR EXISTS (
            SELECT 1
            FROM core.tenant_memberships tm
            WHERE tm.user_id = core.users.user_id
              AND tm.tenant_id = core.current_tenant_id()
              AND tm.is_active = true
        )
    );

CREATE POLICY core_users_update_self ON core.users
    FOR UPDATE
    USING (auth_user_id = auth.uid() OR user_id = core.current_user_id())
    WITH CHECK (auth_user_id = auth.uid() OR user_id = core.current_user_id());

-- core.tenants: visible to active members or active tenant context
CREATE POLICY core_tenants_select ON core.tenants
    FOR SELECT
    USING (
        tenant_id = core.current_tenant_id()
        OR core.is_tenant_member(tenant_id)
    );

-- Tenant-scoped core tables
CREATE POLICY core_tenant_memberships_isolation ON core.tenant_memberships
    FOR ALL
    USING (tenant_id = core.current_tenant_id() OR user_id = core.current_user_id())
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY core_tenant_modules_isolation ON core.tenant_modules
    FOR ALL
    USING (tenant_id = core.current_tenant_id() OR core.is_tenant_member(tenant_id))
    WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY core_audit_logs_isolation ON core.audit_logs
    FOR ALL
    USING (
        tenant_id = core.current_tenant_id()
        OR (tenant_id IS NULL AND actor_user_id = core.current_user_id())
    )
    WITH CHECK (
        tenant_id = core.current_tenant_id()
        OR (tenant_id IS NULL AND actor_user_id = core.current_user_id())
    );

CREATE POLICY core_idempotency_keys_isolation ON core.idempotency_keys
    FOR ALL
    USING (tenant_id = core.current_tenant_id())
    WITH CHECK (tenant_id = core.current_tenant_id());
