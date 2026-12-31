-- name: CreateSite :one
INSERT INTO gate.sites (tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, metadata)
VALUES (
    $1, $2, $3, $4, COALESCE(NULLIF($5::text, ''), 'Asia/Kolkata'),
    sqlc.narg(latitude)::double precision, sqlc.narg(longitude)::double precision,
    COALESCE(NULLIF(sqlc.arg(geofence_radius_m)::int, 0), 200), COALESCE($6, '{}'::jsonb)
)
RETURNING site_id, tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, is_active, metadata, created_at, updated_at;

-- name: UpdateSite :one
UPDATE gate.sites
SET name              = COALESCE(NULLIF(sqlc.arg(name)::text, ''), name),
    address           = COALESCE(sqlc.narg(address)::text, address),
    timezone          = COALESCE(NULLIF(sqlc.arg(timezone)::text, ''), timezone),
    latitude          = CASE WHEN sqlc.arg(set_coordinates)::boolean THEN sqlc.narg(latitude)::double precision ELSE latitude END,
    longitude         = CASE WHEN sqlc.arg(set_coordinates)::boolean THEN sqlc.narg(longitude)::double precision ELSE longitude END,
    geofence_radius_m = COALESCE(NULLIF(sqlc.arg(geofence_radius_m)::int, 0), geofence_radius_m),
    is_active         = COALESCE(sqlc.narg(is_active)::boolean, is_active)
WHERE tenant_id = $1 AND site_id = $2
RETURNING site_id, tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, is_active, metadata, created_at, updated_at;

-- name: GetSite :one
SELECT site_id, tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, is_active, metadata, created_at, updated_at
FROM gate.sites
WHERE tenant_id = $1 AND site_id = $2;

-- name: ListSites :many
SELECT site_id, tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, is_active, metadata, created_at, updated_at
FROM gate.sites
WHERE tenant_id = $1
ORDER BY created_at ASC;

-- name: CreateGate :one
INSERT INTO gate.gates (
    tenant_id, site_id, name, code, gate_type, qr_mode, static_qr_token, qr_secret, static_requires_pin, metadata
) VALUES (
    $1, $2, $3, $4, COALESCE(NULLIF($5::text, ''), 'mixed'),
    COALESCE(NULLIF($6::text, ''), 'both'), $7, $8, $9, COALESCE($10, '{}'::jsonb)
)
RETURNING gate_id, tenant_id, site_id, name, code, gate_type, is_active, metadata, created_at, updated_at,
          qr_mode, static_qr_token, qr_secret, static_requires_pin;

-- name: GetGate :one
SELECT gate_id, tenant_id, site_id, name, code, gate_type, is_active, metadata, created_at, updated_at,
       qr_mode, static_qr_token, qr_secret, static_requires_pin
FROM gate.gates
WHERE tenant_id = $1 AND gate_id = $2;

-- name: GetGateByIDPublic :one
SELECT g.gate_id, g.tenant_id, g.site_id, g.name, g.code, g.gate_type, g.is_active, g.metadata, g.created_at, g.updated_at,
       g.qr_mode, g.static_qr_token, g.qr_secret, g.static_requires_pin,
       s.name AS site_name, s.timezone AS site_timezone, s.latitude AS site_latitude, s.longitude AS site_longitude, s.geofence_radius_m,
       t.name AS tenant_name
FROM gate.gates g
JOIN gate.sites s ON s.site_id = g.site_id
JOIN core.tenants t ON t.tenant_id = g.tenant_id
WHERE g.gate_id = $1 AND g.is_active = true AND s.is_active = true AND t.is_active = true;

-- name: GetGateByStaticTokenPublic :one
SELECT g.gate_id, g.tenant_id, g.site_id, g.name, g.code, g.gate_type, g.is_active, g.metadata, g.created_at, g.updated_at,
       g.qr_mode, g.static_qr_token, g.qr_secret, g.static_requires_pin,
       s.name AS site_name, s.timezone AS site_timezone, s.latitude AS site_latitude, s.longitude AS site_longitude, s.geofence_radius_m,
       t.name AS tenant_name
