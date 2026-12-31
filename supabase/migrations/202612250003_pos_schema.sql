-- 0003_pos_schema.sql
-- Vertical 2: Restaurant Billing / POS
-- Guardrails:
--   * All monetary values stored as BIGINT minor units (paise)
--   * Finalized GST invoices are immutable; cancellations/refunds issue credit notes
--   * Gap-free sequential invoice numbering per tenant per financial year

CREATE SCHEMA IF NOT EXISTS pos;

CREATE TABLE pos.outlets (
    outlet_id      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id      UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    name           TEXT NOT NULL,
    code           TEXT NOT NULL,
    gstin          TEXT,
    state_code     TEXT NOT NULL DEFAULT '27',
    address        TEXT,
    phone          TEXT,
    invoice_prefix TEXT NOT NULL DEFAULT 'INV',
    is_active      BOOLEAN NOT NULL DEFAULT true,
    settings       JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, code)
);

CREATE INDEX idx_pos_outlets_tenant ON pos.outlets (tenant_id);

CREATE TRIGGER trg_pos_outlets_updated_at
    BEFORE UPDATE ON pos.outlets
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE pos.menu_categories (
    category_id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id   UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id   UUID NOT NULL REFERENCES pos.outlets(outlet_id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    sort_order  INT NOT NULL DEFAULT 0,
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, outlet_id, name)
);

CREATE INDEX idx_pos_menu_categories_outlet ON pos.menu_categories (tenant_id, outlet_id, sort_order);

CREATE TRIGGER trg_pos_menu_categories_updated_at
    BEFORE UPDATE ON pos.menu_categories
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE pos.menu_items (
    item_id      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id    UUID NOT NULL REFERENCES pos.outlets(outlet_id) ON DELETE CASCADE,
    category_id  UUID REFERENCES pos.menu_categories(category_id) ON DELETE SET NULL,
    sku          TEXT NOT NULL,
    name         TEXT NOT NULL,
    description  TEXT,
    price_paise  BIGINT NOT NULL CHECK (price_paise >= 0),
    tax_rate_bps INT NOT NULL DEFAULT 500 CHECK (tax_rate_bps >= 0 AND tax_rate_bps <= 10000),
    hsn_sac_code TEXT NOT NULL DEFAULT '996331',
    is_veg       BOOLEAN NOT NULL DEFAULT true,
    is_available BOOLEAN NOT NULL DEFAULT true,
    metadata     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, outlet_id, sku)
);

CREATE INDEX idx_pos_menu_items_outlet ON pos.menu_items (tenant_id, outlet_id, category_id);

CREATE TRIGGER trg_pos_menu_items_updated_at
    BEFORE UPDATE ON pos.menu_items
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE pos.orders (
    order_id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id        UUID NOT NULL REFERENCES pos.outlets(outlet_id) ON DELETE CASCADE,
    order_number     TEXT NOT NULL,
    order_type       TEXT NOT NULL DEFAULT 'dine_in' CHECK (order_type IN ('dine_in', 'takeaway', 'delivery')),
    table_label      TEXT,
    customer_user_id UUID REFERENCES core.users(user_id),
    customer_name    TEXT,
    customer_mobile  TEXT,
    status           TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'in_kitchen', 'ready', 'billed', 'cancelled')),
    subtotal_paise   BIGINT NOT NULL DEFAULT 0 CHECK (subtotal_paise >= 0),
    discount_paise   BIGINT NOT NULL DEFAULT 0 CHECK (discount_paise >= 0),
    tax_paise        BIGINT NOT NULL DEFAULT 0 CHECK (tax_paise >= 0),
    total_paise      BIGINT NOT NULL DEFAULT 0 CHECK (total_paise >= 0),
    notes            TEXT,
    created_by       UUID REFERENCES core.users(user_id),
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, outlet_id, order_number)
);

CREATE INDEX idx_pos_orders_tenant_outlet ON pos.orders (tenant_id, outlet_id, created_at DESC);

CREATE TRIGGER trg_pos_orders_updated_at
    BEFORE UPDATE ON pos.orders
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE pos.kots (
    kot_id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id  UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id  UUID NOT NULL REFERENCES pos.outlets(outlet_id) ON DELETE CASCADE,
    order_id   UUID NOT NULL REFERENCES pos.orders(order_id) ON DELETE CASCADE,
    kot_number TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'preparing', 'ready', 'served', 'cancelled')),
    items      JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes      TEXT,
    created_by UUID REFERENCES core.users(user_id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, outlet_id, kot_number)
);

