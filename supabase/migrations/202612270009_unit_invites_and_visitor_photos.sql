-- 202612270009_unit_invites_and_visitor_photos.sql
-- Unit Self-Onboarding Invites (core.unit_invites) & Private Visitor Photos (gate.*)

-- ============================================================================
-- 1. Reusable Unit Self-Onboarding Invites (core.unit_invites)
-- ============================================================================
CREATE TABLE core.unit_invites (
    invite_id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id          UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    unit_id            UUID NOT NULL REFERENCES core.units(unit_id) ON DELETE CASCADE,
    role               TEXT NOT NULL CHECK (role IN ('member_admin', 'member', 'tenant_admin', 'tenant')),
    invite_code        TEXT NOT NULL UNIQUE,
    max_uses           INT NOT NULL DEFAULT 1 CHECK (max_uses >= 1),
    used_count         INT NOT NULL DEFAULT 0,
    expires_at         TIMESTAMPTZ NOT NULL,
    is_active          BOOLEAN NOT NULL DEFAULT true,
    created_by_user_id UUID REFERENCES core.users(user_id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_core_unit_invites_unit ON core.unit_invites (tenant_id, unit_id, created_at DESC);
CREATE INDEX idx_core_unit_invites_active_code ON core.unit_invites (invite_code) WHERE is_active = true;

ALTER TABLE core.unit_invites ENABLE ROW LEVEL SECURITY;

CREATE POLICY core_unit_invites_tenant_isolation ON core.unit_invites
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- 2. Visitor Photo Path (gate.passes & gate.gate_events) + Private Bucket
-- ============================================================================
ALTER TABLE gate.passes
    ADD COLUMN IF NOT EXISTS visitor_photo_path TEXT;

ALTER TABLE gate.gate_events
    ADD COLUMN IF NOT EXISTS visitor_photo_path TEXT;

INSERT INTO storage.buckets (id, name, public, file_size_limit, allowed_mime_types)
VALUES ('visitor-photos', 'visitor-photos', false, 524288, ARRAY['image/jpeg', 'image/webp'])
ON CONFLICT (id) DO UPDATE
SET public             = false,
    file_size_limit    = 524288,
    allowed_mime_types = ARRAY['image/jpeg', 'image/webp'];