FROM gate.gates g
JOIN gate.sites s ON s.site_id = g.site_id
JOIN core.tenants t ON t.tenant_id = g.tenant_id
WHERE g.static_qr_token = $1 AND g.is_active = true AND s.is_active = true AND t.is_active = true;

-- name: ListGatesBySite :many
SELECT gate_id, tenant_id, site_id, name, code, gate_type, is_active, metadata, created_at, updated_at,
       qr_mode, static_qr_token, qr_secret, static_requires_pin
FROM gate.gates
WHERE tenant_id = $1 AND site_id = $2
ORDER BY created_at ASC;

-- name: CreateDestination :one
INSERT INTO gate.destinations (tenant_id, site_id, unit_id, name, code, destination_type, host_user_id, metadata)
VALUES ($1, $2, $3, $4, $5, COALESCE(NULLIF($6::text, ''), 'unit'), $7, COALESCE($8, '{}'::jsonb))
RETURNING destination_id, tenant_id, site_id, unit_id, name, code, destination_type, host_user_id, is_active, metadata, created_at, updated_at;

-- name: GetDestination :one
SELECT destination_id, tenant_id, site_id, unit_id, name, code, destination_type, host_user_id, is_active, metadata, created_at, updated_at
FROM gate.destinations
WHERE tenant_id = $1 AND destination_id = $2;

-- name: ListDestinationsBySite :many
SELECT destination_id, tenant_id, site_id, unit_id, name, code, destination_type, host_user_id, is_active, metadata, created_at, updated_at
FROM gate.destinations
WHERE tenant_id = $1 AND site_id = $2
ORDER BY code ASC;

-- name: CreatePass :one
INSERT INTO gate.passes (
    tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
    visitor_user_id, host_user_id, visitor_name, visitor_mobile,
    pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
    valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
    approved_by, approved_at, metadata, created_by, visitor_photo_path
) VALUES (
    $1, $2, $3, $4, $5, $6,
    $7, $8, $9, $10,
    $11, $12, COALESCE(NULLIF($13::text, ''), 'gate_qr_request'), $14, $15, $16,
    $17, $18, $19, $20, $21, COALESCE($22, '{}'::jsonb),
    $23, $24, COALESCE($25, '{}'::jsonb), $26, $27
)
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: GetPassByID :one
SELECT pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
       visitor_user_id, host_user_id, visitor_name, visitor_mobile,
       pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
       valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
       approved_by, approved_at, checked_in_at, checked_out_at,
       checkout_reason, last_location_at, outside_geofence_strikes,
       metadata, created_by, created_at, updated_at, visitor_photo_path
FROM gate.passes
WHERE tenant_id = $1 AND pass_id = $2;

-- name: GetPassByIDPublic :one
SELECT pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
       visitor_user_id, host_user_id, visitor_name, visitor_mobile,
       pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
       valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
       approved_by, approved_at, checked_in_at, checked_out_at,
       checkout_reason, last_location_at, outside_geofence_strikes,
       metadata, created_by, created_at, updated_at, visitor_photo_path
FROM gate.passes
WHERE pass_id = $1;

-- name: GetPassByCode :one
SELECT pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
       visitor_user_id, host_user_id, visitor_name, visitor_mobile,
       pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
       valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
       approved_by, approved_at, checked_in_at, checked_out_at,
       checkout_reason, last_location_at, outside_geofence_strikes,
       metadata, created_by, created_at, updated_at, visitor_photo_path
FROM gate.passes
WHERE tenant_id = $1 AND pass_code = $2;

-- name: GetPassBySiteCode :one
SELECT pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
       visitor_user_id, host_user_id, visitor_name, visitor_mobile,
       pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
       valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
       approved_by, approved_at, checked_in_at, checked_out_at,
       checkout_reason, last_location_at, outside_geofence_strikes,
       metadata, created_by, created_at, updated_at, visitor_photo_path
