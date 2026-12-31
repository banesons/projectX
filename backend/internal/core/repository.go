package core

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"projectx/backend/internal/db"
	"projectx/backend/internal/db/sqlc"
	"projectx/backend/internal/middleware"
)

// Repository defines persistence operations owned by the core module.
type Repository interface {
	GetUserByID(ctx context.Context, userID uuid.UUID) (User, error)
	GetUserByAuthUserID(ctx context.Context, authUserID uuid.UUID) (User, error)
	GetUserByMobile(ctx context.Context, mobile string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	CreateUser(ctx context.Context, authUserID *uuid.UUID, name string, mobile, email *string, isActive, isVerified bool) (User, error)
	UpgradeGuestUser(ctx context.Context, userID, authUserID uuid.UUID, name string, mobile, email *string) (User, error)
	UpdateUserProfile(ctx context.Context, userID uuid.UUID, name string, mobile, email *string) (User, error)

	CreateTenantWithOwner(ctx context.Context, ownerUserID uuid.UUID, req CreateTenantRequest) (Tenant, error)
	GetTenantByID(ctx context.Context, tenantID uuid.UUID) (Tenant, error)
	ListUserTenants(ctx context.Context, userID uuid.UUID) ([]Tenant, error)
	ListAllTenants(ctx context.Context) ([]Tenant, error)
	UpdateTenant(ctx context.Context, tenant Tenant) (Tenant, error)

	IsSuperAdmin(ctx context.Context, userID uuid.UUID) (bool, error)
	ListPlatformAdmins(ctx context.Context) ([]PlatformAdmin, error)
	GrantPlatformAdmin(ctx context.Context, targetUserID, grantedBy uuid.UUID, notes *string) (PlatformAdmin, error)
	RevokePlatformAdmin(ctx context.Context, targetUserID uuid.UUID) (PlatformAdmin, error)

	GetTenantMembership(ctx context.Context, tenantID, userID uuid.UUID) (TenantMembership, error)
	UpsertTenantMembership(ctx context.Context, tenantID, userID uuid.UUID, role string, isActive bool, metadata json.RawMessage) (TenantMembership, error)
	ListTenantMemberships(ctx context.Context, tenantID uuid.UUID) ([]TenantMembership, error)

	UpsertTenantModule(ctx context.Context, tenantID uuid.UUID, moduleKey string, isEnabled bool, config json.RawMessage) (TenantModule, error)
	ListTenantModules(ctx context.Context, tenantID uuid.UUID) ([]TenantModule, error)
	IsTenantModuleEnabled(ctx context.Context, tenantID uuid.UUID, moduleKey string) (bool, error)

	InsertAuditLog(ctx context.Context, tenantID, actorUserID *uuid.UUID, moduleKey, action, entityType string, entityID *uuid.UUID, payload json.RawMessage, ip *string) (AuditLog, error)
	ListAuditLogs(ctx context.Context, tenantID uuid.UUID, limit, offset int32) ([]AuditLog, error)

	GetIdempotencyRecord(ctx context.Context, tenantID uuid.UUID, method, path, key string) (*middleware.IdempotencyRecord, error)
	SaveIdempotencyRecord(ctx context.Context, tenantID, actorUserID uuid.UUID, method, path, key, requestHash string, status int, body []byte) error

	// Spatial Units & Unit Memberships
	CreateUnit(ctx context.Context, tenantID, actorID uuid.UUID, req CreateUnitRequest) (Unit, error)
	UpsertUnit(ctx context.Context, tenantID, actorID uuid.UUID, item BulkUnitItem) (Unit, error)
	BulkUpsertUnits(ctx context.Context, tenantID, actorID uuid.UUID, items []BulkUnitItem) ([]Unit, error)
	GetUnitByID(ctx context.Context, tenantID, unitID uuid.UUID) (Unit, error)
	GetUnitByCode(ctx context.Context, tenantID uuid.UUID, unitCode string) (Unit, error)
	ListUnits(ctx context.Context, tenantID uuid.UUID, blockTower, floor, occupancyMode, search *string, limit, offset int32) ([]Unit, error)
	ListPublicActiveUnits(ctx context.Context, tenantID uuid.UUID) ([]PublicUnit, error)
	UpdateUnit(ctx context.Context, tenantID, actorID, unitID uuid.UUID, req UpdateUnitRequest) (Unit, error)
	DeleteUnit(ctx context.Context, tenantID, actorID, unitID uuid.UUID) error

	UpsertUnitMembership(ctx context.Context, tenantID, actorID, unitID, userID uuid.UUID, role string, canApprove, notifyEnabled, isActive bool, moveIn, moveOut *time.Time, metadata json.RawMessage, ensureTenantHost bool) (UnitMembership, error)
	GetUnitMembership(ctx context.Context, tenantID, unitID, userID uuid.UUID) (UnitMembership, error)
	ListUnitMemberships(ctx context.Context, tenantID, unitID uuid.UUID) ([]UnitMembership, error)
	ListUserUnitMemberships(ctx context.Context, tenantID, userID uuid.UUID) ([]UnitMembership, error)
	DeleteUnitMembership(ctx context.Context, tenantID, actorID, unitID, userID uuid.UUID) error
	ResolveUnitApprovalRecipients(ctx context.Context, tenantID, unitID uuid.UUID, roles []string) ([]UnitRecipient, error)

	// Web Push Subscriptions
	UpsertPushSubscription(ctx context.Context, tenantID, userID uuid.UUID, req UpsertPushSubscriptionRequest) (PushSubscription, error)
	DeletePushSubscriptionByEndpoint(ctx context.Context, tenantID, userID uuid.UUID, endpoint string) error
	ListActivePushSubscriptionsByUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]PushSubscription, error)

	// Unit Self-Onboarding Invites
	CreateUnitInvite(ctx context.Context, tenantID, unitID, createdByUserID uuid.UUID, role, inviteCode string, maxUses int, expiresAt time.Time) (UnitInvite, error)
	ListUnitInvites(ctx context.Context, tenantID, unitID uuid.UUID) ([]UnitInvite, error)
	GetUnitInviteByID(ctx context.Context, tenantID, inviteID uuid.UUID) (UnitInvite, error)
	RevokeUnitInvite(ctx context.Context, tenantID, inviteID uuid.UUID) (UnitInvite, error)
	GetUnitInvitePublicByCode(ctx context.Context, code string) (PublicUnitInviteRecord, error)
	RedeemUnitInviteAtomic(ctx context.Context, userID uuid.UUID, code string, now time.Time) (UnitInvite, UnitMembership, error)

	// Workspace Dashboard Aggregates
	GetCoreDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, now time.Time) (CoreDashboardSummary, error)
	GetGateDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, fromUTC, toUTC, now time.Time) (GateDashboardSummary, error)
	GetPOSDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, fromUTC, toUTC time.Time) (POSDashboardSummary, error)
}

