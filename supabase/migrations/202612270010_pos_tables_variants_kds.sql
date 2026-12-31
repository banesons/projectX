-- 202612270010_pos_tables_variants_kds.sql
-- Restaurant POS Pilot Polish:
--   1. Floor & Table Map (pos.tables) + nullable table_id on pos.orders
--   2. Item Variants & Modifier Groups on pos.menu_items + snapshot selections on pos.order_items

CREATE TABLE IF NOT EXISTS pos.tables (
    table_id      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id     UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id     UUID NOT NULL REFERENCES pos.outlets(outlet_id) ON DELETE CASCADE,
    floor_section TEXT NOT NULL DEFAULT 'Main Hall',
    table_code    TEXT NOT NULL,
    capacity      INT NOT NULL DEFAULT 4 CHECK (capacity > 0),
    sort_order    INT NOT NULL DEFAULT 0,
    is_active     BOOLEAN NOT NULL DEFAULT true,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, outlet_id, table_code)
);

CREATE INDEX IF NOT EXISTS idx_pos_tables_outlet
    ON pos.tables (tenant_id, outlet_id, floor_section, sort_order, table_code);

DROP TRIGGER IF EXISTS trg_pos_tables_updated_at ON pos.tables;
CREATE TRIGGER trg_pos_tables_updated_at
    BEFORE UPDATE ON pos.tables
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

ALTER TABLE pos.tables ENABLE ROW LEVEL SECURITY;

DROP POLICY IF EXISTS pos_tables_tenant_isolation ON pos.tables;
CREATE POLICY pos_tables_tenant_isolation ON pos.tables
    FOR ALL
    USING (core.is_super_admin() OR tenant_id = core.current_tenant_id())
    WITH CHECK (core.is_super_admin() OR tenant_id = core.current_tenant_id());

-- Link orders to pos.tables while preserving snapshot table_label
ALTER TABLE pos.orders
    ADD COLUMN IF NOT EXISTS table_id UUID REFERENCES pos.tables(table_id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_pos_orders_active_table
    ON pos.orders (tenant_id, table_id)
    WHERE table_id IS NOT NULL AND status IN ('open', 'in_kitchen', 'ready');

-- Item variants & modifiers
ALTER TABLE pos.menu_items
    ADD COLUMN IF NOT EXISTS variants JSONB NOT NULL DEFAULT '[]'::jsonb,
    ADD COLUMN IF NOT EXISTS modifier_groups JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE pos.order_items
    ADD COLUMN IF NOT EXISTS selected_variant JSONB,
    ADD COLUMN IF NOT EXISTS selected_modifiers JSONB NOT NULL DEFAULT '[]'::jsonb;