FROM gate.passes
WHERE tenant_id = $1 AND site_id = $2 AND pass_code = $3;

-- name: GetPublicPassByID :one
SELECT p.pass_id, p.pass_code, p.pass_type, p.status, p.visitor_name,
       p.purpose, p.vehicle_number, p.valid_from, p.valid_until,
       p.checked_in_at, p.checked_out_at,
       s.name AS site_name,
       COALESCE(d.name, u.unit_code, '') AS destination_name,
       t.name AS tenant_name
FROM gate.passes p
JOIN gate.sites s ON s.site_id = p.site_id
JOIN core.tenants t ON t.tenant_id = p.tenant_id
LEFT JOIN gate.destinations d ON d.destination_id = p.destination_id
LEFT JOIN core.units u ON u.unit_id = p.unit_id
WHERE p.pass_id = $1;

-- name: ListPasses :many
SELECT p.pass_id, p.tenant_id, p.site_id, p.destination_id, p.unit_id, p.gate_id, p.poll_token,
       p.visitor_user_id, p.host_user_id, p.visitor_name, p.visitor_mobile,
       p.pass_code, p.pass_type, p.entry_mode, p.status, p.purpose, p.vehicle_number,
       p.valid_from, p.valid_until, p.max_uses, p.used_count, p.approval_expires_at, p.schedule,
       p.approved_by, p.approved_at, p.checked_in_at, p.checked_out_at,
       p.checkout_reason, p.last_location_at, p.outside_geofence_strikes,
       p.metadata, p.created_by, p.created_at, p.updated_at, p.visitor_photo_path
FROM gate.passes p
WHERE p.tenant_id = $1
  AND (sqlc.narg(site_id)::uuid IS NULL OR p.site_id = sqlc.narg(site_id)::uuid)
  AND (sqlc.narg(status)::text IS NULL OR p.status = sqlc.narg(status)::text)
  AND (sqlc.narg(entry_mode)::text IS NULL OR p.entry_mode = sqlc.narg(entry_mode)::text)
  AND (sqlc.narg(unit_id)::uuid IS NULL OR p.unit_id = sqlc.narg(unit_id)::uuid OR EXISTS (
      SELECT 1 FROM gate.pass_units pu WHERE pu.pass_id = p.pass_id AND pu.unit_id = sqlc.narg(unit_id)::uuid
  ))
ORDER BY p.created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdatePassDecision :one
UPDATE gate.passes
SET status      = $3,
    approved_by = $4,
    approved_at = $5
WHERE tenant_id = $1 AND pass_id = $2
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: AtomicDecidePass :one
UPDATE gate.passes
SET status      = $3,
    approved_by = $4,
    approved_at = $5
WHERE tenant_id = $1
  AND pass_id = $2
  AND status IN ('pending', 'timed_out')
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: MarkPassTimedOut :one
UPDATE gate.passes
SET status = 'timed_out'
WHERE pass_id = $1
  AND status = 'pending'
  AND approval_expires_at IS NOT NULL
  AND approval_expires_at < $2
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: UpdatePassCheckIn :one
UPDATE gate.passes
SET status                   = 'checked_in',
    checked_in_at            = $3,
    used_count               = used_count + 1,
    outside_geofence_strikes = 0
WHERE tenant_id = $1 AND pass_id = $2
  AND (max_uses IS NULL OR used_count < max_uses)
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: UpdatePassCheckOut :one
UPDATE gate.passes
SET status          = 'checked_out',
    checked_out_at  = $3,
    checkout_reason = COALESCE(NULLIF($4::text, ''), 'guard_manual')
WHERE tenant_id = $1 AND pass_id = $2
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: UpdatePassVisitorPhoto :one
UPDATE gate.passes
SET visitor_photo_path = $3
WHERE tenant_id = $1 AND pass_id = $2
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: UpsertPassUnit :one
INSERT INTO gate.pass_units (pass_id, unit_id, tenant_id, notify_on_entry)
VALUES ($1, $2, $3, $4)
ON CONFLICT (pass_id, unit_id)
DO UPDATE SET notify_on_entry = EXCLUDED.notify_on_entry
RETURNING pass_id, unit_id, tenant_id, notify_on_entry, created_at;

