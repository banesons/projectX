-- name: GetUserByID :one
SELECT user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at
FROM core.users
WHERE user_id = $1;

-- name: GetUserByAuthUserID :one
SELECT user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at
FROM core.users
WHERE auth_user_id = $1;

-- name: GetUserByMobile :one
SELECT user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at
FROM core.users
WHERE user_mobile = $1;

-- name: GetUserByEmail :one
SELECT user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at
FROM core.users
WHERE lower(user_email) = lower(sqlc.arg(user_email)::text);

-- name: CreateUser :one
INSERT INTO core.users (
    auth_user_id, user_name, user_mobile, user_email, is_active, is_verified
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at;

-- name: UpgradeGuestUser :one
UPDATE core.users
SET auth_user_id = $2,
    user_name    = COALESCE(NULLIF(sqlc.arg(user_name)::text, ''), user_name),
    user_mobile  = COALESCE(sqlc.narg(user_mobile)::text, user_mobile),
    user_email   = COALESCE(sqlc.narg(user_email)::text, user_email),
    is_verified  = true
WHERE user_id = $1
  AND auth_user_id IS NULL
RETURNING user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at;

-- name: UpdateUserProfile :one
UPDATE core.users
SET user_name   = COALESCE(NULLIF(sqlc.arg(user_name)::text, ''), user_name),
    user_mobile = COALESCE(sqlc.narg(user_mobile)::text, user_mobile),
    user_email  = COALESCE(sqlc.narg(user_email)::text, user_email)
WHERE user_id = $1
RETURNING user_id, auth_user_id, user_name, user_mobile, user_email, is_active, is_verified, created_at, updated_at;

-- name: CreateTenant :one
INSERT INTO core.tenants (
    slug, name, legal_name, gstin, state_code, timezone, settings,
    address_line1, address_line2, city, state, pincode,
    latitude, longitude, geofence_radius_m
)
VALUES (
    $1, $2, $3, $4, $5,
    COALESCE(NULLIF($6::text, ''), 'Asia/Kolkata'),
    COALESCE($7, '{}'::jsonb),
    $8, $9, $10, $11, $12,
    $13, $14, COALESCE(NULLIF($15::int, 0), 200)
)
RETURNING tenant_id, slug, name, legal_name, gstin, state_code, timezone, is_active, settings, created_at, updated_at,
          address_line1, address_line2, city, state, pincode, latitude, longitude, geofence_radius_m;

-- name: GetTenantByID :one
SELECT tenant_id, slug, name, legal_name, gstin, state_code, timezone, is_active, settings, created_at, updated_at,
       address_line1, address_line2, city, state, pincode, latitude, longitude, geofence_radius_m
FROM core.tenants
WHERE tenant_id = $1;

-- name: ListUserTenants :many
SELECT t.tenant_id, t.slug, t.name, t.legal_name, t.gstin, t.state_code, t.timezone, t.is_active, t.settings,
       t.address_line1, t.address_line2, t.city, t.state, t.pincode, t.latitude, t.longitude, t.geofence_radius_m,
       t.created_at, t.updated_at,
       tm.role AS member_role
FROM core.tenants t
JOIN core.tenant_memberships tm ON tm.tenant_id = t.tenant_id
WHERE tm.user_id = $1
  AND tm.is_active = true
  AND t.is_active = true
ORDER BY t.created_at ASC;

-- name: UpsertTenantMembership :one
INSERT INTO core.tenant_memberships (tenant_id, user_id, role, is_active, metadata)
VALUES ($1, $2, $3, $4, COALESCE($5, '{}'::jsonb))
ON CONFLICT (tenant_id, user_id)
DO UPDATE SET role = EXCLUDED.role,
              is_active = EXCLUDED.is_active,
              metadata = EXCLUDED.metadata
RETURNING membership_id, tenant_id, user_id, role, is_active, metadata, created_at, updated_at;

-- name: GetTenantMembership :one
SELECT membership_id, tenant_id, user_id, role, is_active, metadata, created_at, updated_at
FROM core.tenant_memberships
WHERE tenant_id = $1 AND user_id = $2;

-- name: ListTenantMemberships :many
SELECT tm.membership_id, tm.tenant_id, tm.user_id, tm.role, tm.is_active, tm.metadata, tm.created_at, tm.updated_at,
       u.auth_user_id, u.user_name, u.user_mobile, u.user_email, u.is_active AS user_is_active, u.is_verified
FROM core.tenant_memberships tm
JOIN core.users u ON u.user_id = tm.user_id
WHERE tm.tenant_id = $1
ORDER BY tm.created_at ASC;

-- name: UpsertTenantModule :one
INSERT INTO core.tenant_modules (tenant_id, module_key, is_enabled, config)
VALUES ($1, $2, $3, COALESCE($4, '{}'::jsonb))
ON CONFLICT (tenant_id, module_key)
DO UPDATE SET is_enabled = EXCLUDED.is_enabled,
              config = EXCLUDED.config
RETURNING tenant_module_id, tenant_id, module_key, is_enabled, config, created_at, updated_at;

-- name: ListTenantModules :many
SELECT tenant_module_id, tenant_id, module_key, is_enabled, config, created_at, updated_at
FROM core.tenant_modules
WHERE tenant_id = $1
ORDER BY module_key ASC;

-- name: IsTenantModuleEnabled :one
SELECT EXISTS (
    SELECT 1
    FROM core.tenant_modules
    WHERE tenant_id = $1 AND module_key = $2 AND is_enabled = true
) AS enabled;

-- name: InsertAuditLog :one
INSERT INTO core.audit_logs (tenant_id, actor_user_id, module_key, action, entity_type, entity_id, payload, ip_address)
VALUES ($1, $2, $3, $4, $5, $6, COALESCE($7, '{}'::jsonb), $8)
RETURNING audit_id, tenant_id, actor_user_id, module_key, action, entity_type, entity_id, payload, ip_address, created_at;

-- name: ListAuditLogs :many
SELECT audit_id, tenant_id, actor_user_id, module_key, action, entity_type, entity_id, payload, ip_address, created_at
FROM core.audit_logs
WHERE tenant_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetIdempotencyKey :one
SELECT idempotency_id, tenant_id, actor_user_id, idempotency_key, method, path, request_hash, response_status, response_body, created_at, expires_at
FROM core.idempotency_keys
WHERE tenant_id = $1 AND method = $2 AND path = $3 AND idempotency_key = $4 AND expires_at > now();

-- name: UpsertIdempotencyKey :one
INSERT INTO core.idempotency_keys (tenant_id, actor_user_id, idempotency_key, method, path, request_hash, response_status, response_body)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (tenant_id, method, path, idempotency_key)
DO UPDATE SET response_status = EXCLUDED.response_status,
              response_body = EXCLUDED.response_body
RETURNING idempotency_id, tenant_id, actor_user_id, idempotency_key, method, path, request_hash, response_status, response_body, created_at, expires_at;

-- name: IsSuperAdmin :one
SELECT EXISTS (
    SELECT 1
    FROM core.platform_admins pa
    JOIN core.users u ON u.user_id = pa.user_id
    WHERE pa.user_id = $1
      AND pa.is_active = true
      AND u.is_active = true
) AS is_super_admin;

-- name: ListPlatformAdmins :many
SELECT pa.user_id, pa.is_active, pa.granted_by, pa.notes, pa.created_at, pa.updated_at,
       u.auth_user_id, u.user_name, u.user_mobile, u.user_email, u.is_active AS user_is_active, u.is_verified
FROM core.platform_admins pa
JOIN core.users u ON u.user_id = pa.user_id
ORDER BY pa.created_at ASC;

-- name: GrantPlatformAdmin :one
INSERT INTO core.platform_admins (user_id, is_active, granted_by, notes)
VALUES ($1, true, $2, $3)
ON CONFLICT (user_id)
DO UPDATE SET is_active = true,
              granted_by = EXCLUDED.granted_by,
              notes = COALESCE(EXCLUDED.notes, core.platform_admins.notes)
RETURNING user_id, is_active, granted_by, notes, created_at, updated_at;

-- name: RevokePlatformAdmin :one
UPDATE core.platform_admins
SET is_active = false
WHERE user_id = $1
RETURNING user_id, is_active, granted_by, notes, created_at, updated_at;

-- name: ListAllTenants :many
SELECT tenant_id, slug, name, legal_name, gstin, state_code, timezone, is_active, settings, created_at, updated_at,
       address_line1, address_line2, city, state, pincode, latitude, longitude, geofence_radius_m
FROM core.tenants
ORDER BY created_at ASC;

-- name: UpdateTenant :one
UPDATE core.tenants
SET name              = $2,
    legal_name        = $3,
    gstin             = $4,
    state_code        = $5,
    timezone          = $6,
    is_active         = $7,
    address_line1     = $8,
    address_line2     = $9,
    city              = $10,
    state             = $11,
    pincode           = $12,
    latitude          = $13,
    longitude         = $14,
    geofence_radius_m = $15
WHERE tenant_id = $1
RETURNING tenant_id, slug, name, legal_name, gstin, state_code, timezone, is_active, settings, created_at, updated_at,
          address_line1, address_line2, city, state, pincode, latitude, longitude, geofence_radius_m;

-- ============================================================================
-- Reusable Spatial Units (core.units)
-- ============================================================================

-- name: CreateUnit :one
INSERT INTO core.units (
    tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata
) VALUES (
    $1, COALESCE(NULLIF($2::text, ''), 'Main'), COALESCE(NULLIF($3::text, ''), 'G'), $4, $5,
    COALESCE(NULLIF($6::text, ''), 'flat'), COALESCE(NULLIF($7::text, ''), 'owner'), $8, COALESCE($9, '{}'::jsonb)
)
RETURNING unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at;

-- name: UpsertUnit :one
INSERT INTO core.units (
    tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata
) VALUES (
    $1, COALESCE(NULLIF($2::text, ''), 'Main'), COALESCE(NULLIF($3::text, ''), 'G'), $4, $5,
    COALESCE(NULLIF($6::text, ''), 'flat'), COALESCE(NULLIF($7::text, ''), 'owner'), $8, COALESCE($9, '{}'::jsonb)
)
ON CONFLICT (tenant_id, unit_code)
DO UPDATE SET block_tower    = EXCLUDED.block_tower,
              floor          = EXCLUDED.floor,
              name           = EXCLUDED.name,
              unit_type      = EXCLUDED.unit_type,
              occupancy_mode = EXCLUDED.occupancy_mode,
              is_active      = EXCLUDED.is_active,
              metadata       = EXCLUDED.metadata
RETURNING unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at;

-- name: GetUnitByID :one
SELECT unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at
FROM core.units
WHERE tenant_id = $1 AND unit_id = $2;

-- name: GetUnitByCode :one
SELECT unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at
FROM core.units
WHERE tenant_id = $1 AND unit_code = $2;

-- name: ListUnits :many
SELECT unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at
FROM core.units
WHERE tenant_id = $1
  AND (sqlc.narg(block_tower)::text IS NULL OR block_tower = sqlc.narg(block_tower)::text)
  AND (sqlc.narg(floor)::text IS NULL OR floor = sqlc.narg(floor)::text)
  AND (sqlc.narg(occupancy_mode)::text IS NULL OR occupancy_mode = sqlc.narg(occupancy_mode)::text)
  AND (sqlc.narg(search)::text IS NULL OR unit_code ILIKE '%' || sqlc.narg(search)::text || '%' OR name ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY block_tower ASC,
         NULLIF(regexp_replace(floor, '[^0-9]', '', 'g'), '')::int NULLS LAST,
         floor ASC,
         unit_code ASC
LIMIT $2 OFFSET $3;

-- name: ListPublicActiveUnits :many
SELECT unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode
FROM core.units
WHERE tenant_id = $1
  AND is_active = true
ORDER BY block_tower ASC,
         NULLIF(regexp_replace(floor, '[^0-9]', '', 'g'), '')::int NULLS LAST,
         floor ASC,
         unit_code ASC;

-- name: UpdateUnit :one
UPDATE core.units
SET block_tower    = COALESCE(NULLIF(sqlc.arg(block_tower)::text, ''), block_tower),
    floor          = COALESCE(NULLIF(sqlc.arg(floor)::text, ''), floor),
    unit_code      = COALESCE(NULLIF(sqlc.arg(unit_code)::text, ''), unit_code),
    name           = COALESCE(NULLIF(sqlc.arg(name)::text, ''), name),
    unit_type      = COALESCE(NULLIF(sqlc.arg(unit_type)::text, ''), unit_type),
    occupancy_mode = COALESCE(NULLIF(sqlc.arg(occupancy_mode)::text, ''), occupancy_mode),
    is_active      = COALESCE(sqlc.narg(is_active)::boolean, is_active),
    metadata       = COALESCE(sqlc.narg(metadata)::jsonb, metadata)
WHERE tenant_id = $1 AND unit_id = $2
RETURNING unit_id, tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode, is_active, metadata, created_at, updated_at;

-- name: DeleteUnit :exec
DELETE FROM core.units
WHERE tenant_id = $1 AND unit_id = $2;

-- ============================================================================
-- Reusable Unit Memberships (core.unit_memberships)
-- ============================================================================

-- name: UpsertUnitMembership :one
INSERT INTO core.unit_memberships (
    tenant_id, unit_id, user_id, role, can_approve, notify_enabled, is_active, move_in_date, move_out_date, metadata
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, COALESCE($10, '{}'::jsonb)
)
ON CONFLICT (unit_id, user_id)
DO UPDATE SET role           = EXCLUDED.role,
              can_approve    = EXCLUDED.can_approve,
              notify_enabled = EXCLUDED.notify_enabled,
              is_active      = EXCLUDED.is_active,
              move_in_date   = EXCLUDED.move_in_date,
              move_out_date  = EXCLUDED.move_out_date,
              metadata       = EXCLUDED.metadata
RETURNING unit_membership_id, tenant_id, unit_id, user_id, role, can_approve, notify_enabled, is_active, move_in_date, move_out_date, metadata, created_at, updated_at;

-- name: GetUnitMembership :one
SELECT unit_membership_id, tenant_id, unit_id, user_id, role, can_approve, notify_enabled, is_active, move_in_date, move_out_date, metadata, created_at, updated_at
FROM core.unit_memberships
WHERE tenant_id = $1 AND unit_id = $2 AND user_id = $3;

-- name: ListUnitMemberships :many
SELECT um.unit_membership_id, um.tenant_id, um.unit_id, um.user_id, um.role, um.can_approve, um.notify_enabled, um.is_active,
       um.move_in_date, um.move_out_date, um.metadata, um.created_at, um.updated_at,
       u.auth_user_id, u.user_name, u.user_mobile, u.user_email, u.is_active AS user_is_active, u.is_verified
FROM core.unit_memberships um
JOIN core.users u ON u.user_id = um.user_id
WHERE um.tenant_id = $1 AND um.unit_id = $2
ORDER BY um.created_at ASC;

-- name: ListUserUnitMemberships :many
SELECT um.unit_membership_id, um.tenant_id, um.unit_id, um.user_id, um.role, um.can_approve, um.notify_enabled, um.is_active,
       um.move_in_date, um.move_out_date, um.metadata, um.created_at, um.updated_at,
       un.block_tower, un.floor, un.unit_code, un.name AS unit_name, un.unit_type, un.occupancy_mode
FROM core.unit_memberships um
JOIN core.units un ON un.unit_id = um.unit_id
WHERE um.tenant_id = $1 AND um.user_id = $2 AND um.is_active = true AND un.is_active = true
ORDER BY un.block_tower ASC,
         NULLIF(regexp_replace(un.floor, '[^0-9]', '', 'g'), '')::int NULLS LAST,
         un.floor ASC,
         un.unit_code ASC;

-- name: ListActiveUnitMembersByUnits :many
SELECT um.unit_id, um.user_id, um.role, um.can_approve, um.notify_enabled,
       u.user_name, u.user_mobile
FROM core.unit_memberships um
JOIN core.users u ON u.user_id = um.user_id
WHERE um.tenant_id = $1
  AND um.unit_id = ANY(sqlc.arg(unit_ids)::uuid[])
  AND um.is_active = true
  AND u.is_active = true
ORDER BY um.created_at ASC;

-- name: DeleteUnitMembership :exec
DELETE FROM core.unit_memberships
WHERE tenant_id = $1 AND unit_id = $2 AND user_id = $3;

-- name: ResolveUnitApprovalRecipients :many
SELECT um.unit_membership_id, um.tenant_id, um.unit_id, um.user_id, um.role, um.can_approve, um.notify_enabled,
       u.user_name, u.user_mobile, u.user_email
FROM core.unit_memberships um
JOIN core.users u ON u.user_id = um.user_id
WHERE um.tenant_id = $1
  AND um.unit_id = $2
  AND um.is_active = true
  AND um.can_approve = true
  AND um.notify_enabled = true
  AND u.is_active = true
  AND um.role = ANY(sqlc.arg(roles)::text[])
ORDER BY um.created_at ASC;

-- ============================================================================
-- Web Push Subscriptions (core.push_subscriptions)
-- ============================================================================

-- name: UpsertPushSubscription :one
INSERT INTO core.push_subscriptions (
    tenant_id, user_id, endpoint, p256dh, auth_key, user_agent, is_active
) VALUES (
    $1, $2, $3, $4, $5, $6, true
)
ON CONFLICT (user_id, endpoint)
DO UPDATE SET tenant_id  = EXCLUDED.tenant_id,
              p256dh     = EXCLUDED.p256dh,
              auth_key   = EXCLUDED.auth_key,
              user_agent = EXCLUDED.user_agent,
              is_active  = true
RETURNING subscription_id, tenant_id, user_id, endpoint, p256dh, auth_key, user_agent, is_active, created_at;

-- name: DeletePushSubscriptionByEndpoint :exec
DELETE FROM core.push_subscriptions
WHERE tenant_id = $1 AND user_id = $2 AND endpoint = $3;

-- name: ListActivePushSubscriptionsByUsers :many
SELECT subscription_id, tenant_id, user_id, endpoint, p256dh, auth_key, user_agent, is_active, created_at
FROM core.push_subscriptions
WHERE tenant_id = $1
  AND user_id = ANY(sqlc.arg(user_ids)::uuid[])
  AND is_active = true
ORDER BY created_at DESC;

-- name: EnsureTenantHostMembership :exec
INSERT INTO core.tenant_memberships (tenant_id, user_id, role, is_active, metadata)
VALUES ($1, $2, 'host', true, '{}'::jsonb)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- name: EnsureTenantViewerMembership :exec
INSERT INTO core.tenant_memberships (tenant_id, user_id, role, is_active, metadata)
VALUES ($1, $2, 'viewer', true, '{}'::jsonb)
ON CONFLICT (tenant_id, user_id) DO NOTHING;

-- ============================================================================
-- Reusable Unit Self-Onboarding Invites (core.unit_invites)
-- ============================================================================

-- name: CreateUnitInvite :one
INSERT INTO core.unit_invites (
    tenant_id, unit_id, role, invite_code, max_uses, expires_at, created_by_user_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING invite_id, tenant_id, unit_id, role, invite_code, max_uses, used_count, expires_at, is_active, created_by_user_id, created_at;

-- name: ListUnitInvites :many
SELECT invite_id, tenant_id, unit_id, role, invite_code, max_uses, used_count, expires_at, is_active, created_by_user_id, created_at
FROM core.unit_invites
WHERE tenant_id = $1 AND unit_id = $2
ORDER BY created_at DESC;

-- name: GetUnitInviteByID :one
SELECT invite_id, tenant_id, unit_id, role, invite_code, max_uses, used_count, expires_at, is_active, created_by_user_id, created_at
FROM core.unit_invites
WHERE tenant_id = $1 AND invite_id = $2;

-- name: RevokeUnitInvite :one
UPDATE core.unit_invites
SET is_active = false
WHERE tenant_id = $1 AND invite_id = $2
RETURNING invite_id, tenant_id, unit_id, role, invite_code, max_uses, used_count, expires_at, is_active, created_by_user_id, created_at;

-- name: GetUnitInvitePublicByCode :one
SELECT i.invite_id, i.tenant_id, i.unit_id, i.role, i.invite_code, i.max_uses, i.used_count, i.expires_at, i.is_active,
       i.created_by_user_id, i.created_at,
       t.name AS tenant_name, t.is_active AS tenant_is_active,
       u.unit_code, u.block_tower, u.floor, u.is_active AS unit_is_active
FROM core.unit_invites i
JOIN core.tenants t ON t.tenant_id = i.tenant_id
JOIN core.units u ON u.unit_id = i.unit_id
WHERE i.invite_code = $1;

-- name: RedeemUnitInviteAtomic :one
UPDATE core.unit_invites
SET used_count = used_count + 1
WHERE invite_code = $1
  AND is_active = true
  AND used_count < max_uses
  AND expires_at > $2
RETURNING invite_id, tenant_id, unit_id, role, invite_code, max_uses, used_count, expires_at, is_active, created_by_user_id, created_at;