CREATE INDEX idx_pos_kots_order ON pos.kots (tenant_id, order_id, created_at);

CREATE TRIGGER trg_pos_kots_updated_at
    BEFORE UPDATE ON pos.kots
    FOR EACH ROW EXECUTE FUNCTION core.set_updated_at();

CREATE TABLE pos.order_items (
    order_item_id   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    order_id        UUID NOT NULL REFERENCES pos.orders(order_id) ON DELETE CASCADE,
    kot_id          UUID REFERENCES pos.kots(kot_id) ON DELETE SET NULL,
    menu_item_id    UUID NOT NULL REFERENCES pos.menu_items(item_id),
    item_name       TEXT NOT NULL,
    hsn_sac_code    TEXT NOT NULL DEFAULT '996331',
    quantity        INT NOT NULL CHECK (quantity > 0),
    unit_price_paise BIGINT NOT NULL CHECK (unit_price_paise >= 0),
    tax_rate_bps    INT NOT NULL CHECK (tax_rate_bps >= 0 AND tax_rate_bps <= 10000),
    subtotal_paise  BIGINT NOT NULL CHECK (subtotal_paise >= 0),
    tax_paise       BIGINT NOT NULL CHECK (tax_paise >= 0),
    total_paise     BIGINT NOT NULL CHECK (total_paise >= 0),
    notes           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_pos_order_items_order ON pos.order_items (tenant_id, order_id);

-- Gap-free sequential invoice counter per tenant per financial year (e.g. '2026-27')
CREATE TABLE pos.invoice_sequences (
    tenant_id UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    fy_code   TEXT NOT NULL,
    last_seq  BIGINT NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
    PRIMARY KEY (tenant_id, fy_code)
);

CREATE OR REPLACE FUNCTION pos.next_invoice_seq(p_tenant_id UUID, p_fy_code TEXT)
RETURNS BIGINT
LANGUAGE plpgsql
SET search_path = pos, pg_catalog
AS $$
DECLARE
    v_seq BIGINT;
BEGIN
    INSERT INTO pos.invoice_sequences (tenant_id, fy_code, last_seq)
    VALUES (p_tenant_id, p_fy_code, 1)
    ON CONFLICT (tenant_id, fy_code)
    DO UPDATE SET last_seq = pos.invoice_sequences.last_seq + 1
    RETURNING last_seq INTO v_seq;

    RETURN v_seq;
END;
$$;

CREATE TABLE pos.invoices (
    invoice_id        UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    outlet_id         UUID NOT NULL REFERENCES pos.outlets(outlet_id),
    order_id          UUID REFERENCES pos.orders(order_id),
    document_type     TEXT NOT NULL DEFAULT 'tax_invoice' CHECK (document_type IN ('tax_invoice', 'credit_note')),
    parent_invoice_id UUID REFERENCES pos.invoices(invoice_id),
    fy_code           TEXT NOT NULL,
    sequence_number   BIGINT NOT NULL CHECK (sequence_number > 0),
    invoice_number    TEXT NOT NULL,

    customer_user_id  UUID REFERENCES core.users(user_id),
    -- Historical snapshots captured at invoice time
    customer_name     TEXT NOT NULL,
    customer_mobile   TEXT,
    customer_gstin    TEXT,
    seller_gstin      TEXT,
    place_of_supply   TEXT NOT NULL DEFAULT '27',

    subtotal_paise    BIGINT NOT NULL,
    discount_paise    BIGINT NOT NULL DEFAULT 0,
    cgst_paise        BIGINT NOT NULL DEFAULT 0,
    sgst_paise        BIGINT NOT NULL DEFAULT 0,
    igst_paise        BIGINT NOT NULL DEFAULT 0,
    total_tax_paise   BIGINT NOT NULL DEFAULT 0,
    round_off_paise   BIGINT NOT NULL DEFAULT 0,
    total_paise       BIGINT NOT NULL,

    is_finalized      BOOLEAN NOT NULL DEFAULT true,
    issued_by         UUID REFERENCES core.users(user_id),
    issued_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    notes             TEXT,
    metadata          JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    UNIQUE (tenant_id, invoice_number),
    UNIQUE (tenant_id, fy_code, sequence_number),
    CONSTRAINT chk_credit_note_parent CHECK (document_type = 'tax_invoice' OR parent_invoice_id IS NOT NULL)
);

CREATE INDEX idx_pos_invoices_tenant_issued ON pos.invoices (tenant_id, issued_at DESC);
CREATE INDEX idx_pos_invoices_order ON pos.invoices (order_id) WHERE order_id IS NOT NULL;
CREATE INDEX idx_pos_invoices_parent ON pos.invoices (parent_invoice_id) WHERE parent_invoice_id IS NOT NULL;

CREATE TABLE pos.invoice_items (
    invoice_item_id  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    invoice_id       UUID NOT NULL REFERENCES pos.invoices(invoice_id),
    menu_item_id     UUID REFERENCES pos.menu_items(item_id),
    item_name        TEXT NOT NULL,
    hsn_sac_code     TEXT NOT NULL DEFAULT '996331',
    quantity         INT NOT NULL CHECK (quantity > 0),
    unit_price_paise BIGINT NOT NULL,
    discount_paise   BIGINT NOT NULL DEFAULT 0,
    taxable_paise    BIGINT NOT NULL,
    tax_rate_bps     INT NOT NULL,
    cgst_paise       BIGINT NOT NULL DEFAULT 0,
    sgst_paise       BIGINT NOT NULL DEFAULT 0,
    igst_paise       BIGINT NOT NULL DEFAULT 0,
    total_paise      BIGINT NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_pos_invoice_items_invoice ON pos.invoice_items (tenant_id, invoice_id);

-- Enforce immutability of finalized GST invoices and their line items
CREATE OR REPLACE FUNCTION pos.prevent_finalized_invoice_mutation()
RETURNS TRIGGER
LANGUAGE plpgsql
SET search_path = pos, pg_catalog
AS $$
BEGIN
    IF TG_TABLE_NAME = 'invoices' THEN
        IF OLD.is_finalized THEN
            RAISE EXCEPTION 'Finalized GST invoices are immutable; issue a credit note instead';
        END IF;
    ELSIF TG_TABLE_NAME = 'invoice_items' THEN
        IF EXISTS (SELECT 1 FROM pos.invoices i WHERE i.invoice_id = OLD.invoice_id AND i.is_finalized) THEN
            RAISE EXCEPTION 'Items of a finalized GST invoice are immutable';
        END IF;
    END IF;
    RETURN COALESCE(NEW, OLD);
END;
$$;

CREATE TRIGGER trg_pos_invoices_immutable
    BEFORE UPDATE OR DELETE ON pos.invoices
    FOR EACH ROW EXECUTE FUNCTION pos.prevent_finalized_invoice_mutation();

CREATE TRIGGER trg_pos_invoice_items_immutable
    BEFORE UPDATE OR DELETE ON pos.invoice_items
    FOR EACH ROW EXECUTE FUNCTION pos.prevent_finalized_invoice_mutation();

CREATE TABLE pos.payments (
    payment_id       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id        UUID NOT NULL REFERENCES core.tenants(tenant_id) ON DELETE CASCADE,
    invoice_id       UUID NOT NULL REFERENCES pos.invoices(invoice_id),
    payment_method   TEXT NOT NULL CHECK (payment_method IN ('cash', 'upi', 'card', 'wallet', 'bank_transfer', 'credit_note_adjustment')),
    amount_paise     BIGINT NOT NULL CHECK (amount_paise <> 0),
    status           TEXT NOT NULL DEFAULT 'captured' CHECK (status IN ('pending', 'captured', 'failed', 'refunded')),
    reference_number TEXT,
    collected_by     UUID REFERENCES core.users(user_id),
    paid_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    metadata         JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_pos_payments_invoice ON pos.payments (tenant_id, invoice_id);

-- ============================================================================
-- RLS Defense-in-Depth for pos.*
-- ============================================================================
ALTER TABLE pos.outlets ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.menu_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.menu_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.orders ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.kots ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.order_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.invoice_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.invoice_items ENABLE ROW LEVEL SECURITY;
ALTER TABLE pos.payments ENABLE ROW LEVEL SECURITY;

CREATE POLICY pos_outlets_tenant_isolation ON pos.outlets
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_menu_categories_tenant_isolation ON pos.menu_categories
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_menu_items_tenant_isolation ON pos.menu_items
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_orders_tenant_isolation ON pos.orders
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_kots_tenant_isolation ON pos.kots
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_order_items_tenant_isolation ON pos.order_items
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_invoice_sequences_tenant_isolation ON pos.invoice_sequences
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_invoices_tenant_isolation ON pos.invoices
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_invoice_items_tenant_isolation ON pos.invoice_items
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());

CREATE POLICY pos_payments_tenant_isolation ON pos.payments
    FOR ALL USING (tenant_id = core.current_tenant_id()) WITH CHECK (tenant_id = core.current_tenant_id());
