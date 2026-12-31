-- name: CreateOutlet :one
INSERT INTO pos.outlets (tenant_id, name, code, gstin, state_code, address, phone, invoice_prefix, settings)
VALUES ($1, $2, $3, $4, COALESCE(NULLIF($5::text, ''), '27'), $6, $7, COALESCE(NULLIF($8::text, ''), 'INV'), COALESCE($9, '{}'::jsonb))
RETURNING outlet_id, tenant_id, name, code, gstin, state_code, address, phone, invoice_prefix, is_active, settings, created_at, updated_at;

-- name: GetOutlet :one
SELECT outlet_id, tenant_id, name, code, gstin, state_code, address, phone, invoice_prefix, is_active, settings, created_at, updated_at
FROM pos.outlets
WHERE tenant_id = $1 AND outlet_id = $2;

-- name: ListOutlets :many
SELECT outlet_id, tenant_id, name, code, gstin, state_code, address, phone, invoice_prefix, is_active, settings, created_at, updated_at
FROM pos.outlets
WHERE tenant_id = $1
ORDER BY created_at ASC;

-- name: CreateMenuCategory :one
INSERT INTO pos.menu_categories (tenant_id, outlet_id, name, sort_order)
VALUES ($1, $2, $3, $4)
RETURNING category_id, tenant_id, outlet_id, name, sort_order, is_active, created_at, updated_at;

-- name: ListMenuCategories :many
SELECT category_id, tenant_id, outlet_id, name, sort_order, is_active, created_at, updated_at
FROM pos.menu_categories
WHERE tenant_id = $1 AND outlet_id = $2
ORDER BY sort_order ASC, name ASC;

-- name: CreateMenuItem :one
INSERT INTO pos.menu_items (
    tenant_id, outlet_id, category_id, sku, name, description,
    price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
    variants, modifier_groups, metadata
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, COALESCE(NULLIF($9::text, ''), '996331'), $10, $11,
    COALESCE($12, '[]'::jsonb), COALESCE($13, '[]'::jsonb), COALESCE($14, '{}'::jsonb)
)
RETURNING item_id, tenant_id, outlet_id, category_id, sku, name, description,
          price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
          variants, modifier_groups, metadata, created_at, updated_at;

-- name: GetMenuItem :one
SELECT item_id, tenant_id, outlet_id, category_id, sku, name, description,
       price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
       variants, modifier_groups, metadata, created_at, updated_at
FROM pos.menu_items
WHERE tenant_id = $1 AND item_id = $2;

-- name: UpdateMenuItem :one
UPDATE pos.menu_items
SET category_id     = COALESCE(sqlc.narg(category_id)::uuid, category_id),
    name            = COALESCE(NULLIF(sqlc.narg(name)::text, ''), name),
    description     = COALESCE(sqlc.narg(description)::text, description),
    price_paise     = COALESCE(sqlc.narg(price_paise)::bigint, price_paise),
    tax_rate_bps    = COALESCE(sqlc.narg(tax_rate_bps)::int, tax_rate_bps),
    hsn_sac_code    = COALESCE(NULLIF(sqlc.narg(hsn_sac_code)::text, ''), hsn_sac_code),
    is_veg          = COALESCE(sqlc.narg(is_veg)::boolean, is_veg),
    is_available    = COALESCE(sqlc.narg(is_available)::boolean, is_available),
    variants        = COALESCE(sqlc.narg(variants)::jsonb, variants),
    modifier_groups = COALESCE(sqlc.narg(modifier_groups)::jsonb, modifier_groups),
    metadata        = COALESCE(sqlc.narg(metadata)::jsonb, metadata)
WHERE tenant_id = $1 AND item_id = $2
RETURNING item_id, tenant_id, outlet_id, category_id, sku, name, description,
          price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
          variants, modifier_groups, metadata, created_at, updated_at;

-- name: ListMenuItems :many
SELECT item_id, tenant_id, outlet_id, category_id, sku, name, description,
       price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
       variants, modifier_groups, metadata, created_at, updated_at
FROM pos.menu_items
WHERE tenant_id = $1 AND outlet_id = $2
ORDER BY name ASC;

-- name: GetMenuItemsByIDs :many
SELECT item_id, tenant_id, outlet_id, category_id, sku, name, description,
       price_paise, tax_rate_bps, hsn_sac_code, is_veg, is_available,
       variants, modifier_groups, metadata, created_at, updated_at
FROM pos.menu_items
WHERE tenant_id = $1 AND outlet_id = $2 AND item_id = ANY(sqlc.arg(item_ids)::uuid[]);