-- name: DeletePassUnitsNotIn :exec
DELETE FROM gate.pass_units
WHERE tenant_id = $1 AND pass_id = $2 AND NOT (unit_id = ANY(sqlc.arg(unit_ids)::uuid[]));

-- name: DeleteAllPassUnits :exec
DELETE FROM gate.pass_units
WHERE tenant_id = $1 AND pass_id = $2;

-- name: ListPassUnits :many
SELECT pu.pass_id, pu.unit_id, pu.tenant_id, pu.notify_on_entry, pu.created_at,
       u.block_tower, u.floor, u.unit_code, u.name AS unit_name, u.occupancy_mode
FROM gate.pass_units pu
JOIN core.units u ON u.unit_id = pu.unit_id
WHERE pu.tenant_id = $1 AND pu.pass_id = $2
ORDER BY u.block_tower ASC, u.unit_code ASC;

-- name: InsertGateEvent :one
INSERT INTO gate.gate_events (
    tenant_id, site_id, gate_id, pass_id, destination_id,
    visitor_user_id, guard_user_id, visitor_name, visitor_mobile,
    event_type, notes, metadata, occurred_at, visitor_photo_path
) VALUES (
    $1, $2, $3, $4, $5,
    $6, $7, $8, $9,
    $10, $11, COALESCE($12, '{}'::jsonb), COALESCE($13, now()), $14
)
RETURNING event_id, tenant_id, site_id, gate_id, pass_id, destination_id,
          visitor_user_id, guard_user_id, visitor_name, visitor_mobile,
          event_type, notes, metadata, occurred_at, created_at, visitor_photo_path;

-- name: ListGateEvents :many
SELECT event_id, tenant_id, site_id, gate_id, pass_id, destination_id,
       visitor_user_id, guard_user_id, visitor_name, visitor_mobile,
       event_type, notes, metadata, occurred_at, created_at, visitor_photo_path
FROM gate.gate_events
WHERE tenant_id = $1
  AND (sqlc.narg(site_id)::uuid IS NULL OR site_id = sqlc.narg(site_id)::uuid)
  AND (sqlc.narg(pass_id)::uuid IS NULL OR pass_id = sqlc.narg(pass_id)::uuid)
ORDER BY occurred_at DESC
LIMIT $2 OFFSET $3;

-- name: ListGateEventsBySiteSince :many
SELECT event_id, tenant_id, site_id, gate_id, pass_id, destination_id,
       visitor_user_id, guard_user_id, visitor_name, visitor_mobile,
       event_type, notes, metadata, occurred_at, created_at, visitor_photo_path
FROM gate.gate_events
WHERE tenant_id = $1 AND site_id = $2 AND occurred_at >= $3
ORDER BY occurred_at DESC;

-- name: ListPassesBySiteWithUnitCode :many
SELECT p.pass_id, p.tenant_id, p.site_id, p.destination_id, p.unit_id, p.gate_id, p.poll_token,
       p.visitor_user_id, p.host_user_id, p.visitor_name, p.visitor_mobile,
       p.pass_code, p.pass_type, p.entry_mode, p.status, p.purpose, p.vehicle_number,
       p.valid_from, p.valid_until, p.max_uses, p.used_count, p.approval_expires_at, p.schedule,
       p.approved_by, p.approved_at, p.checked_in_at, p.checked_out_at,
       p.checkout_reason, p.last_location_at, p.outside_geofence_strikes,
       p.metadata, p.created_by, p.created_at, p.updated_at, p.visitor_photo_path,
       COALESCE(u.unit_code, d.code, '') AS unit_code
FROM gate.passes p
LEFT JOIN core.units u ON u.unit_id = p.unit_id
LEFT JOIN gate.destinations d ON d.destination_id = p.destination_id
WHERE p.tenant_id = $1 AND p.site_id = $2 AND p.status IN ('checked_in', 'pending', 'timed_out')
ORDER BY p.checked_in_at ASC NULLS LAST, p.created_at DESC;