// PostgresRepository implements Repository using pgx + sqlc.
type PostgresRepository struct {
	store *db.Store
}

// NewPostgresRepository creates a PostgresRepository.
func NewPostgresRepository(store *db.Store) *PostgresRepository {
	return &PostgresRepository{store: store}
}

func mapUser(u sqlc.CoreUser) User {
	return User{
		UserID:      u.UserID,
		AuthUserID:  u.AuthUserID,
		UserName:    u.UserName,
		UserMobile:  db.PtrFromText(u.UserMobile),
		UserEmail:   db.PtrFromText(u.UserEmail),
		IsActive:    u.IsActive,
		IsVerified:  u.IsVerified,
		AccountType: AccountTypeFor(u.AuthUserID),
		CreatedAt:   u.CreatedAt,
		UpdatedAt:   u.UpdatedAt,
	}
}

func mapTenant(t sqlc.CoreTenant, role string) Tenant {
	return Tenant{
		TenantID:        t.TenantID,
		Slug:            t.Slug,
		Name:            t.Name,
		LegalName:       db.PtrFromText(t.LegalName),
		GSTIN:           db.PtrFromText(t.Gstin),
		StateCode:       db.PtrFromText(t.StateCode),
		Timezone:        t.Timezone,
		AddressLine1:    db.PtrFromText(t.AddressLine1),
		AddressLine2:    db.PtrFromText(t.AddressLine2),
		City:            db.PtrFromText(t.City),
		State:           db.PtrFromText(t.State),
		Pincode:         db.PtrFromText(t.Pincode),
		Latitude:        db.PtrFromFloat8(t.Latitude),
		Longitude:       db.PtrFromFloat8(t.Longitude),
		GeofenceRadiusM: int(t.GeofenceRadiusM),
		IsActive:        t.IsActive,
		Settings:        db.JSONBytes(t.Settings),
		MemberRole:      role,
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
	}
}

func (r *PostgresRepository) GetUserByID(ctx context.Context, userID uuid.UUID) (User, error) {
	u, err := r.store.Queries.GetUserByID(ctx, userID)
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) GetUserByAuthUserID(ctx context.Context, authUserID uuid.UUID) (User, error) {
	u, err := r.store.Queries.GetUserByAuthUserID(ctx, &authUserID)
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) GetUserByMobile(ctx context.Context, mobile string) (User, error) {
	u, err := r.store.Queries.GetUserByMobile(ctx, db.TextVal(mobile))
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) GetUserByEmail(ctx context.Context, email string) (User, error) {
	u, err := r.store.Queries.GetUserByEmail(ctx, email)
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) CreateUser(ctx context.Context, authUserID *uuid.UUID, name string, mobile, email *string, isActive, isVerified bool) (User, error) {
	u, err := r.store.Queries.CreateUser(ctx, sqlc.CreateUserParams{
		AuthUserID: authUserID,
		UserName:   name,
		UserMobile: db.TextPtr(mobile),
		UserEmail:  db.TextPtr(email),
		IsActive:   isActive,
		IsVerified: isVerified,
	})
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) UpgradeGuestUser(ctx context.Context, userID, authUserID uuid.UUID, name string, mobile, email *string) (User, error) {
	u, err := r.store.Queries.UpgradeGuestUser(ctx, sqlc.UpgradeGuestUserParams{
		UserID:     userID,
		AuthUserID: &authUserID,
		UserName:   name,
		UserMobile: db.TextPtr(mobile),
		UserEmail:  db.TextPtr(email),
	})
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) UpdateUserProfile(ctx context.Context, userID uuid.UUID, name string, mobile, email *string) (User, error) {
	u, err := r.store.Queries.UpdateUserProfile(ctx, sqlc.UpdateUserProfileParams{
		UserID:     userID,
		UserName:   name,
		UserMobile: db.TextPtr(mobile),
		UserEmail:  db.TextPtr(email),
	})
	if err != nil {
		return User{}, err
	}
	return mapUser(u), nil
}

func (r *PostgresRepository) CreateTenantWithOwner(ctx context.Context, ownerUserID uuid.UUID, req CreateTenantRequest) (Tenant, error) {
	var created Tenant
	err := r.store.WithTx(ctx, func(q *sqlc.Queries, _ pgx.Tx) error {
		t, err := q.CreateTenant(ctx, sqlc.CreateTenantParams{
			Slug:         req.Slug,
			Name:         req.Name,
			LegalName:    db.TextPtr(req.LegalName),
			Gstin:        db.TextPtr(req.GSTIN),
			StateCode:    db.TextPtr(req.StateCode),
			Column6:      req.Timezone,
			Column7:      db.JSONBytes(req.Settings),
			AddressLine1: db.TextPtr(req.AddressLine1),
			AddressLine2: db.TextPtr(req.AddressLine2),
			City:         db.TextPtr(req.City),
			State:        db.TextPtr(req.State),
			Pincode:      db.TextPtr(req.Pincode),
			Latitude:     db.Float8Ptr(req.Latitude),
			Longitude:    db.Float8Ptr(req.Longitude),
			Column15:     int32(req.GeofenceRadiusM),
		})
		if err != nil {
			return err
		}

		if _, err := q.UpsertTenantMembership(ctx, sqlc.UpsertTenantMembershipParams{
			TenantID: t.TenantID,
			UserID:   ownerUserID,
			Role:     "owner",
			IsActive: true,
			Column5:  json.RawMessage(`{}`),
		}); err != nil {
			return err
		}

		for _, m := range req.Modules {
			if _, err := q.UpsertTenantModule(ctx, sqlc.UpsertTenantModuleParams{
				TenantID:  t.TenantID,
				ModuleKey: m,
				IsEnabled: true,
				Column4:   json.RawMessage(`{}`),
			}); err != nil {
				return err
			}
		}

		_, err = q.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
			TenantID:    &t.TenantID,
			ActorUserID: &ownerUserID,
			ModuleKey:   "core",
			Action:      "tenant.created",
			EntityType:  "tenant",
			EntityID:    &t.TenantID,
			Column7:     json.RawMessage(`{}`),
		})
		if err != nil {
			return err
		}

		created = mapTenant(t, "owner")
		return nil
	})
	return created, err
}

func (r *PostgresRepository) GetTenantByID(ctx context.Context, tenantID uuid.UUID) (Tenant, error) {
	t, err := r.store.Queries.GetTenantByID(ctx, tenantID)
	if err != nil {
		return Tenant{}, err
	}
	return mapTenant(t, ""), nil
}