-- name: CreateTable :one
INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order)
VALUES ($1, $2, COALESCE(NULLIF($3::text, ''), 'Main Hall'), $4, $5, $6)
RETURNING table_id, tenant_id, outlet_id, floor_section, table_code, capacity, sort_order, is_active, created_at, updated_at;

-- name: GetTable :one
SELECT table_id, tenant_id, outlet_id, floor_section, table_code, capacity, sort_order, is_active, created_at, updated_at
FROM pos.tables
WHERE tenant_id = $1 AND table_id = $2;

-- name: UpdateTable :one
UPDATE pos.tables
SET floor_section = COALESCE(NULLIF(sqlc.narg(floor_section)::text, ''), floor_section),
    table_code    = COALESCE(NULLIF(sqlc.narg(table_code)::text, ''), table_code),
    capacity      = COALESCE(sqlc.narg(capacity)::int, capacity),
    sort_order    = COALESCE(sqlc.narg(sort_order)::int, sort_order),
    is_active     = COALESCE(sqlc.narg(is_active)::boolean, is_active)
WHERE tenant_id = $1 AND table_id = $2
RETURNING table_id, tenant_id, outlet_id, floor_section, table_code, capacity, sort_order, is_active, created_at, updated_at;

-- name: SoftDisableTable :one
UPDATE pos.tables
SET is_active = false
WHERE tenant_id = $1 AND table_id = $2
RETURNING table_id, tenant_id, outlet_id, floor_section, table_code, capacity, sort_order, is_active, created_at, updated_at;

-- name: ListTablesWithActiveOrders :many
SELECT t.table_id, t.tenant_id, t.outlet_id, t.floor_section, t.table_code, t.capacity, t.sort_order, t.is_active, t.created_at, t.updated_at,
       (ao.order_id IS NOT NULL)::boolean AS has_active_order,
       COALESCE(ao.order_id::text, '')::text AS active_order_id,
       COALESCE(ao.order_number, '')::text AS active_order_number,
       COALESCE(ao.status, '')::text AS active_order_status,
       COALESCE(ao.total_paise, 0)::bigint AS running_total_paise,
       COALESCE(ao.created_at, '1970-01-01T00:00:00Z'::timestamptz)::timestamptz AS occupied_since
FROM pos.tables t
LEFT JOIN LATERAL (
    SELECT o.order_id, o.order_number, o.status, o.total_paise, o.created_at
    FROM pos.orders o
    WHERE o.tenant_id = t.tenant_id
      AND o.table_id = t.table_id
      AND o.status IN ('open', 'in_kitchen', 'ready')
    ORDER BY o.created_at DESC
    LIMIT 1
) ao ON true
WHERE t.tenant_id = $1 AND t.outlet_id = $2
ORDER BY t.floor_section ASC, t.sort_order ASC, t.table_code ASC;

-- name: CreateOrder :one
INSERT INTO pos.orders (
    tenant_id, outlet_id, order_number, order_type, table_id, table_label,
    customer_user_id, customer_name, customer_mobile, status,
    subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10,
    $11, $12, $13, $14, $15, $16
)
RETURNING order_id, tenant_id, outlet_id, order_number, order_type, table_id, table_label,
          customer_user_id, customer_name, customer_mobile, status,
          subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by, created_at, updated_at;

-- name: GetOrder :one
SELECT order_id, tenant_id, outlet_id, order_number, order_type, table_id, table_label,
       customer_user_id, customer_name, customer_mobile, status,
       subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by, created_at, updated_at
FROM pos.orders
WHERE tenant_id = $1 AND order_id = $2;

-- name: GetActiveOrderByTable :one
SELECT order_id, tenant_id, outlet_id, order_number, order_type, table_id, table_label,
       customer_user_id, customer_name, customer_mobile, status,
       subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by, created_at, updated_at
FROM pos.orders
WHERE tenant_id = $1 AND table_id = $2 AND status IN ('open', 'in_kitchen', 'ready')
ORDER BY created_at DESC
LIMIT 1;

-- name: ListOrders :many
SELECT order_id, tenant_id, outlet_id, order_number, order_type, table_id, table_label,
       customer_user_id, customer_name, customer_mobile, status,
       subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by, created_at, updated_at