-- ============================================================================
-- Geofence Auto-Checkout & Midnight Auto-Checkout
-- ============================================================================

-- name: UpdatePassGeofencePing :one
UPDATE gate.passes
SET last_location_at         = $2,
    outside_geofence_strikes = $3
WHERE pass_id = $1 AND status = 'checked_in'
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: AutoCheckOutPassGeofence :one
UPDATE gate.passes
SET status                   = 'checked_out',
    checked_out_at           = $2,
    checkout_reason          = 'auto_geofence',
    last_location_at         = $2,
    outside_geofence_strikes = $3
WHERE pass_id = $1 AND status = 'checked_in'
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- name: ListCheckedInPassesWithSiteTZ :many
SELECT p.pass_id, p.tenant_id, p.site_id, p.destination_id, p.unit_id, p.gate_id, p.poll_token,
       p.visitor_user_id, p.host_user_id, p.visitor_name, p.visitor_mobile,
       p.pass_code, p.pass_type, p.entry_mode, p.status, p.purpose, p.vehicle_number,
       p.valid_from, p.valid_until, p.max_uses, p.used_count, p.approval_expires_at, p.schedule,
       p.approved_by, p.approved_at, p.checked_in_at, p.checked_out_at,
       p.checkout_reason, p.last_location_at, p.outside_geofence_strikes,
       p.metadata, p.created_by, p.created_at, p.updated_at, p.visitor_photo_path,
       s.timezone AS site_timezone
FROM gate.passes p
JOIN gate.sites s ON s.site_id = p.site_id
WHERE p.status = 'checked_in'
  AND p.checked_in_at IS NOT NULL;

-- name: AutoCheckOutPassMidnight :one
UPDATE gate.passes
SET status          = 'checked_out',
    checked_out_at  = $2,
    checkout_reason = 'auto_midnight'
WHERE pass_id = $1 AND status = 'checked_in'
RETURNING pass_id, tenant_id, site_id, destination_id, unit_id, gate_id, poll_token,
          visitor_user_id, host_user_id, visitor_name, visitor_mobile,
          pass_code, pass_type, entry_mode, status, purpose, vehicle_number,
          valid_from, valid_until, max_uses, used_count, approval_expires_at, schedule,
          approved_by, approved_at, checked_in_at, checked_out_at,
          checkout_reason, last_location_at, outside_geofence_strikes,
          metadata, created_by, created_at, updated_at, visitor_photo_path;

-- ============================================================================
-- Admin Visitor Data Export Requests (gate.data_export_requests)
-- ============================================================================

