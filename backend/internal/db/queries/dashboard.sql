-- name: GetCoreDashboardCounts :one
SELECT
    COUNT(*) FILTER (WHERE is_active = true)::bigint AS total_units,
    COUNT(*) FILTER (WHERE is_active = true AND occupancy_mode = 'owner')::bigint AS owner_units,
    COUNT(*) FILTER (WHERE is_active = true AND occupancy_mode = 'tenant')::bigint AS tenant_units,
    COUNT(*) FILTER (WHERE is_active = true AND occupancy_mode = 'vacant')::bigint AS vacant_units,
    (
        SELECT COUNT(*)::bigint
        FROM core.unit_memberships um
        WHERE um.tenant_id = $1 AND um.is_active = true
    ) AS active_memberships,
    (
        SELECT COUNT(*)::bigint
        FROM core.unit_invites ui
        WHERE ui.tenant_id = $1
          AND ui.is_active = true
          AND ui.used_count < ui.max_uses
          AND ui.expires_at > $2
    ) AS active_invites
FROM core.units
WHERE tenant_id = $1;

-- name: GetGateDashboardCounts :one
SELECT
    (SELECT COUNT(*)::bigint FROM gate.passes p1 WHERE p1.tenant_id = $1 AND p1.status = 'checked_in') AS currently_inside_count,
    (SELECT COUNT(*)::bigint FROM gate.passes p2 WHERE p2.tenant_id = $1 AND p2.status = 'pending') AS pending_approvals_count,
    (SELECT COUNT(*)::bigint FROM gate.gate_events e1 WHERE e1.tenant_id = $1 AND e1.event_type = 'checked_in' AND e1.created_at >= $2 AND e1.created_at < $3) AS today_checkins_count,
    (SELECT COUNT(*)::bigint FROM gate.gate_events e2 WHERE e2.tenant_id = $1 AND e2.event_type = 'checked_out' AND e2.created_at >= $2 AND e2.created_at < $3) AS today_checkouts_count,
    (SELECT COUNT(*)::bigint FROM gate.passes p3 WHERE p3.tenant_id = $1 AND p3.entry_mode = 'frequent_staff' AND p3.status IN ('approved', 'checked_in', 'checked_out') AND p3.valid_until > $4) AS active_frequent_staff_count;

-- name: GetPOSDashboardCounts :one
SELECT
    (SELECT COALESCE(SUM(inv1.total_paise), 0)::bigint FROM pos.invoices inv1 WHERE inv1.tenant_id = $1 AND inv1.issued_at >= $2 AND inv1.issued_at < $3) AS today_net_sales_paise,
    (SELECT COUNT(*)::bigint FROM pos.invoices inv2 WHERE inv2.tenant_id = $1 AND inv2.document_type = 'tax_invoice' AND inv2.issued_at >= $2 AND inv2.issued_at < $3) AS today_invoice_count,
    (SELECT COUNT(*)::bigint FROM pos.orders o1 WHERE o1.tenant_id = $1 AND o1.status IN ('open', 'in_kitchen', 'ready')) AS open_orders_count,
    (SELECT COUNT(*)::bigint FROM pos.kots k1 WHERE k1.tenant_id = $1 AND k1.status IN ('pending', 'preparing', 'ready')) AS active_kots_count,
    (SELECT COUNT(*)::bigint FROM pos.tables t1 WHERE t1.tenant_id = $1 AND t1.is_active = true AND EXISTS (
        SELECT 1 FROM pos.orders o2
        WHERE o2.tenant_id = t1.tenant_id
          AND o2.table_id = t1.table_id
          AND o2.status IN ('open', 'in_kitchen', 'ready')
    )) AS occupied_tables_count,
    (SELECT COUNT(*)::bigint FROM pos.tables t2 WHERE t2.tenant_id = $1 AND t2.is_active = true) AS total_tables_count;

-- name: GetPOSDashboardPaymentsByMethod :many
SELECT p.payment_method,
       COALESCE(SUM(p.amount_paise), 0)::bigint AS amount_paise,
       COUNT(*)::bigint AS count
FROM pos.payments p
JOIN pos.invoices i ON i.invoice_id = p.invoice_id
WHERE p.tenant_id = $1
  AND p.status = 'captured'
  AND i.issued_at >= $2
  AND i.issued_at < $3
GROUP BY p.payment_method
ORDER BY amount_paise DESC, p.payment_method ASC;