FROM pos.orders
WHERE tenant_id = $1
  AND (sqlc.narg(outlet_id)::uuid IS NULL OR outlet_id = sqlc.narg(outlet_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR status = sqlc.narg(status)::text)
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateOrderTotalsAndStatus :one
UPDATE pos.orders
SET status         = $3,
    subtotal_paise = $4,
    discount_paise = $5,
    tax_paise      = $6,
    total_paise    = $7
WHERE tenant_id = $1 AND order_id = $2
RETURNING order_id, tenant_id, outlet_id, order_number, order_type, table_id, table_label,
          customer_user_id, customer_name, customer_mobile, status,
          subtotal_paise, discount_paise, tax_paise, total_paise, notes, created_by, created_at, updated_at;

-- name: CreateKOT :one
INSERT INTO pos.kots (tenant_id, outlet_id, order_id, kot_number, status, items, notes, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING kot_id, tenant_id, outlet_id, order_id, kot_number, status, items, notes, created_by, created_at, updated_at;

-- name: ListKOTsByOrder :many
SELECT kot_id, tenant_id, outlet_id, order_id, kot_number, status, items, notes, created_by, created_at, updated_at
FROM pos.kots
WHERE tenant_id = $1 AND order_id = $2
ORDER BY created_at ASC;

-- name: ListActiveKOTsByOutlet :many
SELECT k.kot_id, k.tenant_id, k.outlet_id, k.order_id, k.kot_number, k.status, k.items, k.notes,
       k.created_by, k.created_at, k.updated_at,
       o.order_number, o.order_type, o.table_label, o.table_id
FROM pos.kots k
JOIN pos.orders o ON o.order_id = k.order_id
WHERE k.tenant_id = $1 AND k.outlet_id = $2 AND k.status IN ('pending', 'preparing', 'ready')
ORDER BY k.created_at ASC;

-- name: GetKOTWithOrder :one
SELECT k.kot_id, k.tenant_id, k.outlet_id, k.order_id, k.kot_number, k.status, k.items, k.notes,
       k.created_by, k.created_at, k.updated_at,
       o.order_number, o.order_type, o.table_label, o.table_id
FROM pos.kots k
JOIN pos.orders o ON o.order_id = k.order_id
WHERE k.tenant_id = $1 AND k.kot_id = $2;

-- name: UpdateKOTStatus :one
UPDATE pos.kots
SET status = $3
WHERE tenant_id = $1 AND kot_id = $2
RETURNING kot_id, tenant_id, outlet_id, order_id, kot_number, status, items, notes, created_by, created_at, updated_at;

-- name: CreateOrderItem :one
INSERT INTO pos.order_items (
    tenant_id, order_id, kot_id, menu_item_id, item_name, hsn_sac_code,
    quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise,
    selected_variant, selected_modifiers, notes
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10, $11, $12,
    $13, COALESCE($14, '[]'::jsonb), $15
)
RETURNING order_item_id, tenant_id, order_id, kot_id, menu_item_id, item_name, hsn_sac_code,
          quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise,
          selected_variant, selected_modifiers, notes, created_at;

-- name: ListOrderItems :many
SELECT order_item_id, tenant_id, order_id, kot_id, menu_item_id, item_name, hsn_sac_code,
       quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise,
       selected_variant, selected_modifiers, notes, created_at
FROM pos.order_items
WHERE tenant_id = $1 AND order_id = $2
ORDER BY created_at ASC;

-- name: NextInvoiceSeq :one
SELECT pos.next_invoice_seq($1, $2) AS sequence_number;

-- name: CreateInvoice :one
INSERT INTO pos.invoices (
    tenant_id, outlet_id, order_id, document_type, parent_invoice_id,
    fy_code, sequence_number, invoice_number,
    customer_user_id, customer_name, customer_mobile, customer_gstin, seller_gstin, place_of_supply,
    subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
    is_finalized, issued_by, notes, metadata
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8,
    $9, $10, $11, $12, $13, $14,
    $15, $16, $17, $18, $19, $20, $21, $22,
    true, $23, $24, COALESCE($25, '{}'::jsonb)
)
RETURNING invoice_id, tenant_id, outlet_id, order_id, document_type, parent_invoice_id,
          fy_code, sequence_number, invoice_number,
          customer_user_id, customer_name, customer_mobile, customer_gstin, seller_gstin, place_of_supply,
          subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
          is_finalized, issued_by, issued_at, notes, metadata, created_at;

-- name: GetInvoice :one
SELECT invoice_id, tenant_id, outlet_id, order_id, document_type, parent_invoice_id,
       fy_code, sequence_number, invoice_number,
       customer_user_id, customer_name, customer_mobile, customer_gstin, seller_gstin, place_of_supply,
       subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
       is_finalized, issued_by, issued_at, notes, metadata, created_at
FROM pos.invoices
WHERE tenant_id = $1 AND invoice_id = $2;

-- name: ListInvoices :many
SELECT invoice_id, tenant_id, outlet_id, order_id, document_type, parent_invoice_id,
       fy_code, sequence_number, invoice_number,
       customer_user_id, customer_name, customer_mobile, customer_gstin, seller_gstin, place_of_supply,
       subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
       is_finalized, issued_by, issued_at, notes, metadata, created_at
FROM pos.invoices
WHERE tenant_id = $1
  AND (sqlc.narg(outlet_id)::uuid IS NULL OR outlet_id = sqlc.narg(outlet_id)::uuid)
  AND (sqlc.narg(document_type)::text IS NULL OR document_type = sqlc.narg(document_type)::text)
ORDER BY issued_at DESC
LIMIT $2 OFFSET $3;

-- name: SumCreditNotesForInvoice :one
SELECT COALESCE(SUM(ABS(total_paise)), 0)::bigint AS total_credited_paise
FROM pos.invoices
WHERE tenant_id = $1 AND parent_invoice_id = $2 AND document_type = 'credit_note';

-- name: CreateInvoiceItem :one
INSERT INTO pos.invoice_items (
    tenant_id, invoice_id, menu_item_id, item_name, hsn_sac_code,
    quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps,
    cgst_paise, sgst_paise, igst_paise, total_paise
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9, $10,
    $11, $12, $13, $14
)
RETURNING invoice_item_id, tenant_id, invoice_id, menu_item_id, item_name, hsn_sac_code,
          quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps,
          cgst_paise, sgst_paise, igst_paise, total_paise, created_at;

-- name: ListInvoiceItems :many
SELECT invoice_item_id, tenant_id, invoice_id, menu_item_id, item_name, hsn_sac_code,
       quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps,
       cgst_paise, sgst_paise, igst_paise, total_paise, created_at
FROM pos.invoice_items
WHERE tenant_id = $1 AND invoice_id = $2
ORDER BY created_at ASC;

-- name: CreatePayment :one
INSERT INTO pos.payments (
    tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by, metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, COALESCE($8, '{}'::jsonb)
)
RETURNING payment_id, tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by, paid_at, metadata, created_at;

-- name: ListPaymentsByInvoice :many
SELECT payment_id, tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by, paid_at, metadata, created_at
FROM pos.payments
WHERE tenant_id = $1 AND invoice_id = $2
ORDER BY paid_at ASC;

-- name: SumCapturedPaymentsForInvoice :one
SELECT COALESCE(SUM(amount_paise), 0)::bigint AS total_paid_paise
FROM pos.payments
WHERE tenant_id = $1 AND invoice_id = $2 AND status = 'captured';

-- name: ListInvoicesByOutletRange :many
SELECT invoice_id, tenant_id, outlet_id, order_id, document_type, parent_invoice_id,
       fy_code, sequence_number, invoice_number,
       customer_user_id, customer_name, customer_mobile, customer_gstin, seller_gstin, place_of_supply,
       subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
       is_finalized, issued_by, issued_at, notes, metadata, created_at
FROM pos.invoices
WHERE tenant_id = $1 AND outlet_id = $2
  AND issued_at >= $3 AND issued_at < $4
ORDER BY issued_at ASC, sequence_number ASC;

-- name: ListInvoiceItemsByOutletRange :many
SELECT ii.invoice_item_id, ii.tenant_id, ii.invoice_id, ii.menu_item_id, ii.item_name, ii.hsn_sac_code,
       ii.quantity, ii.unit_price_paise, ii.discount_paise, ii.taxable_paise, ii.tax_rate_bps,
       ii.cgst_paise, ii.sgst_paise, ii.igst_paise, ii.total_paise, ii.created_at,
       i.document_type
FROM pos.invoice_items ii
JOIN pos.invoices i ON i.invoice_id = ii.invoice_id
WHERE ii.tenant_id = $1 AND i.outlet_id = $2
  AND i.issued_at >= $3 AND i.issued_at < $4
ORDER BY ii.created_at ASC;

-- name: ListPaymentsByOutletRange :many
SELECT p.payment_id, p.tenant_id, p.invoice_id, p.payment_method, p.amount_paise, p.status,
       p.reference_number, p.collected_by, p.paid_at, p.metadata, p.created_at
FROM pos.payments p
JOIN pos.invoices i ON i.invoice_id = p.invoice_id
WHERE p.tenant_id = $1 AND i.outlet_id = $2
  AND i.issued_at >= $3 AND i.issued_at < $4
ORDER BY p.paid_at ASC;
