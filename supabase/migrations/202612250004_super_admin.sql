-- 0004_super_admin.sql
-- Platform Super Admin layer (without altering locked core.users contract)

CREATE TABLE core.platform_admins (
    user_id    UUID PRIMARY KEY REFERENCES core.users(user_id) ON DELETE CASCADE,
    is_active  BOOLEAN NOT NULL DEFAULT true,
    granted_by UUID REFERENCES core.users(user_id),
    notes      TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TRIGGER trg_core_platform_admins_updated_at
    BEFORE UPDATE ON core.platform_admins
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE OR REPLACE FUNCTION core.is_super_admin()
RETURNS BOOLEAN
LANGUAGE sql
STABLE
SECURITY DEFINER
SET search_path = core, pg_catalog
AS $$
    SELECT EXISTS (
        SELECT 1
        FROM core.platform_admins pa
        JOIN core.users u ON u.user_id = pa.user_id
        WHERE pa.user_id = core.current_user_id()
          AND pa.is_active = true
          AND u.is_active = true
    );
$$;

ALTER TABLE core.platform_admins ENABLE ROW LEVEL SECURITY;

CREATE POLICY core_platform_admins_access ON core.platform_admins
    FOR ALL
    USING (core.is_super_admin() OR user_id = core.current_user_id())
    WITH CHECK (core.is_super_admin());

-- ============================================================================
-- Update core.* RLS policies to permit active Super Admins across tenants
-- ============================================================================
DROP POLICY IF EXISTS core_users_select ON core.users;
CREATE POLICY core_users_select ON core.users
    FOR SELECT
    USING (
        core.is_super_admin()
        OR auth_user_id = auth.uid()
        OR user_id = core.current_user_id()
        OR EXISTS (
            SELECT 1
            FROM core.tenant_memberships tm
            WHERE tm.user_id = core.users.user_id
              AND tm.tenant_id = core.current_tenant_id()
              AND tm.is_active = true
        )
    );

DROP POLICY IF EXISTS core_tenants_select ON core.tenants;
CREATE POLICY core_tenants_select ON core.tenants
    FOR ALL
    USING (
        core.is_super_admin()
        OR tenant_id = core.current_tenant_id()
        OR core.is_tenant_member(tenant_id)
    )
    WITH CHECK (core.is_super_admin());

DROP POLICY IF EXISTS core_tenant_memberships_isolation ON core.tenant_memberships;
CREATE POLICY core_tenant_memberships_isolation ON core.tenant_memberships
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id() OR user_id = core.current_user_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS core_tenant_modules_isolation ON core.tenant_modules;
CREATE POLICY core_tenant_modules_isolation ON core.tenant_modules
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id() OR core.is_tenant_member(tenant_id))
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS core_audit_logs_isolation ON core.audit_logs;
CREATE POLICY core_audit_logs_isolation ON core.audit_logs
    FOR ALL
    USING (
        core.is_super_admin()
        OR tenant_id = core.current_tenant_id()
        OR (tenant_id IS NULL AND actor_user_id = core.current_user_id())
    )
    WITH CHECK (
        core.is_super_admin()
        OR tenant_id = core.current_tenant_id()
        OR (tenant_id IS NULL AND actor_user_id = core.current_user_id())
    );

DROP POLICY IF EXISTS core_idempotency_keys_isolation ON core.idempotency_keys;
CREATE POLICY core_idempotency_keys_isolation ON core.idempotency_keys
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- Update gate.* RLS policies to permit active Super Admins across tenants
-- ============================================================================
DROP POLICY IF EXISTS gate_sites_tenant_isolation ON gate.sites;
CREATE POLICY gate_sites_tenant_isolation ON gate.sites
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS gate_gates_tenant_isolation ON gate.gates;
CREATE POLICY gate_gates_tenant_isolation ON gate.gates
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS gate_destinations_tenant_isolation ON gate.destinations;
CREATE POLICY gate_destinations_tenant_isolation ON gate.destinations
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS gate_passes_tenant_isolation ON gate.passes;
CREATE POLICY gate_passes_tenant_isolation ON gate.passes
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS gate_events_tenant_isolation ON gate.gate_events;
CREATE POLICY gate_events_tenant_isolation ON gate.gate_events
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- ============================================================================
-- Update pos.* RLS policies to permit active Super Admins across tenants
-- ============================================================================
DROP POLICY IF EXISTS pos_outlets_tenant_isolation ON pos.outlets;
CREATE POLICY pos_outlets_tenant_isolation ON pos.outlets
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_menu_categories_tenant_isolation ON pos.menu_categories;
CREATE POLICY pos_menu_categories_tenant_isolation ON pos.menu_categories
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_menu_items_tenant_isolation ON pos.menu_items;
CREATE POLICY pos_menu_items_tenant_isolation ON pos.menu_items
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_orders_tenant_isolation ON pos.orders;
CREATE POLICY pos_orders_tenant_isolation ON pos.orders
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_kots_tenant_isolation ON pos.kots;
CREATE POLICY pos_kots_tenant_isolation ON pos.kots
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_order_items_tenant_isolation ON pos.order_items;
CREATE POLICY pos_order_items_tenant_isolation ON pos.order_items
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_invoice_sequences_tenant_isolation ON pos.invoice_sequences;
CREATE POLICY pos_invoice_sequences_tenant_isolation ON pos.invoice_sequences
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_invoices_tenant_isolation ON pos.invoices;
CREATE POLICY pos_invoices_tenant_isolation ON pos.invoices
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_invoice_items_tenant_isolation ON pos.invoice_items;
CREATE POLICY pos_invoice_items_tenant_isolation ON pos.invoice_items
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

DROP POLICY IF EXISTS pos_payments_tenant_isolation ON pos.payments;
CREATE POLICY pos_payments_tenant_isolation ON pos.payments
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());