-- name: CreateDataExportRequest :one
INSERT INTO gate.data_export_requests (
    tenant_id, requested_by_user_id, from_date, to_date, unit_id, reason
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING request_id, tenant_id, requested_by_user_id, from_date, to_date, unit_id, reason,
          status, reviewed_by_user_id, reviewed_at, review_notes, created_at, updated_at;

-- name: ListDataExportRequestsByTenant :many
SELECT r.request_id, r.tenant_id, r.requested_by_user_id, r.from_date, r.to_date, r.unit_id, r.reason,
       r.status, r.reviewed_by_user_id, r.reviewed_at, r.review_notes, r.created_at, r.updated_at,
       t.name AS tenant_name,
       u.user_name AS requested_by_name,
       COALESCE(un.unit_code, '') AS unit_code
FROM gate.data_export_requests r
JOIN core.tenants t ON t.tenant_id = r.tenant_id
JOIN core.users u ON u.user_id = r.requested_by_user_id
LEFT JOIN core.units un ON un.unit_id = r.unit_id
WHERE r.tenant_id = $1
ORDER BY r.created_at DESC
LIMIT $2 OFFSET $3;

-- name: ListAllDataExportRequests :many
SELECT r.request_id, r.tenant_id, r.requested_by_user_id, r.from_date, r.to_date, r.unit_id, r.reason,
       r.status, r.reviewed_by_user_id, r.reviewed_at, r.review_notes, r.created_at, r.updated_at,
       t.name AS tenant_name,
       u.user_name AS requested_by_name,
       COALESCE(un.unit_code, '') AS unit_code
FROM gate.data_export_requests r
JOIN core.tenants t ON t.tenant_id = r.tenant_id
JOIN core.users u ON u.user_id = r.requested_by_user_id
LEFT JOIN core.units un ON un.unit_id = r.unit_id
WHERE (sqlc.narg(status)::text IS NULL OR r.status = sqlc.narg(status)::text)
ORDER BY r.created_at DESC
LIMIT $1 OFFSET $2;

-- name: GetDataExportRequestByID :one
SELECT r.request_id, r.tenant_id, r.requested_by_user_id, r.from_date, r.to_date, r.unit_id, r.reason,
       r.status, r.reviewed_by_user_id, r.reviewed_at, r.review_notes, r.created_at, r.updated_at,
       t.name AS tenant_name,
       t.timezone AS tenant_timezone,
       u.user_name AS requested_by_name,
       COALESCE(un.unit_code, '') AS unit_code
FROM gate.data_export_requests r
JOIN core.tenants t ON t.tenant_id = r.tenant_id
JOIN core.users u ON u.user_id = r.requested_by_user_id
LEFT JOIN core.units un ON un.unit_id = r.unit_id
WHERE r.request_id = $1;

-- name: DecideDataExportRequest :one
UPDATE gate.data_export_requests
SET status              = $2,
    reviewed_by_user_id = $3,
    reviewed_at         = $4,
    review_notes        = $5
WHERE request_id = $1 AND status = 'pending'
RETURNING request_id, tenant_id, requested_by_user_id, from_date, to_date, unit_id, reason,
          status, reviewed_by_user_id, reviewed_at, review_notes, created_at, updated_at;

-- name: MarkDataExportRequestFulfilled :one
UPDATE gate.data_export_requests
SET status              = 'fulfilled',
    reviewed_by_user_id = COALESCE(reviewed_by_user_id, $2),
    reviewed_at         = COALESCE(reviewed_at, $3)
WHERE request_id = $1 AND status IN ('pending', 'approved', 'fulfilled')
RETURNING request_id, tenant_id, requested_by_user_id, from_date, to_date, unit_id, reason,
          status, reviewed_by_user_id, reviewed_at, review_notes, created_at, updated_at;

-- name: ListPassesForExport :many
SELECT p.pass_id, p.tenant_id, p.site_id, p.destination_id, p.unit_id, p.gate_id, p.poll_token,
       p.visitor_user_id, p.host_user_id, p.visitor_name, p.visitor_mobile,
       p.pass_code, p.pass_type, p.entry_mode, p.status, p.purpose, p.vehicle_number,
       p.valid_from, p.valid_until, p.max_uses, p.used_count, p.approval_expires_at, p.schedule,
       p.approved_by, p.approved_at, p.checked_in_at, p.checked_out_at,
       p.checkout_reason, p.last_location_at, p.outside_geofence_strikes,
       p.metadata, p.created_by, p.created_at, p.updated_at,
       COALESCE(u.unit_code, d.code, '') AS unit_code,
       s.name AS site_name
FROM gate.passes p
JOIN gate.sites s ON s.site_id = p.site_id
LEFT JOIN core.units u ON u.unit_id = p.unit_id
LEFT JOIN gate.destinations d ON d.destination_id = p.destination_id
WHERE p.tenant_id = $1
  AND p.created_at >= $2
  AND p.created_at < $3
  AND (sqlc.narg(unit_id)::uuid IS NULL OR p.unit_id = sqlc.narg(unit_id)::uuid OR EXISTS (
      SELECT 1 FROM gate.pass_units pu WHERE pu.pass_id = p.pass_id AND pu.unit_id = sqlc.narg(unit_id)::uuid
  ))
ORDER BY p.created_at ASC;