func (r *PostgresRepository) ListUserTenants(ctx context.Context, userID uuid.UUID) ([]Tenant, error) {
	rows, err := r.store.Queries.ListUserTenants(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Tenant, 0, len(rows))
	for _, row := range rows {
		out = append(out, Tenant{
			TenantID:        row.TenantID,
			Slug:            row.Slug,
			Name:            row.Name,
			LegalName:       db.PtrFromText(row.LegalName),
			GSTIN:           db.PtrFromText(row.Gstin),
			StateCode:       db.PtrFromText(row.StateCode),
			Timezone:        row.Timezone,
			AddressLine1:    db.PtrFromText(row.AddressLine1),
			AddressLine2:    db.PtrFromText(row.AddressLine2),
			City:            db.PtrFromText(row.City),
			State:           db.PtrFromText(row.State),
			Pincode:         db.PtrFromText(row.Pincode),
			Latitude:        db.PtrFromFloat8(row.Latitude),
			Longitude:       db.PtrFromFloat8(row.Longitude),
			GeofenceRadiusM: int(row.GeofenceRadiusM),
			IsActive:        row.IsActive,
			Settings:        db.JSONBytes(row.Settings),
			MemberRole:      row.MemberRole,
			CreatedAt:       row.CreatedAt,
			UpdatedAt:       row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) GetTenantMembership(ctx context.Context, tenantID, userID uuid.UUID) (TenantMembership, error) {
	m, err := r.store.Queries.GetTenantMembership(ctx, sqlc.GetTenantMembershipParams{
		TenantID: tenantID,
		UserID:   userID,
	})
	if err != nil {
		return TenantMembership{}, err
	}
	return TenantMembership{
		MembershipID: m.MembershipID,
		TenantID:     m.TenantID,
		UserID:       m.UserID,
		Role:         m.Role,
		IsActive:     m.IsActive,
		Metadata:     db.JSONBytes(m.Metadata),
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) UpsertTenantMembership(ctx context.Context, tenantID, userID uuid.UUID, role string, isActive bool, metadata json.RawMessage) (TenantMembership, error) {
	m, err := r.store.Queries.UpsertTenantMembership(ctx, sqlc.UpsertTenantMembershipParams{
		TenantID: tenantID,
		UserID:   userID,
		Role:     role,
		IsActive: isActive,
		Column5:  db.JSONBytes(metadata),
	})
	if err != nil {
		return TenantMembership{}, err
	}
	return TenantMembership{
		MembershipID: m.MembershipID,
		TenantID:     m.TenantID,
		UserID:       m.UserID,
		Role:         m.Role,
		IsActive:     m.IsActive,
		Metadata:     db.JSONBytes(m.Metadata),
		CreatedAt:    m.CreatedAt,
		UpdatedAt:    m.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) ListTenantMemberships(ctx context.Context, tenantID uuid.UUID) ([]TenantMembership, error) {
	rows, err := r.store.Queries.ListTenantMemberships(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]TenantMembership, 0, len(rows))
	for _, row := range rows {
		u := &User{
			UserID:      row.UserID,
			AuthUserID:  row.AuthUserID,
			UserName:    row.UserName,
			UserMobile:  db.PtrFromText(row.UserMobile),
			UserEmail:   db.PtrFromText(row.UserEmail),
			IsActive:    row.UserIsActive,
			IsVerified:  row.IsVerified,
			AccountType: AccountTypeFor(row.AuthUserID),
		}
		out = append(out, TenantMembership{
			MembershipID: row.MembershipID,
			TenantID:     row.TenantID,
			UserID:       row.UserID,
			Role:         row.Role,
			IsActive:     row.IsActive,
			Metadata:     db.JSONBytes(row.Metadata),
			User:         u,
			CreatedAt:    row.CreatedAt,
			UpdatedAt:    row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) UpsertTenantModule(ctx context.Context, tenantID uuid.UUID, moduleKey string, isEnabled bool, config json.RawMessage) (TenantModule, error) {
	m, err := r.store.Queries.UpsertTenantModule(ctx, sqlc.UpsertTenantModuleParams{
		TenantID:  tenantID,
		ModuleKey: moduleKey,
		IsEnabled: isEnabled,
		Column4:   db.JSONBytes(config),
	})
	if err != nil {
		return TenantModule{}, err
	}
	return TenantModule{
		TenantModuleID: m.TenantModuleID,
		TenantID:       m.TenantID,
		ModuleKey:      m.ModuleKey,
		IsEnabled:      m.IsEnabled,
		Config:         db.JSONBytes(m.Config),
		CreatedAt:      m.CreatedAt,
		UpdatedAt:      m.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) ListTenantModules(ctx context.Context, tenantID uuid.UUID) ([]TenantModule, error) {
	rows, err := r.store.Queries.ListTenantModules(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]TenantModule, 0, len(rows))
	for _, m := range rows {
		out = append(out, TenantModule{
			TenantModuleID: m.TenantModuleID,
			TenantID:       m.TenantID,
			ModuleKey:      m.ModuleKey,
			IsEnabled:      m.IsEnabled,
			Config:         db.JSONBytes(m.Config),
			CreatedAt:      m.CreatedAt,
			UpdatedAt:      m.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) IsTenantModuleEnabled(ctx context.Context, tenantID uuid.UUID, moduleKey string) (bool, error) {
	return r.store.Queries.IsTenantModuleEnabled(ctx, sqlc.IsTenantModuleEnabledParams{
		TenantID:  tenantID,
		ModuleKey: moduleKey,
	})
}

func (r *PostgresRepository) InsertAuditLog(ctx context.Context, tenantID, actorUserID *uuid.UUID, moduleKey, action, entityType string, entityID *uuid.UUID, payload json.RawMessage, ip *string) (AuditLog, error) {
	a, err := r.store.Queries.InsertAuditLog(ctx, sqlc.InsertAuditLogParams{
		TenantID:    tenantID,
		ActorUserID: actorUserID,
		ModuleKey:   moduleKey,
		Action:      action,
		EntityType:  entityType,
		EntityID:    entityID,
		Column7:     db.JSONBytes(payload),
		IpAddress:   db.TextPtr(ip),
	})
	if err != nil {
		return AuditLog{}, err
	}
	return AuditLog{
		AuditID:     a.AuditID,
		TenantID:    a.TenantID,
		ActorUserID: a.ActorUserID,
		ModuleKey:   a.ModuleKey,
		Action:      a.Action,
		EntityType:  a.EntityType,
		EntityID:    a.EntityID,
		Payload:     db.JSONBytes(a.Payload),
		IPAddress:   db.PtrFromText(a.IpAddress),
		CreatedAt:   a.CreatedAt,
	}, nil
}

func (r *PostgresRepository) ListAuditLogs(ctx context.Context, tenantID uuid.UUID, limit, offset int32) ([]AuditLog, error) {
	rows, err := r.store.Queries.ListAuditLogs(ctx, sqlc.ListAuditLogsParams{
		TenantID: &tenantID,
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		return nil, err
	}
	out := make([]AuditLog, 0, len(rows))
	for _, a := range rows {
		out = append(out, AuditLog{
			AuditID:     a.AuditID,
			TenantID:    a.TenantID,
			ActorUserID: a.ActorUserID,
			ModuleKey:   a.ModuleKey,
			Action:      a.Action,
			EntityType:  a.EntityType,
			EntityID:    a.EntityID,
			Payload:     db.JSONBytes(a.Payload),
			IPAddress:   db.PtrFromText(a.IpAddress),
			CreatedAt:   a.CreatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) GetIdempotencyRecord(ctx context.Context, tenantID uuid.UUID, method, path, key string) (*middleware.IdempotencyRecord, error) {
	row, err := r.store.Queries.GetIdempotencyKey(ctx, sqlc.GetIdempotencyKeyParams{
		TenantID:       tenantID,
		Method:         method,
		Path:           path,
		IdempotencyKey: key,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	status := 200
	if row.ResponseStatus.Valid {
		status = int(row.ResponseStatus.Int32)
	}
	return &middleware.IdempotencyRecord{
		RequestHash:    row.RequestHash,
		ResponseStatus: status,
		ResponseBody:   row.ResponseBody,
	}, nil
}

func (r *PostgresRepository) SaveIdempotencyRecord(ctx context.Context, tenantID, actorUserID uuid.UUID, method, path, key, requestHash string, status int, body []byte) error {
	_, err := r.store.Queries.UpsertIdempotencyKey(ctx, sqlc.UpsertIdempotencyKeyParams{
		TenantID:       tenantID,
		ActorUserID:    &actorUserID,
		IdempotencyKey: key,
		Method:         method,
		Path:           path,
		RequestHash:    requestHash,
		ResponseStatus: toPgInt4(status),
		ResponseBody:   body,
	})
	return err
}

func (r *PostgresRepository) IsSuperAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	return r.store.Queries.IsSuperAdmin(ctx, userID)
}

func (r *PostgresRepository) ListAllTenants(ctx context.Context) ([]Tenant, error) {
	rows, err := r.store.Queries.ListAllTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Tenant, 0, len(rows))
	for _, t := range rows {
		out = append(out, mapTenant(t, ""))
	}
	return out, nil
}

func (r *PostgresRepository) UpdateTenant(ctx context.Context, tenant Tenant) (Tenant, error) {
	t, err := r.store.Queries.UpdateTenant(ctx, sqlc.UpdateTenantParams{
		TenantID:        tenant.TenantID,
		Name:            tenant.Name,
		LegalName:       db.TextPtr(tenant.LegalName),
		Gstin:           db.TextPtr(tenant.GSTIN),
		StateCode:       db.TextPtr(tenant.StateCode),
		Timezone:        tenant.Timezone,
		IsActive:        tenant.IsActive,
		AddressLine1:    db.TextPtr(tenant.AddressLine1),
		AddressLine2:    db.TextPtr(tenant.AddressLine2),
		City:            db.TextPtr(tenant.City),
		State:           db.TextPtr(tenant.State),
		Pincode:         db.TextPtr(tenant.Pincode),
		Latitude:        db.Float8Ptr(tenant.Latitude),
		Longitude:       db.Float8Ptr(tenant.Longitude),
		GeofenceRadiusM: int32(tenant.GeofenceRadiusM),
	})
	if err != nil {
		return Tenant{}, err
	}
	return mapTenant(t, ""), nil
}

func (r *PostgresRepository) ListPlatformAdmins(ctx context.Context) ([]PlatformAdmin, error) {
	rows, err := r.store.Queries.ListPlatformAdmins(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]PlatformAdmin, 0, len(rows))
	for _, row := range rows {
		u := &User{
			UserID:      row.UserID,
			AuthUserID:  row.AuthUserID,
			UserName:    row.UserName,
			UserMobile:  db.PtrFromText(row.UserMobile),
			UserEmail:   db.PtrFromText(row.UserEmail),
			IsActive:    row.UserIsActive,
			IsVerified:  row.IsVerified,
			AccountType: AccountTypeFor(row.AuthUserID),
		}
		out = append(out, PlatformAdmin{
			UserID:    row.UserID,
			IsActive:  row.IsActive,
			GrantedBy: row.GrantedBy,
			Notes:     db.PtrFromText(row.Notes),
			User:      u,
			CreatedAt: row.CreatedAt,
			UpdatedAt: row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) GrantPlatformAdmin(ctx context.Context, targetUserID, grantedBy uuid.UUID, notes *string) (PlatformAdmin, error) {
	pa, err := r.store.Queries.GrantPlatformAdmin(ctx, sqlc.GrantPlatformAdminParams{
		UserID:    targetUserID,
		GrantedBy: &grantedBy,
		Notes:     db.TextPtr(notes),
	})
	if err != nil {
		return PlatformAdmin{}, err
	}
	return PlatformAdmin{
		UserID:    pa.UserID,
		IsActive:  pa.IsActive,
		GrantedBy: pa.GrantedBy,
		Notes:     db.PtrFromText(pa.Notes),
		CreatedAt: pa.CreatedAt,
		UpdatedAt: pa.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) RevokePlatformAdmin(ctx context.Context, targetUserID uuid.UUID) (PlatformAdmin, error) {
	pa, err := r.store.Queries.RevokePlatformAdmin(ctx, targetUserID)
	if err != nil {
		return PlatformAdmin{}, err
	}
	return PlatformAdmin{
		UserID:    pa.UserID,
		IsActive:  pa.IsActive,
		GrantedBy: pa.GrantedBy,
		Notes:     db.PtrFromText(pa.Notes),
		CreatedAt: pa.CreatedAt,
		UpdatedAt: pa.UpdatedAt,
	}, nil
}

func mapUnit(u sqlc.CoreUnit) Unit {
	return Unit{
		UnitID:        u.UnitID,
		TenantID:      u.TenantID,
		BlockTower:    u.BlockTower,
		Floor:         u.Floor,
		UnitCode:      u.UnitCode,
		Name:          u.Name,
		UnitType:      u.UnitType,
		OccupancyMode: u.OccupancyMode,
		IsActive:      u.IsActive,
		Metadata:      db.JSONBytes(u.Metadata),
		Members:       []UnitMemberSummary{},
		CreatedAt:     u.CreatedAt,
		UpdatedAt:     u.UpdatedAt,
	}
}

func datePtrFromPg(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}

func pgDateFromPtr(t *time.Time) pgtype.Date {
	if t == nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: *t, Valid: true}
}

func (r *PostgresRepository) CreateUnit(ctx context.Context, tenantID, actorID uuid.UUID, req CreateUnitRequest) (Unit, error) {
	var out Unit
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		u, err := q.CreateUnit(ctx, sqlc.CreateUnitParams{
			TenantID: tenantID,
			Column2:  req.BlockTower,
			Column3:  req.Floor,
			UnitCode: req.UnitCode,
			Name:     req.Name,
			Column6:  req.UnitType,
			Column7:  req.OccupancyMode,
			IsActive: active,
			Column9:  db.JSONBytes(req.Metadata),
		})
		if err != nil {
			return err
		}
		out = mapUnit(u)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) UpsertUnit(ctx context.Context, tenantID, actorID uuid.UUID, item BulkUnitItem) (Unit, error) {
	var out Unit
	active := true
	if item.IsActive != nil {
		active = *item.IsActive
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		u, err := q.UpsertUnit(ctx, sqlc.UpsertUnitParams{
			TenantID: tenantID,
			Column2:  item.BlockTower,
			Column3:  item.Floor,
			UnitCode: item.UnitCode,
			Name:     item.Name,
			Column6:  item.UnitType,
			Column7:  item.OccupancyMode,
			IsActive: active,
			Column9:  db.JSONBytes(item.Metadata),
		})
		if err != nil {
			return err
		}
		out = mapUnit(u)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) BulkUpsertUnits(ctx context.Context, tenantID, actorID uuid.UUID, items []BulkUnitItem) ([]Unit, error) {
	out := make([]Unit, 0, len(items))
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		for _, item := range items {
			active := true
			if item.IsActive != nil {
				active = *item.IsActive
			}
			u, err := q.UpsertUnit(ctx, sqlc.UpsertUnitParams{
				TenantID: tenantID,
				Column2:  item.BlockTower,
				Column3:  item.Floor,
				UnitCode: item.UnitCode,
				Name:     item.Name,
				Column6:  item.UnitType,
				Column7:  item.OccupancyMode,
				IsActive: active,
				Column9:  db.JSONBytes(item.Metadata),
			})
			if err != nil {
				return err
			}
			out = append(out, mapUnit(u))
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetUnitByID(ctx context.Context, tenantID, unitID uuid.UUID) (Unit, error) {
	u, err := r.store.Queries.GetUnitByID(ctx, sqlc.GetUnitByIDParams{TenantID: tenantID, UnitID: unitID})
	if err != nil {
		return Unit{}, err
	}
	return mapUnit(u), nil
}

func (r *PostgresRepository) GetUnitByCode(ctx context.Context, tenantID uuid.UUID, unitCode string) (Unit, error) {
	u, err := r.store.Queries.GetUnitByCode(ctx, sqlc.GetUnitByCodeParams{TenantID: tenantID, UnitCode: unitCode})
	if err != nil {
		return Unit{}, err
	}
	return mapUnit(u), nil
}

func (r *PostgresRepository) ListUnits(ctx context.Context, tenantID uuid.UUID, blockTower, floor, occupancyMode, search *string, limit, offset int32) ([]Unit, error) {
	rows, err := r.store.Queries.ListUnits(ctx, sqlc.ListUnitsParams{
		TenantID:      tenantID,
		Limit:         limit,
		Offset:        offset,
		BlockTower:    db.TextPtr(blockTower),
		Floor:         db.TextPtr(floor),
		OccupancyMode: db.TextPtr(occupancyMode),
		Search:        db.TextPtr(search),
	})
	if err != nil {
		return nil, err
	}
	out := make([]Unit, 0, len(rows))
	unitIDs := make([]uuid.UUID, 0, len(rows))
	for _, u := range rows {
		out = append(out, mapUnit(u))
		unitIDs = append(unitIDs, u.UnitID)
	}
	if len(unitIDs) == 0 {
		return out, nil
	}
	memberRows, err := r.store.Queries.ListActiveUnitMembersByUnits(ctx, sqlc.ListActiveUnitMembersByUnitsParams{
		TenantID: tenantID,
		UnitIds:  unitIDs,
	})
	if err != nil {
		return nil, err
	}
	byUnit := make(map[uuid.UUID][]UnitMemberSummary, len(unitIDs))
	for _, m := range memberRows {
		byUnit[m.UnitID] = append(byUnit[m.UnitID], UnitMemberSummary{
			UserID:        m.UserID,
			UserName:      m.UserName,
			UserMobile:    db.PtrFromText(m.UserMobile),
			Role:          m.Role,
			CanApprove:    m.CanApprove,
			NotifyEnabled: m.NotifyEnabled,
		})
	}
	for i := range out {
		ApplyUnitMemberSummaries(&out[i], byUnit[out[i].UnitID])
	}
	return out, nil
}

// ApplyUnitMemberSummaries populates member counts, occupancy-aware ordering, and primary contact fields on Unit.
func ApplyUnitMemberSummaries(u *Unit, members []UnitMemberSummary) {
	if len(members) == 0 {
		u.Members = []UnitMemberSummary{}
		u.MemberCount = 0
		u.ActiveOccupantCount = 0
		return
	}
	copied := make([]UnitMemberSummary, len(members))
	copy(copied, members)

	priority := func(mode, role string) int {
		switch mode {
		case "tenant":
			switch role {
			case "tenant_admin":
				return 0
			case "tenant":
				return 1
			case "member_admin":
				return 2
			default:
				return 3
			}
		default:
			switch role {
			case "member_admin":
				return 0
			case "member":
				return 1
			case "tenant_admin":
				return 2
			default:
				return 3
			}
		}
	}

	sort.SliceStable(copied, func(i, j int) bool {
		return priority(u.OccupancyMode, copied[i].Role) < priority(u.OccupancyMode, copied[j].Role)
	})

	activeCount := 0
	var primary *UnitMemberSummary
	for i := range copied {
		m := &copied[i]
		isOccupant := (u.OccupancyMode == "tenant" && (m.Role == "tenant_admin" || m.Role == "tenant")) ||
			(u.OccupancyMode == "owner" && (m.Role == "member_admin" || m.Role == "member"))
		if isOccupant {
			activeCount++
			if primary == nil {
				primary = m
			}
		}
	}
	if primary == nil {
		primary = &copied[0]
	}

	u.Members = copied
	u.MemberCount = len(copied)
	u.ActiveOccupantCount = activeCount
	name := primary.UserName
	role := primary.Role
	u.PrimaryContactName = &name
	u.PrimaryContactMobile = primary.UserMobile
	u.PrimaryContactRole = &role
}

func (r *PostgresRepository) ListPublicActiveUnits(ctx context.Context, tenantID uuid.UUID) ([]PublicUnit, error) {
	rows, err := r.store.Queries.ListPublicActiveUnits(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]PublicUnit, 0, len(rows))
	for _, u := range rows {
		out = append(out, PublicUnit{
			UnitID:        u.UnitID,
			BlockTower:    u.BlockTower,
			Floor:         u.Floor,
			UnitCode:      u.UnitCode,
			Name:          u.Name,
			UnitType:      u.UnitType,
			OccupancyMode: u.OccupancyMode,
		})
	}
	return out, nil
}

func (r *PostgresRepository) UpdateUnit(ctx context.Context, tenantID, actorID, unitID uuid.UUID, req UpdateUnitRequest) (Unit, error) {
	var out Unit
	var activeBool pgtype.Bool
	if req.IsActive != nil {
		activeBool = pgtype.Bool{Bool: *req.IsActive, Valid: true}
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		u, err := q.UpdateUnit(ctx, sqlc.UpdateUnitParams{
			TenantID:      tenantID,
			UnitID:        unitID,
			BlockTower:    req.BlockTower,
			Floor:         req.Floor,
			UnitCode:      req.UnitCode,
			Name:          req.Name,
			UnitType:      req.UnitType,
			OccupancyMode: req.OccupancyMode,
			IsActive:      activeBool,
			Metadata:      req.Metadata,
		})
		if err != nil {
			return err
		}
		out = mapUnit(u)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) DeleteUnit(ctx context.Context, tenantID, actorID, unitID uuid.UUID) error {
	return r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		return q.DeleteUnit(ctx, sqlc.DeleteUnitParams{TenantID: tenantID, UnitID: unitID})
	})
}

func (r *PostgresRepository) UpsertUnitMembership(ctx context.Context, tenantID, actorID, unitID, userID uuid.UUID, role string, canApprove, notifyEnabled, isActive bool, moveIn, moveOut *time.Time, metadata json.RawMessage, ensureTenantHost bool) (UnitMembership, error) {
	var out UnitMembership
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		if ensureTenantHost && isActive {
			if err := q.EnsureTenantHostMembership(ctx, sqlc.EnsureTenantHostMembershipParams{
				TenantID: tenantID,
				UserID:   userID,
			}); err != nil {
				return err
			}
		}
		um, err := q.UpsertUnitMembership(ctx, sqlc.UpsertUnitMembershipParams{
			TenantID:      tenantID,
			UnitID:        unitID,
			UserID:        userID,
			Role:          role,
			CanApprove:    canApprove,
			NotifyEnabled: notifyEnabled,
			IsActive:      isActive,
			MoveInDate:    pgDateFromPtr(moveIn),
			MoveOutDate:   pgDateFromPtr(moveOut),
			Column10:      db.JSONBytes(metadata),
		})
		if err != nil {
			return err
		}
		out = UnitMembership{
			UnitMembershipID: um.UnitMembershipID,
			TenantID:         um.TenantID,
			UnitID:           um.UnitID,
			UserID:           um.UserID,
			Role:             um.Role,
			CanApprove:       um.CanApprove,
			NotifyEnabled:    um.NotifyEnabled,
			IsActive:         um.IsActive,
			MoveInDate:       datePtrFromPg(um.MoveInDate),
			MoveOutDate:      datePtrFromPg(um.MoveOutDate),
			Metadata:         db.JSONBytes(um.Metadata),
			CreatedAt:        um.CreatedAt,
			UpdatedAt:        um.UpdatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetUnitMembership(ctx context.Context, tenantID, unitID, userID uuid.UUID) (UnitMembership, error) {
	um, err := r.store.Queries.GetUnitMembership(ctx, sqlc.GetUnitMembershipParams{
		TenantID: tenantID,
		UnitID:   unitID,
		UserID:   userID,
	})
	if err != nil {
		return UnitMembership{}, err
	}
	return UnitMembership{
		UnitMembershipID: um.UnitMembershipID,
		TenantID:         um.TenantID,
		UnitID:           um.UnitID,
		UserID:           um.UserID,
		Role:             um.Role,
		CanApprove:       um.CanApprove,
		NotifyEnabled:    um.NotifyEnabled,
		IsActive:         um.IsActive,
		MoveInDate:       datePtrFromPg(um.MoveInDate),
		MoveOutDate:      datePtrFromPg(um.MoveOutDate),
		Metadata:         db.JSONBytes(um.Metadata),
		CreatedAt:        um.CreatedAt,
		UpdatedAt:        um.UpdatedAt,
	}, nil
}

func (r *PostgresRepository) ListUnitMemberships(ctx context.Context, tenantID, unitID uuid.UUID) ([]UnitMembership, error) {
	rows, err := r.store.Queries.ListUnitMemberships(ctx, sqlc.ListUnitMembershipsParams{
		TenantID: tenantID,
		UnitID:   unitID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]UnitMembership, 0, len(rows))
	for _, row := range rows {
		u := &User{
			UserID:      row.UserID,
			AuthUserID:  row.AuthUserID,
			UserName:    row.UserName,
			UserMobile:  db.PtrFromText(row.UserMobile),
			UserEmail:   db.PtrFromText(row.UserEmail),
			IsActive:    row.UserIsActive,
			IsVerified:  row.IsVerified,
			AccountType: AccountTypeFor(row.AuthUserID),
		}
		out = append(out, UnitMembership{
			UnitMembershipID: row.UnitMembershipID,
			TenantID:         row.TenantID,
			UnitID:           row.UnitID,
			UserID:           row.UserID,
			Role:             row.Role,
			CanApprove:       row.CanApprove,
			NotifyEnabled:    row.NotifyEnabled,
			IsActive:         row.IsActive,
			MoveInDate:       datePtrFromPg(row.MoveInDate),
			MoveOutDate:      datePtrFromPg(row.MoveOutDate),
			Metadata:         db.JSONBytes(row.Metadata),
			User:             u,
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) ListUserUnitMemberships(ctx context.Context, tenantID, userID uuid.UUID) ([]UnitMembership, error) {
	rows, err := r.store.Queries.ListUserUnitMemberships(ctx, sqlc.ListUserUnitMembershipsParams{
		TenantID: tenantID,
		UserID:   userID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]UnitMembership, 0, len(rows))
	for _, row := range rows {
		un := &Unit{
			UnitID:        row.UnitID,
			TenantID:      row.TenantID,
			BlockTower:    row.BlockTower,
			Floor:         row.Floor,
			UnitCode:      row.UnitCode,
			Name:          row.UnitName,
			UnitType:      row.UnitType,
			OccupancyMode: row.OccupancyMode,
			IsActive:      true,
		}
		out = append(out, UnitMembership{
			UnitMembershipID: row.UnitMembershipID,
			TenantID:         row.TenantID,
			UnitID:           row.UnitID,
			UserID:           row.UserID,
			Role:             row.Role,
			CanApprove:       row.CanApprove,
			NotifyEnabled:    row.NotifyEnabled,
			IsActive:         row.IsActive,
			MoveInDate:       datePtrFromPg(row.MoveInDate),
			MoveOutDate:      datePtrFromPg(row.MoveOutDate),
			Metadata:         db.JSONBytes(row.Metadata),
			Unit:             un,
			CreatedAt:        row.CreatedAt,
			UpdatedAt:        row.UpdatedAt,
		})
	}
	return out, nil
}

func (r *PostgresRepository) DeleteUnitMembership(ctx context.Context, tenantID, actorID, unitID, userID uuid.UUID) error {
	return r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		return q.DeleteUnitMembership(ctx, sqlc.DeleteUnitMembershipParams{
			TenantID: tenantID,
			UnitID:   unitID,
			UserID:   userID,
		})
	})
}

func (r *PostgresRepository) ResolveUnitApprovalRecipients(ctx context.Context, tenantID, unitID uuid.UUID, roles []string) ([]UnitRecipient, error) {
	rows, err := r.store.Queries.ResolveUnitApprovalRecipients(ctx, sqlc.ResolveUnitApprovalRecipientsParams{
		TenantID: tenantID,
		UnitID:   unitID,
		Roles:    roles,
	})
	if err != nil {
		return nil, err
	}
	out := make([]UnitRecipient, 0, len(rows))
	for _, row := range rows {
		out = append(out, UnitRecipient{
			UnitMembershipID: row.UnitMembershipID,
			TenantID:         row.TenantID,
			UnitID:           row.UnitID,
			UserID:           row.UserID,
			Role:             row.Role,
			UserName:         row.UserName,
			UserMobile:       db.PtrFromText(row.UserMobile),
			UserEmail:        db.PtrFromText(row.UserEmail),
		})
	}
	return out, nil
}

func (r *PostgresRepository) UpsertPushSubscription(ctx context.Context, tenantID, userID uuid.UUID, req UpsertPushSubscriptionRequest) (PushSubscription, error) {
	var out PushSubscription
	err := r.store.WithTenantTx(ctx, tenantID, userID, func(q *sqlc.Queries, _ pgx.Tx) error {
		sub, err := q.UpsertPushSubscription(ctx, sqlc.UpsertPushSubscriptionParams{
			TenantID:  tenantID,
			UserID:    userID,
			Endpoint:  req.Endpoint,
			P256dh:    req.P256dh,
			AuthKey:   req.AuthKey,
			UserAgent: db.TextPtr(req.UserAgent),
		})
		if err != nil {
			return err
		}
		out = PushSubscription{
			SubscriptionID: sub.SubscriptionID,
			TenantID:       sub.TenantID,
			UserID:         sub.UserID,
			Endpoint:       sub.Endpoint,
			P256dh:         sub.P256dh,
			AuthKey:        sub.AuthKey,
			UserAgent:      db.PtrFromText(sub.UserAgent),
			IsActive:       sub.IsActive,
			CreatedAt:      sub.CreatedAt,
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) DeletePushSubscriptionByEndpoint(ctx context.Context, tenantID, userID uuid.UUID, endpoint string) error {
	return r.store.WithTenantTx(ctx, tenantID, userID, func(q *sqlc.Queries, _ pgx.Tx) error {
		return q.DeletePushSubscriptionByEndpoint(ctx, sqlc.DeletePushSubscriptionByEndpointParams{
			TenantID: tenantID,
			UserID:   userID,
			Endpoint: endpoint,
		})
	})
}

func (r *PostgresRepository) ListActivePushSubscriptionsByUsers(ctx context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]PushSubscription, error) {
	var rows []sqlc.CorePushSubscription
	actorID := uuid.Nil
	if len(userIDs) > 0 {
		actorID = userIDs[0]
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		var qErr error
		rows, qErr = q.ListActivePushSubscriptionsByUsers(ctx, sqlc.ListActivePushSubscriptionsByUsersParams{
			TenantID: tenantID,
			UserIds:  userIDs,
		})
		return qErr
	})
	if err != nil {
		return nil, err
	}
	out := make([]PushSubscription, 0, len(rows))
	for _, sub := range rows {
		out = append(out, PushSubscription{
			SubscriptionID: sub.SubscriptionID,
			TenantID:       sub.TenantID,
			UserID:         sub.UserID,
			Endpoint:       sub.Endpoint,
			P256dh:         sub.P256dh,
			AuthKey:        sub.AuthKey,
			UserAgent:      db.PtrFromText(sub.UserAgent),
			IsActive:       sub.IsActive,
			CreatedAt:      sub.CreatedAt,
		})
	}
	return out, nil
}

func mapUnitInvite(i sqlc.CoreUnitInvite) UnitInvite {
	return UnitInvite{
		InviteID:        i.InviteID,
		TenantID:        i.TenantID,
		UnitID:          i.UnitID,
		Role:            i.Role,
		InviteCode:      i.InviteCode,
		MaxUses:         int(i.MaxUses),
		UsedCount:       int(i.UsedCount),
		ExpiresAt:       i.ExpiresAt,
		IsActive:        i.IsActive,
		CreatedByUserID: i.CreatedByUserID,
		CreatedAt:       i.CreatedAt,
	}
}

func (r *PostgresRepository) CreateUnitInvite(ctx context.Context, tenantID, unitID, createdByUserID uuid.UUID, role, inviteCode string, maxUses int, expiresAt time.Time) (UnitInvite, error) {
	var out UnitInvite
	err := r.store.WithTenantTx(ctx, tenantID, createdByUserID, func(q *sqlc.Queries, _ pgx.Tx) error {
		inv, err := q.CreateUnitInvite(ctx, sqlc.CreateUnitInviteParams{
			TenantID:        tenantID,
			UnitID:          unitID,
			Role:            role,
			InviteCode:      inviteCode,
			MaxUses:         int32(maxUses),
			ExpiresAt:       expiresAt,
			CreatedByUserID: &createdByUserID,
		})
		if err != nil {
			return err
		}
		out = mapUnitInvite(inv)
		return nil
	})
	return out, err
}

func (r *PostgresRepository) ListUnitInvites(ctx context.Context, tenantID, unitID uuid.UUID) ([]UnitInvite, error) {
	rows, err := r.store.Queries.ListUnitInvites(ctx, sqlc.ListUnitInvitesParams{TenantID: tenantID, UnitID: unitID})
	if err != nil {
		return nil, err
	}
	out := make([]UnitInvite, 0, len(rows))
	for _, row := range rows {
		out = append(out, mapUnitInvite(row))
	}
	return out, nil
}

func (r *PostgresRepository) GetUnitInviteByID(ctx context.Context, tenantID, inviteID uuid.UUID) (UnitInvite, error) {
	inv, err := r.store.Queries.GetUnitInviteByID(ctx, sqlc.GetUnitInviteByIDParams{TenantID: tenantID, InviteID: inviteID})
	if err != nil {
		return UnitInvite{}, err
	}
	return mapUnitInvite(inv), nil
}

func (r *PostgresRepository) RevokeUnitInvite(ctx context.Context, tenantID, inviteID uuid.UUID) (UnitInvite, error) {
	inv, err := r.store.Queries.RevokeUnitInvite(ctx, sqlc.RevokeUnitInviteParams{TenantID: tenantID, InviteID: inviteID})
	if err != nil {
		return UnitInvite{}, err
	}
	return mapUnitInvite(inv), nil
}

func (r *PostgresRepository) GetUnitInvitePublicByCode(ctx context.Context, code string) (PublicUnitInviteRecord, error) {
	row, err := r.store.Queries.GetUnitInvitePublicByCode(ctx, code)
	if err != nil {
		return PublicUnitInviteRecord{}, err
	}
	return PublicUnitInviteRecord{
		UnitInvite: UnitInvite{
			InviteID:        row.InviteID,
			TenantID:        row.TenantID,
			UnitID:          row.UnitID,
			Role:            row.Role,
			InviteCode:      row.InviteCode,
			MaxUses:         int(row.MaxUses),
			UsedCount:       int(row.UsedCount),
			ExpiresAt:       row.ExpiresAt,
			IsActive:        row.IsActive,
			CreatedByUserID: row.CreatedByUserID,
			CreatedAt:       row.CreatedAt,
		},
		TenantName:     row.TenantName,
		TenantIsActive: row.TenantIsActive,
		UnitCode:       row.UnitCode,
		BlockTower:     row.BlockTower,
		Floor:          row.Floor,
		UnitIsActive:   row.UnitIsActive,
	}, nil
}

func (r *PostgresRepository) RedeemUnitInviteAtomic(ctx context.Context, userID uuid.UUID, code string, now time.Time) (UnitInvite, UnitMembership, error) {
	var outInv UnitInvite
	var outUM UnitMembership

	pub, err := r.store.Queries.GetUnitInvitePublicByCode(ctx, code)
	if err != nil {
		return UnitInvite{}, UnitMembership{}, err
	}

	err = r.store.WithTenantTx(ctx, pub.TenantID, userID, func(q *sqlc.Queries, _ pgx.Tx) error {
		inv, err := q.RedeemUnitInviteAtomic(ctx, sqlc.RedeemUnitInviteAtomicParams{
			InviteCode: code,
			ExpiresAt:  now,
		})
		if err != nil {
			return err
		}
		outInv = mapUnitInvite(inv)

		if err := q.EnsureTenantViewerMembership(ctx, sqlc.EnsureTenantViewerMembershipParams{
			TenantID: inv.TenantID,
			UserID:   userID,
		}); err != nil {
			return err
		}

		um, err := q.UpsertUnitMembership(ctx, sqlc.UpsertUnitMembershipParams{
			TenantID:      inv.TenantID,
			UnitID:        inv.UnitID,
			UserID:        userID,
			Role:          inv.Role,
			CanApprove:    true,
			NotifyEnabled: true,
			IsActive:      true,
			Column10:      json.RawMessage(`{}`),
		})
		if err != nil {
			return err
		}
		outUM = UnitMembership{
			UnitMembershipID: um.UnitMembershipID,
			TenantID:         um.TenantID,
			UnitID:           um.UnitID,
			UserID:           um.UserID,
			Role:             um.Role,
			CanApprove:       um.CanApprove,
			NotifyEnabled:    um.NotifyEnabled,
			IsActive:         um.IsActive,
			Metadata:         db.JSONBytes(um.Metadata),
			CreatedAt:        um.CreatedAt,
			UpdatedAt:        um.UpdatedAt,
		}
		return nil
	})
	return outInv, outUM, err
}

func (r *PostgresRepository) GetCoreDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, now time.Time) (CoreDashboardSummary, error) {
	var out CoreDashboardSummary
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.GetCoreDashboardCounts(ctx, sqlc.GetCoreDashboardCountsParams{
			TenantID:  tenantID,
			ExpiresAt: now,
		})
		if err != nil {
			return err
		}
		out = CoreDashboardSummary{
			TotalUnits:        int(row.TotalUnits),
			OwnerUnits:        int(row.OwnerUnits),
			TenantUnits:       int(row.TenantUnits),
			VacantUnits:       int(row.VacantUnits),
			ActiveMemberships: int(row.ActiveMemberships),
			ActiveInvites:     int(row.ActiveInvites),
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetGateDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, fromUTC, toUTC, now time.Time) (GateDashboardSummary, error) {
	var out GateDashboardSummary
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.GetGateDashboardCounts(ctx, sqlc.GetGateDashboardCountsParams{
			TenantID:    tenantID,
			CreatedAt:   fromUTC,
			CreatedAt_2: toUTC,
			ValidUntil:  now,
		})
		if err != nil {
			return err
		}
		out = GateDashboardSummary{
			CurrentlyInsideCount:     int(row.CurrentlyInsideCount),
			PendingApprovalsCount:    int(row.PendingApprovalsCount),
			TodayCheckinsCount:       int(row.TodayCheckinsCount),
			TodayCheckoutsCount:      int(row.TodayCheckoutsCount),
			ActiveFrequentStaffCount: int(row.ActiveFrequentStaffCount),
		}
		return nil
	})
	return out, err
}

func (r *PostgresRepository) GetPOSDashboardSummary(ctx context.Context, tenantID, actorID uuid.UUID, fromUTC, toUTC time.Time) (POSDashboardSummary, error) {
	out := POSDashboardSummary{
		PaymentsByMethod: []DashboardPaymentTotal{},
	}
	err := r.store.WithTenantTx(ctx, tenantID, actorID, func(q *sqlc.Queries, _ pgx.Tx) error {
		row, err := q.GetPOSDashboardCounts(ctx, sqlc.GetPOSDashboardCountsParams{
			TenantID:   tenantID,
			IssuedAt:   fromUTC,
			IssuedAt_2: toUTC,
		})
		if err != nil {
			return err
		}
		pmts, err := q.GetPOSDashboardPaymentsByMethod(ctx, sqlc.GetPOSDashboardPaymentsByMethodParams{
			TenantID:   tenantID,
			IssuedAt:   fromUTC,
			IssuedAt_2: toUTC,
		})
		if err != nil {
			return err
		}
		out.TodayNetSalesPaise = row.TodayNetSalesPaise
		out.TodayInvoiceCount = int(row.TodayInvoiceCount)
		out.OpenOrdersCount = int(row.OpenOrdersCount)
		out.ActiveKotsCount = int(row.ActiveKotsCount)
		out.OccupiedTablesCount = int(row.OccupiedTablesCount)
		out.TotalTablesCount = int(row.TotalTablesCount)
		for _, p := range pmts {
			out.PaymentsByMethod = append(out.PaymentsByMethod, DashboardPaymentTotal{
				PaymentMethod: p.PaymentMethod,
				AmountPaise:   p.AmountPaise,
				Count:         int(p.Count),
			})
		}
		return nil
	})
	return out, err
}
