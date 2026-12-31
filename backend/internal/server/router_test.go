package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/core"
	"projectx/backend/internal/middleware"
	"projectx/backend/internal/modules/gate"
	"projectx/backend/internal/modules/pos"
	"projectx/backend/internal/server"
)

// stubVerifier maps static bearer tokens like "owner", "guard", "cashier" to deterministic AuthClaims.
type stubVerifier struct {
	users map[string]middleware.AuthClaims
}

func (s *stubVerifier) Verify(_ context.Context, token string) (middleware.AuthClaims, error) {
	c, ok := s.users[token]
	if !ok {
		return middleware.AuthClaims{}, pgx.ErrNoRows
	}
	return c, nil
}

// In-memory repositories for full HTTP router end-to-end verification.

type memCore struct {
	mu              sync.Mutex
	users           map[uuid.UUID]core.User
	tenants         map[uuid.UUID]core.Tenant
	memberships     map[string]core.TenantMembership
	modules         map[string]core.TenantModule
	admins          map[uuid.UUID]core.PlatformAdmin
	units           map[uuid.UUID]core.Unit
	unitMemberships map[string]core.UnitMembership
	unitInvites     map[uuid.UUID]core.UnitInvite
	pushSubs        map[string]core.PushSubscription
	audits          []core.AuditLog
	idemp           map[string]middleware.IdempotencyRecord
	gateRef         *memGate
	posRef          *memPOS
}

func newMemCore() *memCore {
	return &memCore{
		users:           make(map[uuid.UUID]core.User),
		tenants:         make(map[uuid.UUID]core.Tenant),
		memberships:     make(map[string]core.TenantMembership),
		modules:         make(map[string]core.TenantModule),
		admins:          make(map[uuid.UUID]core.PlatformAdmin),
		units:           make(map[uuid.UUID]core.Unit),
		unitMemberships: make(map[string]core.UnitMembership),
		unitInvites:     make(map[uuid.UUID]core.UnitInvite),
		pushSubs:        make(map[string]core.PushSubscription),
		idemp:           make(map[string]middleware.IdempotencyRecord),
	}
}

func memKey(a, b string) string { return a + ":" + b }

func (m *memCore) GetUserByID(_ context.Context, id uuid.UUID) (core.User, error) {
	u, ok := m.users[id]
	if !ok {
		return core.User{}, pgx.ErrNoRows
	}
	return u, nil
}
func (m *memCore) GetUserByAuthUserID(_ context.Context, id uuid.UUID) (core.User, error) {
	for _, u := range m.users {
		if u.AuthUserID != nil && *u.AuthUserID == id {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}
func (m *memCore) GetUserByMobile(_ context.Context, mob string) (core.User, error) {
	for _, u := range m.users {
		if u.UserMobile != nil && *u.UserMobile == mob {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}
func (m *memCore) GetUserByEmail(_ context.Context, em string) (core.User, error) {
	for _, u := range m.users {
		if u.UserEmail != nil && strings.EqualFold(*u.UserEmail, em) {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}
func (m *memCore) CreateUser(_ context.Context, authID *uuid.UUID, name string, mob, em *string, active, verified bool) (core.User, error) {
	now := time.Now().UTC()
	u := core.User{UserID: uuid.New(), AuthUserID: authID, UserName: name, UserMobile: mob, UserEmail: em, IsActive: active, IsVerified: verified, AccountType: core.AccountTypeFor(authID), CreatedAt: now, UpdatedAt: now}
	m.users[u.UserID] = u
	return u, nil
}
func (m *memCore) UpgradeGuestUser(_ context.Context, userID, authID uuid.UUID, name string, mob, em *string) (core.User, error) {
	u := m.users[userID]
	u.AuthUserID = &authID
	u.IsVerified = true
	u.AccountType = core.AccountTypeFor(&authID)
	m.users[userID] = u
	return u, nil
}
func (m *memCore) UpdateUserProfile(_ context.Context, userID uuid.UUID, name string, mob, em *string) (core.User, error) {
	u := m.users[userID]
	if name != "" {
		u.UserName = name
	}
	if mob != nil {
		u.UserMobile = mob
	}
	if em != nil {
		u.UserEmail = em
	}
	m.users[userID] = u
	return u, nil
}
func (m *memCore) CreateTenantWithOwner(_ context.Context, ownerID uuid.UUID, req core.CreateTenantRequest) (core.Tenant, error) {
	now := time.Now().UTC()
	tz := req.Timezone
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	rad := req.GeofenceRadiusM
	if rad == 0 {
		rad = 200
	}
	t := core.Tenant{
		TenantID:        uuid.New(),
		Slug:            req.Slug,
		Name:            req.Name,
		LegalName:       req.LegalName,
		GSTIN:           req.GSTIN,
		StateCode:       req.StateCode,
		Timezone:        tz,
		AddressLine1:    req.AddressLine1,
		AddressLine2:    req.AddressLine2,
		City:            req.City,
		State:           req.State,
		Pincode:         req.Pincode,
		Latitude:        req.Latitude,
		Longitude:       req.Longitude,
		GeofenceRadiusM: rad,
		IsActive:        true,
		Settings:        json.RawMessage(`{}`),
		MemberRole:      "owner",
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.tenants[t.TenantID] = t
	m.memberships[memKey(t.TenantID.String(), ownerID.String())] = core.TenantMembership{MembershipID: uuid.New(), TenantID: t.TenantID, UserID: ownerID, Role: "owner", IsActive: true, Metadata: json.RawMessage(`{}`), CreatedAt: now, UpdatedAt: now}
	for _, mod := range req.Modules {
		m.modules[memKey(t.TenantID.String(), mod)] = core.TenantModule{TenantModuleID: uuid.New(), TenantID: t.TenantID, ModuleKey: mod, IsEnabled: true, Config: json.RawMessage(`{}`)}
	}
	return t, nil
}
func (m *memCore) GetTenantByID(_ context.Context, id uuid.UUID) (core.Tenant, error) {
	t, ok := m.tenants[id]
	if !ok {
		return core.Tenant{}, pgx.ErrNoRows
	}
	return t, nil
}
func (m *memCore) ListUserTenants(_ context.Context, userID uuid.UUID) ([]core.Tenant, error) {
	out := make([]core.Tenant, 0, len(m.tenants))
	for _, tm := range m.memberships {
		if tm.UserID == userID && tm.IsActive {
			if t, ok := m.tenants[tm.TenantID]; ok {
				t.MemberRole = tm.Role
				out = append(out, t)
			}
		}
	}
	return out, nil
}
func (m *memCore) GetTenantMembership(_ context.Context, tenantID, userID uuid.UUID) (core.TenantMembership, error) {
	tm, ok := m.memberships[memKey(tenantID.String(), userID.String())]
	if !ok {
		return core.TenantMembership{}, pgx.ErrNoRows
	}
	return tm, nil
}
func (m *memCore) UpsertTenantMembership(_ context.Context, tenantID, userID uuid.UUID, role string, active bool, meta json.RawMessage) (core.TenantMembership, error) {
	tm := core.TenantMembership{MembershipID: uuid.New(), TenantID: tenantID, UserID: userID, Role: role, IsActive: active, Metadata: meta}
	m.memberships[memKey(tenantID.String(), userID.String())] = tm
	return tm, nil
}
func (m *memCore) ListTenantMemberships(_ context.Context, tenantID uuid.UUID) ([]core.TenantMembership, error) {
	var out []core.TenantMembership
	for _, tm := range m.memberships {
		if tm.TenantID == tenantID {
			out = append(out, tm)
		}
	}
	return out, nil
}
func (m *memCore) UpsertTenantModule(_ context.Context, tenantID uuid.UUID, key string, enabled bool, cfg json.RawMessage) (core.TenantModule, error) {
	mod := core.TenantModule{TenantModuleID: uuid.New(), TenantID: tenantID, ModuleKey: key, IsEnabled: enabled, Config: cfg}
	m.modules[memKey(tenantID.String(), key)] = mod
	return mod, nil
}
func (m *memCore) ListTenantModules(_ context.Context, tenantID uuid.UUID) ([]core.TenantModule, error) {
	var out []core.TenantModule
	for _, mod := range m.modules {
		if mod.TenantID == tenantID {
			out = append(out, mod)
		}
	}
	return out, nil
}
func (m *memCore) IsTenantModuleEnabled(_ context.Context, tenantID uuid.UUID, key string) (bool, error) {
	mod, ok := m.modules[memKey(tenantID.String(), key)]
	return ok && mod.IsEnabled, nil
}
func (m *memCore) InsertAuditLog(_ context.Context, tenantID, actorID *uuid.UUID, mod, act, ent string, entID *uuid.UUID, payload json.RawMessage, ip *string) (core.AuditLog, error) {
	a := core.AuditLog{AuditID: uuid.New(), TenantID: tenantID, ActorUserID: actorID, ModuleKey: mod, Action: act, EntityType: ent, EntityID: entID, Payload: payload, IPAddress: ip, CreatedAt: time.Now().UTC()}
	m.audits = append(m.audits, a)
	return a, nil
}
func (m *memCore) ListAuditLogs(_ context.Context, tenantID uuid.UUID, _, _ int32) ([]core.AuditLog, error) {
	var out []core.AuditLog
	for _, a := range m.audits {
		if a.TenantID != nil && *a.TenantID == tenantID {
			out = append(out, a)
		}
	}
	return out, nil
}
func (m *memCore) GetIdempotencyRecord(_ context.Context, tenantID uuid.UUID, method, path, key string) (*middleware.IdempotencyRecord, error) {
	rec, ok := m.idemp[tenantID.String()+":"+method+":"+path+":"+key]
	if !ok {
		return nil, nil
	}
	return &rec, nil
}
func (m *memCore) SaveIdempotencyRecord(_ context.Context, tenantID, _ uuid.UUID, method, path, key, reqHash string, status int, body []byte) error {
	m.idemp[tenantID.String()+":"+method+":"+path+":"+key] = middleware.IdempotencyRecord{RequestHash: reqHash, ResponseStatus: status, ResponseBody: append([]byte(nil), body...)}
	return nil
}
func (m *memCore) ListAllTenants(_ context.Context) ([]core.Tenant, error) {
	out := make([]core.Tenant, 0, len(m.tenants))
	for _, t := range m.tenants {
		out = append(out, t)
	}
	return out, nil
}
func (m *memCore) UpdateTenant(_ context.Context, tenant core.Tenant) (core.Tenant, error) {
	if _, ok := m.tenants[tenant.TenantID]; !ok {
		return core.Tenant{}, pgx.ErrNoRows
	}
	tenant.UpdatedAt = time.Now().UTC()
	m.tenants[tenant.TenantID] = tenant
	return tenant, nil
}
func (m *memCore) IsSuperAdmin(_ context.Context, userID uuid.UUID) (bool, error) {
	pa, ok := m.admins[userID]
	return ok && pa.IsActive, nil
}
func (m *memCore) ListPlatformAdmins(_ context.Context) ([]core.PlatformAdmin, error) {
	out := make([]core.PlatformAdmin, 0, len(m.admins))
	for _, pa := range m.admins {
		u := m.users[pa.UserID]
		pa.User = &u
		out = append(out, pa)
	}
	return out, nil
}
func (m *memCore) GrantPlatformAdmin(_ context.Context, targetUserID, grantedBy uuid.UUID, notes *string) (core.PlatformAdmin, error) {
	pa := core.PlatformAdmin{UserID: targetUserID, IsActive: true, GrantedBy: &grantedBy, Notes: notes, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	m.admins[targetUserID] = pa
	return pa, nil
}
func (m *memCore) RevokePlatformAdmin(_ context.Context, targetUserID uuid.UUID) (core.PlatformAdmin, error) {
	pa, ok := m.admins[targetUserID]
	if !ok {
		return core.PlatformAdmin{}, pgx.ErrNoRows
	}
	pa.IsActive = false
	m.admins[targetUserID] = pa
	return pa, nil
}
func (m *memCore) CreateUnit(_ context.Context, tenantID, _ uuid.UUID, req core.CreateUnitRequest) (core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.units {
		if u.TenantID == tenantID && u.UnitCode == req.UnitCode {
			return core.Unit{}, pgx.ErrTxClosed
		}
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}
	u := core.Unit{UnitID: uuid.New(), TenantID: tenantID, BlockTower: req.BlockTower, Floor: req.Floor, UnitCode: req.UnitCode, Name: req.Name, UnitType: req.UnitType, OccupancyMode: req.OccupancyMode, IsActive: active, Metadata: req.Metadata, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	m.units[u.UnitID] = u
	return u, nil
}
func (m *memCore) UpsertUnit(ctx context.Context, tenantID, actorID uuid.UUID, item core.BulkUnitItem) (core.Unit, error) {
	res, err := m.BulkUpsertUnits(ctx, tenantID, actorID, []core.BulkUnitItem{item})
	if err != nil {
		return core.Unit{}, err
	}
	return res[0], nil
}
func (m *memCore) BulkUpsertUnits(_ context.Context, tenantID, _ uuid.UUID, items []core.BulkUnitItem) ([]core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]core.Unit, 0, len(items))
	for _, item := range items {
		active := true
		if item.IsActive != nil {
			active = *item.IsActive
		}
		var existing *core.Unit
		for _, u := range m.units {
			if u.TenantID == tenantID && u.UnitCode == item.UnitCode {
				cp := u
				existing = &cp
				break
			}
		}
		if existing != nil {
			existing.BlockTower = item.BlockTower
			existing.Floor = item.Floor
			existing.Name = item.Name
			existing.UnitType = item.UnitType
			existing.OccupancyMode = item.OccupancyMode
			existing.IsActive = active
			existing.Metadata = item.Metadata
			existing.UpdatedAt = time.Now()
			m.units[existing.UnitID] = *existing
			out = append(out, *existing)
		} else {
			u := core.Unit{UnitID: uuid.New(), TenantID: tenantID, BlockTower: item.BlockTower, Floor: item.Floor, UnitCode: item.UnitCode, Name: item.Name, UnitType: item.UnitType, OccupancyMode: item.OccupancyMode, IsActive: active, Metadata: item.Metadata, CreatedAt: time.Now(), UpdatedAt: time.Now()}
			m.units[u.UnitID] = u
			out = append(out, u)
		}
	}
	return out, nil
}
func (m *memCore) GetUnitByID(_ context.Context, tenantID, unitID uuid.UUID) (core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.units[unitID]
	if !ok || u.TenantID != tenantID {
		return core.Unit{}, pgx.ErrNoRows
	}
	return u, nil
}
func (m *memCore) GetUnitByCode(_ context.Context, tenantID uuid.UUID, unitCode string) (core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.units {
		if u.TenantID == tenantID && u.UnitCode == unitCode {
			return u, nil
		}
	}
	return core.Unit{}, pgx.ErrNoRows
}
func (m *memCore) ListUnits(_ context.Context, tenantID uuid.UUID, blockTower, floor, occupancyMode, search *string, _, _ int32) ([]core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.Unit
	for _, u := range m.units {
		if u.TenantID != tenantID {
			continue
		}
		if blockTower != nil && u.BlockTower != *blockTower {
			continue
		}
		if floor != nil && u.Floor != *floor {
			continue
		}
		if occupancyMode != nil && u.OccupancyMode != *occupancyMode {
			continue
		}
		if search != nil && !strings.Contains(strings.ToLower(u.UnitCode+u.Name), strings.ToLower(*search)) {
			continue
		}
		var members []core.UnitMemberSummary
		for _, um := range m.unitMemberships {
			if um.TenantID == tenantID && um.UnitID == u.UnitID && um.IsActive {
				usr := m.users[um.UserID]
				if usr.IsActive {
					members = append(members, core.UnitMemberSummary{
						UserID:        um.UserID,
						UserName:      usr.UserName,
						UserMobile:    usr.UserMobile,
						Role:          um.Role,
						CanApprove:    um.CanApprove,
						NotifyEnabled: um.NotifyEnabled,
					})
				}
			}
		}
		core.ApplyUnitMemberSummaries(&u, members)
		out = append(out, u)
	}
	return out, nil
}
func (m *memCore) ListPublicActiveUnits(_ context.Context, tenantID uuid.UUID) ([]core.PublicUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.PublicUnit
	for _, u := range m.units {
		if u.TenantID == tenantID && u.IsActive {
			out = append(out, core.PublicUnit{UnitID: u.UnitID, BlockTower: u.BlockTower, Floor: u.Floor, UnitCode: u.UnitCode, Name: u.Name, UnitType: u.UnitType, OccupancyMode: u.OccupancyMode})
		}
	}
	return out, nil
}
func (m *memCore) UpdateUnit(_ context.Context, tenantID, _, unitID uuid.UUID, req core.UpdateUnitRequest) (core.Unit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.units[unitID]
	if !ok || u.TenantID != tenantID {
		return core.Unit{}, pgx.ErrNoRows
	}
	if req.BlockTower != "" {
		u.BlockTower = req.BlockTower
	}
	if req.Floor != "" {
		u.Floor = req.Floor
	}
	if req.UnitCode != "" {
		u.UnitCode = req.UnitCode
	}
	if req.Name != "" {
		u.Name = req.Name
	}
	if req.UnitType != "" {
		u.UnitType = req.UnitType
	}
	if req.OccupancyMode != "" {
		u.OccupancyMode = req.OccupancyMode
	}
	if req.IsActive != nil {
		u.IsActive = *req.IsActive
	}
	m.units[unitID] = u
	return u, nil
}
func (m *memCore) DeleteUnit(_ context.Context, tenantID, _, unitID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u, ok := m.units[unitID]
	if !ok || u.TenantID != tenantID {
		return pgx.ErrNoRows
	}
	delete(m.units, unitID)
	return nil
}
func (m *memCore) UpsertUnitMembership(_ context.Context, tenantID, _, unitID, userID uuid.UUID, role string, canApprove, notifyEnabled, isActive bool, _, _ *time.Time, meta json.RawMessage, ensureTenantHost bool) (core.UnitMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if ensureTenantHost && isActive {
		k := memKey(tenantID.String(), userID.String())
		if _, ok := m.memberships[k]; !ok {
			m.memberships[k] = core.TenantMembership{MembershipID: uuid.New(), TenantID: tenantID, UserID: userID, Role: "host", IsActive: true, Metadata: json.RawMessage(`{}`)}
		}
	}
	um := core.UnitMembership{UnitMembershipID: uuid.New(), TenantID: tenantID, UnitID: unitID, UserID: userID, Role: role, CanApprove: canApprove, NotifyEnabled: notifyEnabled, IsActive: isActive, Metadata: meta, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	m.unitMemberships[memKey(unitID.String(), userID.String())] = um
	return um, nil
}
func (m *memCore) GetUnitMembership(_ context.Context, tenantID, unitID, userID uuid.UUID) (core.UnitMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	um, ok := m.unitMemberships[memKey(unitID.String(), userID.String())]
	if !ok || um.TenantID != tenantID {
		return core.UnitMembership{}, pgx.ErrNoRows
	}
	return um, nil
}
func (m *memCore) ListUnitMemberships(_ context.Context, tenantID, unitID uuid.UUID) ([]core.UnitMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.UnitMembership
	for _, um := range m.unitMemberships {
		if um.TenantID == tenantID && um.UnitID == unitID {
			u := m.users[um.UserID]
			um.User = &u
			out = append(out, um)
		}
	}
	return out, nil
}
func (m *memCore) ListUserUnitMemberships(_ context.Context, tenantID, userID uuid.UUID) ([]core.UnitMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.UnitMembership
	for _, um := range m.unitMemberships {
		if um.TenantID == tenantID && um.UserID == userID && um.IsActive {
			u := m.units[um.UnitID]
			um.Unit = &u
			out = append(out, um)
		}
	}
	return out, nil
}
func (m *memCore) DeleteUnitMembership(_ context.Context, tenantID, _, unitID, userID uuid.UUID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := memKey(unitID.String(), userID.String())
	if um, ok := m.unitMemberships[k]; !ok || um.TenantID != tenantID {
		return pgx.ErrNoRows
	}
	delete(m.unitMemberships, k)
	return nil
}
func (m *memCore) ResolveUnitApprovalRecipients(_ context.Context, tenantID, unitID uuid.UUID, roles []string) ([]core.UnitRecipient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	roleSet := make(map[string]bool)
	for _, r := range roles {
		roleSet[r] = true
	}
	var out []core.UnitRecipient
	for _, um := range m.unitMemberships {
		if um.TenantID == tenantID && um.UnitID == unitID && um.IsActive && um.CanApprove && um.NotifyEnabled && roleSet[um.Role] {
			u := m.users[um.UserID]
			if u.IsActive {
				out = append(out, core.UnitRecipient{UnitMembershipID: um.UnitMembershipID, TenantID: tenantID, UnitID: unitID, UserID: um.UserID, Role: um.Role, UserName: u.UserName, UserMobile: u.UserMobile, UserEmail: u.UserEmail})
			}
		}
	}
	return out, nil
}
func (m *memCore) UpsertPushSubscription(_ context.Context, tenantID, userID uuid.UUID, req core.UpsertPushSubscriptionRequest) (core.PushSubscription, error) {
	sub := core.PushSubscription{SubscriptionID: uuid.New(), TenantID: tenantID, UserID: userID, Endpoint: req.Endpoint, P256dh: req.P256dh, AuthKey: req.AuthKey, UserAgent: req.UserAgent, IsActive: true, CreatedAt: time.Now()}
	m.pushSubs[memKey(userID.String(), req.Endpoint)] = sub
	return sub, nil
}
func (m *memCore) DeletePushSubscriptionByEndpoint(_ context.Context, tenantID, userID uuid.UUID, endpoint string) error {
	k := memKey(userID.String(), endpoint)
	if sub, ok := m.pushSubs[k]; ok && sub.TenantID == tenantID {
		delete(m.pushSubs, k)
	}
	return nil
}
func (m *memCore) ListActivePushSubscriptionsByUsers(_ context.Context, tenantID uuid.UUID, userIDs []uuid.UUID) ([]core.PushSubscription, error) {
	var out []core.PushSubscription
	for _, sub := range m.pushSubs {
		if sub.TenantID == tenantID && sub.IsActive {
			for _, id := range userIDs {
				if sub.UserID == id {
					out = append(out, sub)
					break
				}
			}
		}
	}
	return out, nil
}
func (m *memCore) CreateUnitInvite(_ context.Context, tenantID, unitID, createdByUserID uuid.UUID, role, inviteCode string, maxUses int, expiresAt time.Time) (core.UnitInvite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv := core.UnitInvite{
		InviteID:        uuid.New(),
		TenantID:        tenantID,
		UnitID:          unitID,
		Role:            role,
		InviteCode:      inviteCode,
		MaxUses:         maxUses,
		UsedCount:       0,
		ExpiresAt:       expiresAt,
		IsActive:        true,
		CreatedByUserID: &createdByUserID,
		CreatedAt:       time.Now().UTC(),
	}
	m.unitInvites[inv.InviteID] = inv
	return inv, nil
}
func (m *memCore) ListUnitInvites(_ context.Context, tenantID, unitID uuid.UUID) ([]core.UnitInvite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []core.UnitInvite
	for _, inv := range m.unitInvites {
		if inv.TenantID == tenantID && inv.UnitID == unitID {
			out = append(out, inv)
		}
	}
	return out, nil
}
func (m *memCore) GetUnitInviteByID(_ context.Context, tenantID, inviteID uuid.UUID) (core.UnitInvite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.unitInvites[inviteID]
	if !ok || inv.TenantID != tenantID {
		return core.UnitInvite{}, pgx.ErrNoRows
	}
	return inv, nil
}
func (m *memCore) RevokeUnitInvite(_ context.Context, tenantID, inviteID uuid.UUID) (core.UnitInvite, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	inv, ok := m.unitInvites[inviteID]
	if !ok || inv.TenantID != tenantID {
		return core.UnitInvite{}, pgx.ErrNoRows
	}
	inv.IsActive = false
	m.unitInvites[inviteID] = inv
	return inv, nil
}
func (m *memCore) GetUnitInvitePublicByCode(_ context.Context, code string) (core.PublicUnitInviteRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, inv := range m.unitInvites {
		if inv.InviteCode == code {
			t := m.tenants[inv.TenantID]
			u := m.units[inv.UnitID]
			return core.PublicUnitInviteRecord{
				UnitInvite:     inv,
				TenantName:     t.Name,
				TenantIsActive: t.IsActive,
				UnitCode:       u.UnitCode,
				UnitIsActive:   u.IsActive,
				BlockTower:     u.BlockTower,
				Floor:          u.Floor,
			}, nil
		}
	}
	return core.PublicUnitInviteRecord{}, pgx.ErrNoRows
}
func (m *memCore) RedeemUnitInviteAtomic(_ context.Context, userID uuid.UUID, code string, now time.Time) (core.UnitInvite, core.UnitMembership, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, inv := range m.unitInvites {
		if inv.InviteCode == code && inv.IsActive && inv.UsedCount < inv.MaxUses && inv.ExpiresAt.After(now) {
			inv.UsedCount++
			m.unitInvites[id] = inv
			tKey := memKey(inv.TenantID.String(), userID.String())
			if _, ok := m.memberships[tKey]; !ok {
				m.memberships[tKey] = core.TenantMembership{
					MembershipID: uuid.New(), TenantID: inv.TenantID, UserID: userID, Role: "viewer", IsActive: true, Metadata: json.RawMessage(`{}`), CreatedAt: now, UpdatedAt: now,
				}
			}
			uKey := memKey(inv.UnitID.String(), userID.String())
			um := core.UnitMembership{
				UnitMembershipID: uuid.New(), TenantID: inv.TenantID, UnitID: inv.UnitID, UserID: userID, Role: inv.Role,
				CanApprove: true, NotifyEnabled: true, IsActive: true, Metadata: json.RawMessage(`{}`), CreatedAt: now, UpdatedAt: now,
			}
			m.unitMemberships[uKey] = um
			return inv, um, nil
		}
	}
	return core.UnitInvite{}, core.UnitMembership{}, pgx.ErrNoRows
}

func (m *memCore) GetCoreDashboardSummary(_ context.Context, tenantID, _ uuid.UUID, now time.Time) (core.CoreDashboardSummary, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out core.CoreDashboardSummary
	for _, u := range m.units {
		if u.TenantID == tenantID && u.IsActive {
			out.TotalUnits++
			switch u.OccupancyMode {
			case "owner":
				out.OwnerUnits++
			case "tenant":
				out.TenantUnits++
			case "vacant":
				out.VacantUnits++
			}
		}
	}
	for _, um := range m.unitMemberships {
		if um.TenantID == tenantID && um.IsActive {
			out.ActiveMemberships++
		}
	}
	for _, inv := range m.unitInvites {
		if inv.TenantID == tenantID && inv.IsActive && inv.UsedCount < inv.MaxUses && inv.ExpiresAt.After(now) {
			out.ActiveInvites++
		}
	}
	return out, nil
}

func (m *memCore) GetGateDashboardSummary(_ context.Context, tenantID, _ uuid.UUID, fromUTC, toUTC, now time.Time) (core.GateDashboardSummary, error) {
	if m.gateRef == nil {
		return core.GateDashboardSummary{}, nil
	}
	m.gateRef.mu.Lock()
	defer m.gateRef.mu.Unlock()
	var out core.GateDashboardSummary
	for _, p := range m.gateRef.passes {
		if p.TenantID != tenantID {
			continue
		}
		switch p.Status {
		case "checked_in":
			out.CurrentlyInsideCount++
		case "pending":
			out.PendingApprovalsCount++
		}
		if p.EntryMode == "frequent_staff" && (p.Status == "approved" || p.Status == "checked_in" || p.Status == "checked_out") && p.ValidUntil.After(now) {
			out.ActiveFrequentStaffCount++
		}
	}
	for _, ev := range m.gateRef.events {
		if ev.TenantID != tenantID {
			continue
		}
		if !ev.CreatedAt.Before(fromUTC) && ev.CreatedAt.Before(toUTC) {
			switch ev.EventType {
			case "checked_in":
				out.TodayCheckinsCount++
			case "checked_out":
				out.TodayCheckoutsCount++
			}
		}
	}
	return out, nil
}

func (m *memCore) GetPOSDashboardSummary(_ context.Context, tenantID, _ uuid.UUID, fromUTC, toUTC time.Time) (core.POSDashboardSummary, error) {
	out := core.POSDashboardSummary{PaymentsByMethod: []core.DashboardPaymentTotal{}}
	if m.posRef == nil {
		return out, nil
	}
	pmtAgg := make(map[string]*core.DashboardPaymentTotal)
	for _, inv := range m.posRef.invoices {
		if inv.TenantID == tenantID && !inv.IssuedAt.Before(fromUTC) && inv.IssuedAt.Before(toUTC) {
			out.TodayNetSalesPaise += inv.TotalPaise
			if inv.DocumentType == "tax_invoice" {
				out.TodayInvoiceCount++
			}
			for _, p := range inv.Payments {
				if p.Status == "captured" {
					agg, ok := pmtAgg[p.PaymentMethod]
					if !ok {
						agg = &core.DashboardPaymentTotal{PaymentMethod: p.PaymentMethod}
						pmtAgg[p.PaymentMethod] = agg
					}
					agg.AmountPaise += p.AmountPaise
					agg.Count++
				}
			}
		}
	}
	occupiedTables := make(map[uuid.UUID]bool)
	for _, ord := range m.posRef.orders {
		if ord.TenantID == tenantID && (ord.Status == "open" || ord.Status == "in_kitchen" || ord.Status == "ready") {
			out.OpenOrdersCount++
			if ord.TableID != nil {
				occupiedTables[*ord.TableID] = true
			}
		}
	}
	for _, kot := range m.posRef.kots {
		if kot.TenantID == tenantID && (kot.Status == "pending" || kot.Status == "preparing" || kot.Status == "ready") {
			out.ActiveKotsCount++
		}
	}
	for _, tbl := range m.posRef.tables {
		if tbl.TenantID == tenantID && tbl.IsActive {
			out.TotalTablesCount++
			if occupiedTables[tbl.TableID] {
				out.OccupiedTablesCount++
			}
		}
	}
	for _, agg := range pmtAgg {
		out.PaymentsByMethod = append(out.PaymentsByMethod, *agg)
	}
	return out, nil
}

type memGate struct {
	mu           sync.Mutex
	sites        map[uuid.UUID]gate.Site
	gates        map[uuid.UUID]gate.Gate
	gateSecrets  map[uuid.UUID]string
	destinations map[uuid.UUID]gate.Destination
	passes       map[uuid.UUID]gate.Pass
	passUnits    map[uuid.UUID][]gate.PassUnit
	events       []gate.GateEvent
	exportReqs   map[uuid.UUID]gate.DataExportRequest
}

func newMemGate() *memGate {
	return &memGate{
		sites:        make(map[uuid.UUID]gate.Site),
		gates:        make(map[uuid.UUID]gate.Gate),
		gateSecrets:  make(map[uuid.UUID]string),
		destinations: make(map[uuid.UUID]gate.Destination),
		passes:       make(map[uuid.UUID]gate.Pass),
		passUnits:    make(map[uuid.UUID][]gate.PassUnit),
		exportReqs:   make(map[uuid.UUID]gate.DataExportRequest),
	}
}

func (m *memGate) CreateSite(_ context.Context, tenantID, _ uuid.UUID, req gate.CreateSiteRequest) (gate.Site, error) {
	radius := req.GeofenceRadiusM
	if radius == 0 {
		radius = 200
	}
	tz := req.Timezone
	if tz == "" {
		tz = "Asia/Kolkata"
	}
	s := gate.Site{SiteID: uuid.New(), TenantID: tenantID, Name: req.Name, Code: req.Code, Address: req.Address, Timezone: tz, Latitude: req.Latitude, Longitude: req.Longitude, GeofenceRadiusM: radius, IsActive: true, Metadata: req.Metadata, CreatedAt: time.Now()}
	m.sites[s.SiteID] = s
	return s, nil
}
func (m *memGate) UpdateSite(_ context.Context, tenantID, _, siteID uuid.UUID, req gate.UpdateSiteRequest) (gate.Site, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sites[siteID]
	if !ok || s.TenantID != tenantID {
		return gate.Site{}, pgx.ErrNoRows
	}
	if req.Name != "" {
		s.Name = req.Name
	}
	if req.Address != nil {
		s.Address = req.Address
	}
	if req.Timezone != "" {
		s.Timezone = req.Timezone
	}
	if req.ClearLocation {
		s.Latitude = nil
		s.Longitude = nil
	} else if req.Latitude != nil && req.Longitude != nil {
		s.Latitude = req.Latitude
		s.Longitude = req.Longitude
	}
	if req.GeofenceRadiusM != nil {
		s.GeofenceRadiusM = *req.GeofenceRadiusM
	}
	if req.IsActive != nil {
		s.IsActive = *req.IsActive
	}
	m.sites[siteID] = s
	return s, nil
}
func (m *memGate) GetSite(_ context.Context, tenantID, siteID uuid.UUID) (gate.Site, error) {
	s, ok := m.sites[siteID]
	if !ok || s.TenantID != tenantID {
		return gate.Site{}, pgx.ErrNoRows
	}
	return s, nil
}
func (m *memGate) ListSites(_ context.Context, tenantID, _ uuid.UUID) ([]gate.Site, error) {
	var out []gate.Site
	for _, s := range m.sites {
		if s.TenantID == tenantID {
			out = append(out, s)
		}
	}
	return out, nil
}
func (m *memGate) CreateGate(_ context.Context, tenantID, _ uuid.UUID, req gate.CreateGateRequest, staticToken, qrSecret string) (gate.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g := gate.Gate{GateID: uuid.New(), TenantID: tenantID, SiteID: req.SiteID, Name: req.Name, Code: req.Code, GateType: req.GateType, QRMode: req.QRMode, StaticQRToken: staticToken, StaticRequiresPIN: req.StaticRequiresPIN, QRSecret: qrSecret, IsActive: true, Metadata: req.Metadata}
	m.gates[g.GateID] = g
	m.gateSecrets[g.GateID] = qrSecret
	return g, nil
}
func (m *memGate) GetGate(_ context.Context, tenantID, gateID uuid.UUID) (gate.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[gateID]
	if !ok || g.TenantID != tenantID {
		return gate.Gate{}, pgx.ErrNoRows
	}
	return g, nil
}
func (m *memGate) GetGateByIDPublic(_ context.Context, gateID uuid.UUID) (gate.PublicGateInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[gateID]
	if !ok || !g.IsActive {
		return gate.PublicGateInfo{}, pgx.ErrNoRows
	}
	s := m.sites[g.SiteID]
	return gate.PublicGateInfo{GateID: g.GateID, TenantID: g.TenantID, SiteID: g.SiteID, GateName: g.Name, GateCode: g.Code, SiteName: s.Name, SiteTimezone: s.Timezone, SiteLatitude: s.Latitude, SiteLongitude: s.Longitude, GeofenceRadiusM: s.GeofenceRadiusM, TenantName: "Test Tenant", QRMode: g.QRMode, StaticQRToken: g.StaticQRToken, StaticRequiresPIN: g.StaticRequiresPIN, QRSecret: m.gateSecrets[g.GateID]}, nil
}
func (m *memGate) GetGateByStaticTokenPublic(_ context.Context, staticToken string) (gate.PublicGateInfo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, g := range m.gates {
		if g.StaticQRToken == staticToken && g.IsActive {
			s := m.sites[g.SiteID]
			return gate.PublicGateInfo{GateID: g.GateID, TenantID: g.TenantID, SiteID: g.SiteID, GateName: g.Name, GateCode: g.Code, SiteName: s.Name, SiteTimezone: s.Timezone, SiteLatitude: s.Latitude, SiteLongitude: s.Longitude, GeofenceRadiusM: s.GeofenceRadiusM, TenantName: "Test Tenant", QRMode: g.QRMode, StaticQRToken: g.StaticQRToken, StaticRequiresPIN: g.StaticRequiresPIN, QRSecret: m.gateSecrets[g.GateID]}, nil
		}
	}
	return gate.PublicGateInfo{}, pgx.ErrNoRows
}
func (m *memGate) ListGatesBySite(_ context.Context, tenantID, _, siteID uuid.UUID) ([]gate.Gate, error) {
	var out []gate.Gate
	for _, g := range m.gates {
		if g.TenantID == tenantID && g.SiteID == siteID {
			out = append(out, g)
		}
	}
	return out, nil
}
func (m *memGate) CreateDestination(_ context.Context, tenantID, _ uuid.UUID, req gate.CreateDestinationRequest) (gate.Destination, error) {
	d := gate.Destination{DestinationID: uuid.New(), TenantID: tenantID, SiteID: req.SiteID, Name: req.Name, Code: req.Code, DestinationType: req.DestinationType, HostUserID: req.HostUserID, IsActive: true, Metadata: req.Metadata}
	m.destinations[d.DestinationID] = d
	return d, nil
}
func (m *memGate) GetDestination(_ context.Context, tenantID, id uuid.UUID) (gate.Destination, error) {
	d, ok := m.destinations[id]
	if !ok || d.TenantID != tenantID {
		return gate.Destination{}, pgx.ErrNoRows
	}
	return d, nil
}
func (m *memGate) ListDestinationsBySite(_ context.Context, tenantID, _, siteID uuid.UUID) ([]gate.Destination, error) {
	var out []gate.Destination
	for _, d := range m.destinations {
		if d.TenantID == tenantID && d.SiteID == siteID {
			out = append(out, d)
		}
	}
	return out, nil
}
func (m *memGate) CreatePassWithEvent(ctx context.Context, tenantID, actorID uuid.UUID, p gate.Pass, eventType string, notes *string) (gate.Pass, error) {
	return m.CreatePassWithUnitsAndEvent(ctx, tenantID, actorID, p, nil, true, eventType, notes)
}
func (m *memGate) CreatePassWithUnitsAndEvent(_ context.Context, tenantID, actorID uuid.UUID, p gate.Pass, unitIDs []uuid.UUID, notifyOnEntry bool, eventType string, notes *string) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.PassID = uuid.New()
	p.TenantID = tenantID
	if p.CreatedAt.IsZero() {
		if !p.ValidFrom.IsZero() {
			p.CreatedAt = p.ValidFrom
		} else {
			p.CreatedAt = time.Now().UTC()
		}
	}
	m.passes[p.PassID] = p
	links := make([]gate.PassUnit, 0, len(unitIDs))
	for _, uid := range unitIDs {
		links = append(links, gate.PassUnit{PassID: p.PassID, UnitID: uid, TenantID: tenantID, NotifyOnEntry: notifyOnEntry, CreatedAt: time.Now()})
	}
	if len(links) > 0 {
		m.passUnits[p.PassID] = links
	}
	m.events = append(m.events, gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, GateID: p.GateID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, GuardUserID: &actorID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: eventType, Notes: notes, OccurredAt: time.Now()})
	return p, nil
}
func (m *memGate) GetPassByID(_ context.Context, tenantID, passID uuid.UUID) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.TenantID != tenantID {
		return gate.Pass{}, pgx.ErrNoRows
	}
	return p, nil
}
func (m *memGate) GetPassByIDPublic(_ context.Context, passID uuid.UUID) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok {
		return gate.Pass{}, pgx.ErrNoRows
	}
	return p, nil
}
func (m *memGate) GetPassByCode(_ context.Context, tenantID uuid.UUID, code string) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.passes {
		if p.TenantID == tenantID && p.PassCode == code {
			return p, nil
		}
	}
	return gate.Pass{}, pgx.ErrNoRows
}
func (m *memGate) GetPassBySiteCode(_ context.Context, tenantID, siteID uuid.UUID, code string) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range m.passes {
		if p.TenantID == tenantID && p.SiteID == siteID && p.PassCode == code {
			return p, nil
		}
	}
	return gate.Pass{}, pgx.ErrNoRows
}
func (m *memGate) GetPublicPassByID(_ context.Context, passID uuid.UUID) (gate.PublicPass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok {
		return gate.PublicPass{}, pgx.ErrNoRows
	}
	return gate.PublicPass{PassID: p.PassID, PassCode: p.PassCode, PassType: p.PassType, Status: p.Status, VisitorName: p.VisitorName, ValidFrom: p.ValidFrom, ValidUntil: p.ValidUntil}, nil
}
func (m *memGate) ListPasses(_ context.Context, tenantID, _ uuid.UUID, siteID *uuid.UUID, status, entryMode *string, unitID *uuid.UUID, _, _ int32) ([]gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.Pass
	for _, p := range m.passes {
		if p.TenantID != tenantID {
			continue
		}
		if siteID != nil && p.SiteID != *siteID {
			continue
		}
		if status != nil && p.Status != *status {
			continue
		}
		if entryMode != nil && p.EntryMode != *entryMode {
			continue
		}
		if unitID != nil {
			matched := p.UnitID != nil && *p.UnitID == *unitID
			if !matched {
				for _, pu := range m.passUnits[p.PassID] {
					if pu.UnitID == *unitID {
						matched = true
						break
					}
				}
			}
			if !matched {
				continue
			}
		}
		out = append(out, p)
	}
	return out, nil
}
func (m *memGate) UpdatePassDecisionWithEvent(_ context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.passes[passID]
	p.Status = status
	p.ApprovedBy = &actorID
	p.ApprovedAt = &now
	m.passes[passID] = p
	m.events = append(m.events, gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, GuardUserID: &actorID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: eventType, Notes: notes, Metadata: meta, OccurredAt: now})
	return p, nil
}
func (m *memGate) AtomicDecidePassWithEvent(_ context.Context, tenantID, actorID, passID uuid.UUID, status, eventType string, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.TenantID != tenantID || (p.Status != "pending" && p.Status != "timed_out") {
		return gate.Pass{}, pgx.ErrNoRows
	}
	p.Status = status
	p.ApprovedBy = &actorID
	p.ApprovedAt = &now
	m.passes[passID] = p
	m.events = append(m.events, gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, GuardUserID: &actorID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: eventType, Notes: notes, Metadata: meta, OccurredAt: now})
	return p, nil
}
func (m *memGate) MarkPassTimedOutWithEvent(_ context.Context, tenantID, passID uuid.UUID, now time.Time) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.TenantID != tenantID || p.Status != "pending" {
		return gate.Pass{}, pgx.ErrNoRows
	}
	p.Status = "timed_out"
	m.passes[passID] = p
	return p, nil
}
func (m *memGate) UpdatePassCheckInWithEvent(_ context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.passes[passID]
	if p.MaxUses != nil && p.UsedCount >= *p.MaxUses {
		return gate.Pass{}, gate.GateEvent{}, pgx.ErrNoRows
	}
	p.Status = "checked_in"
	p.CheckedInAt = &now
	p.UsedCount++
	m.passes[passID] = p
	ev := gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, GateID: gateID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, GuardUserID: &actorID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: "checked_in", Notes: notes, Metadata: meta, OccurredAt: now}
	m.events = append(m.events, ev)
	return p, ev, nil
}
func (m *memGate) UpdatePassCheckOutWithEvent(_ context.Context, tenantID, actorID, passID uuid.UUID, gateID *uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p := m.passes[passID]
	p.Status = "checked_out"
	p.CheckedOutAt = &now
	reason := "guard_manual"
	p.CheckoutReason = &reason
	m.passes[passID] = p
	ev := gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, GateID: gateID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, GuardUserID: &actorID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: "checked_out", Notes: notes, Metadata: meta, OccurredAt: now}
	m.events = append(m.events, ev)
	return p, ev, nil
}
func (m *memGate) SetPassUnits(_ context.Context, tenantID, _ uuid.UUID, passID uuid.UUID, unitIDs []uuid.UUID, notifyOnEntry bool) ([]gate.PassUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	links := make([]gate.PassUnit, 0, len(unitIDs))
	for _, uid := range unitIDs {
		links = append(links, gate.PassUnit{PassID: passID, UnitID: uid, TenantID: tenantID, NotifyOnEntry: notifyOnEntry, CreatedAt: time.Now()})
	}
	m.passUnits[passID] = links
	return links, nil
}
func (m *memGate) ListPassUnits(_ context.Context, _ uuid.UUID, passID uuid.UUID) ([]gate.PassUnit, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.passUnits[passID], nil
}
func (m *memGate) ListGateEvents(_ context.Context, tenantID, _ uuid.UUID, _, passID *uuid.UUID, _, _ int32) ([]gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.GateEvent
	for _, ev := range m.events {
		if ev.TenantID == tenantID && (passID == nil || (ev.PassID != nil && *ev.PassID == *passID)) {
			out = append(out, ev)
		}
	}
	return out, nil
}
func (m *memGate) UpdatePassGeofencePing(_ context.Context, passID uuid.UUID, strikes int, now time.Time) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.Status != "checked_in" {
		return gate.Pass{}, pgx.ErrNoRows
	}
	p.LastLocationAt = &now
	p.OutsideGeofenceStrikes = strikes
	m.passes[passID] = p
	return p, nil
}
func (m *memGate) AutoCheckOutPassGeofenceWithEvent(_ context.Context, passID uuid.UUID, strikes int, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.Status != "checked_in" {
		return gate.Pass{}, gate.GateEvent{}, pgx.ErrNoRows
	}
	p.Status = "checked_out"
	p.CheckedOutAt = &now
	p.LastLocationAt = &now
	p.OutsideGeofenceStrikes = strikes
	reason := "auto_geofence"
	p.CheckoutReason = &reason
	m.passes[passID] = p
	ev := gate.GateEvent{EventID: uuid.New(), TenantID: p.TenantID, SiteID: p.SiteID, GateID: p.GateID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: "checked_out", Notes: notes, Metadata: meta, OccurredAt: now}
	m.events = append(m.events, ev)
	return p, ev, nil
}
func (m *memGate) ListCheckedInPassesWithSiteTZ(_ context.Context) ([]gate.CheckedInPassWithSiteTZ, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.CheckedInPassWithSiteTZ
	for _, p := range m.passes {
		if p.Status == "checked_in" && p.CheckedInAt != nil {
			tz := "Asia/Kolkata"
			if s, ok := m.sites[p.SiteID]; ok && s.Timezone != "" {
				tz = s.Timezone
			}
			out = append(out, gate.CheckedInPassWithSiteTZ{Pass: p, SiteTimezone: tz})
		}
	}
	return out, nil
}
func (m *memGate) AutoCheckOutPassMidnightWithEvent(_ context.Context, tenantID, passID uuid.UUID, notes *string, meta json.RawMessage, now time.Time) (gate.Pass, gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.TenantID != tenantID || p.Status != "checked_in" {
		return gate.Pass{}, gate.GateEvent{}, pgx.ErrNoRows
	}
	p.Status = "checked_out"
	p.CheckedOutAt = &now
	reason := "auto_midnight"
	p.CheckoutReason = &reason
	m.passes[passID] = p
	ev := gate.GateEvent{EventID: uuid.New(), TenantID: tenantID, SiteID: p.SiteID, GateID: p.GateID, PassID: &p.PassID, VisitorUserID: p.VisitorUserID, VisitorName: p.VisitorName, VisitorMobile: p.VisitorMobile, EventType: "checked_out", Notes: notes, Metadata: meta, OccurredAt: now}
	m.events = append(m.events, ev)
	return p, ev, nil
}
func (m *memGate) CreateDataExportRequest(_ context.Context, tenantID, userID uuid.UUID, fromDate, toDate time.Time, unitID *uuid.UUID, reason string) (gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	req := gate.DataExportRequest{
		RequestID: uuid.New(), TenantID: tenantID, TenantName: "Test Tenant", TenantTimezone: "Asia/Kolkata",
		RequestedByUserID: userID, RequestedByName: "Admin", FromDate: fromDate.Format("2006-01-02"), ToDate: toDate.Format("2006-01-02"),
		UnitID: unitID, Reason: reason, Status: "pending", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	m.exportReqs[req.RequestID] = req
	return req, nil
}
func (m *memGate) ListDataExportRequestsByTenant(_ context.Context, tenantID, _ uuid.UUID, _, _ int32) ([]gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.DataExportRequest
	for _, r := range m.exportReqs {
		if r.TenantID == tenantID {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memGate) ListAllDataExportRequests(_ context.Context, _ uuid.UUID, status *string, _, _ int32) ([]gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.DataExportRequest
	for _, r := range m.exportReqs {
		if status == nil || r.Status == *status {
			out = append(out, r)
		}
	}
	return out, nil
}
func (m *memGate) GetDataExportRequestByID(_ context.Context, _, requestID uuid.UUID) (gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.exportReqs[requestID]
	if !ok {
		return gate.DataExportRequest{}, pgx.ErrNoRows
	}
	return r, nil
}
func (m *memGate) DecideDataExportRequest(_ context.Context, superUserID, requestID uuid.UUID, status string, notes *string, now time.Time) (gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.exportReqs[requestID]
	if !ok || r.Status != "pending" {
		return gate.DataExportRequest{}, pgx.ErrNoRows
	}
	r.Status = status
	r.ReviewedByUserID = &superUserID
	r.ReviewedAt = &now
	r.ReviewNotes = notes
	m.exportReqs[requestID] = r
	return r, nil
}
func (m *memGate) MarkDataExportRequestFulfilled(_ context.Context, superUserID, requestID uuid.UUID, now time.Time) (gate.DataExportRequest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.exportReqs[requestID]
	if !ok {
		return gate.DataExportRequest{}, pgx.ErrNoRows
	}
	r.Status = "fulfilled"
	if r.ReviewedByUserID == nil {
		r.ReviewedByUserID = &superUserID
		r.ReviewedAt = &now
	}
	m.exportReqs[requestID] = r
	return r, nil
}
func (m *memGate) ListPassesForExport(_ context.Context, _, tenantID uuid.UUID, startUTC, endUTC time.Time, unitID *uuid.UUID) ([]gate.ExportPassRow, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.ExportPassRow
	for _, p := range m.passes {
		if p.TenantID == tenantID && !p.CreatedAt.Before(startUTC) && p.CreatedAt.Before(endUTC) {
			if unitID == nil || (p.UnitID != nil && *p.UnitID == *unitID) {
				out = append(out, gate.ExportPassRow{Pass: p, SiteName: m.sites[p.SiteID].Name})
			}
		}
	}
	return out, nil
}
func (m *memGate) UpdatePassVisitorPhoto(_ context.Context, tenantID, _ uuid.UUID, passID uuid.UUID, photoPath string) (gate.Pass, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.passes[passID]
	if !ok || p.TenantID != tenantID {
		return gate.Pass{}, pgx.ErrNoRows
	}
	p.VisitorPhotoPath = &photoPath
	p.UpdatedAt = time.Now().UTC()
	m.passes[passID] = p
	return p, nil
}
func (m *memGate) ListPassesBySiteWithUnitCode(_ context.Context, tenantID, _ uuid.UUID, siteID uuid.UUID) ([]gate.SitePassSummaryItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.SitePassSummaryItem
	for _, p := range m.passes {
		if p.TenantID == tenantID && p.SiteID == siteID && (p.Status == "checked_in" || p.Status == "pending" || p.Status == "timed_out") {
			out = append(out, gate.SitePassSummaryItem{Pass: p, UnitCode: "A-401"})
		}
	}
	return out, nil
}
func (m *memGate) ListGateEventsBySiteSince(_ context.Context, tenantID, _ uuid.UUID, siteID uuid.UUID, since time.Time) ([]gate.GateEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []gate.GateEvent
	for _, ev := range m.events {
		if ev.TenantID == tenantID && ev.SiteID == siteID && !ev.OccurredAt.Before(since) {
			out = append(out, ev)
		}
	}
	return out, nil
}

type memStorage struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newMemStorage() *memStorage {
	return &memStorage{objects: make(map[string][]byte)}
}
func (s *memStorage) Configured() bool { return true }
func (s *memStorage) Upload(_ context.Context, objectPath, _ string, data []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := make([]byte, len(data))
	copy(cp, data)
	s.objects[objectPath] = cp
	return nil
}
func (s *memStorage) CreateSignedURL(_ context.Context, objectPath string, expiresInSeconds int) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.objects[objectPath]; !ok {
		return "", pgx.ErrNoRows
	}
	return "https://signed.local/storage/v1/object/sign/visitor-photos/" + objectPath + "?token=test&ttl=" + string(rune('0'+(expiresInSeconds%10))), nil
}

type memPOS struct {
	outlets    map[uuid.UUID]pos.Outlet
	categories map[uuid.UUID]pos.MenuCategory
	items      map[uuid.UUID]pos.MenuItem
	tables     map[uuid.UUID]pos.Table
	orders     map[uuid.UUID]pos.Order
	kots       map[uuid.UUID]pos.KOT
	seqs       map[string]int64
	invoices   map[uuid.UUID]pos.Invoice
}

func newMemPOS() *memPOS {
	return &memPOS{
		outlets:    make(map[uuid.UUID]pos.Outlet),
		categories: make(map[uuid.UUID]pos.MenuCategory),
		items:      make(map[uuid.UUID]pos.MenuItem),
		tables:     make(map[uuid.UUID]pos.Table),
		orders:     make(map[uuid.UUID]pos.Order),
		kots:       make(map[uuid.UUID]pos.KOT),
		seqs:       make(map[string]int64),
		invoices:   make(map[uuid.UUID]pos.Invoice),
	}
}

func (m *memPOS) CreateOutlet(_ context.Context, tenantID, _ uuid.UUID, req pos.CreateOutletRequest) (pos.Outlet, error) {
	o := pos.Outlet{OutletID: uuid.New(), TenantID: tenantID, Name: req.Name, Code: req.Code, GSTIN: req.GSTIN, StateCode: req.StateCode, Address: req.Address, Phone: req.Phone, InvoicePrefix: req.InvoicePrefix, IsActive: true}
	m.outlets[o.OutletID] = o
	return o, nil
}
func (m *memPOS) GetOutlet(_ context.Context, tenantID, id uuid.UUID) (pos.Outlet, error) {
	o, ok := m.outlets[id]
	if !ok || o.TenantID != tenantID {
		return pos.Outlet{}, pgx.ErrNoRows
	}
	return o, nil
}
func (m *memPOS) ListOutlets(_ context.Context, tenantID, _ uuid.UUID) ([]pos.Outlet, error) {
	var out []pos.Outlet
	for _, o := range m.outlets {
		if o.TenantID == tenantID {
			out = append(out, o)
		}
	}
	return out, nil
}
func (m *memPOS) CreateMenuCategory(_ context.Context, tenantID, _ uuid.UUID, req pos.CreateMenuCategoryRequest) (pos.MenuCategory, error) {
	c := pos.MenuCategory{CategoryID: uuid.New(), TenantID: tenantID, OutletID: req.OutletID, Name: req.Name, SortOrder: req.SortOrder, IsActive: true}
	m.categories[c.CategoryID] = c
	return c, nil
}
func (m *memPOS) ListMenuCategories(_ context.Context, tenantID, _, outletID uuid.UUID) ([]pos.MenuCategory, error) {
	var out []pos.MenuCategory
	for _, c := range m.categories {
		if c.TenantID == tenantID && c.OutletID == outletID {
			out = append(out, c)
		}
	}
	return out, nil
}
func (m *memPOS) CreateMenuItem(_ context.Context, tenantID, _ uuid.UUID, req pos.CreateMenuItemRequest) (pos.MenuItem, error) {
	hsn := req.HSNSACCode
	if hsn == "" {
		hsn = "996331"
	}
	vars := req.Variants
	if vars == nil {
		vars = []pos.MenuItemVariant{}
	}
	mods := req.ModifierGroups
	if mods == nil {
		mods = []pos.ModifierGroup{}
	}
	it := pos.MenuItem{ItemID: uuid.New(), TenantID: tenantID, OutletID: req.OutletID, CategoryID: req.CategoryID, SKU: req.SKU, Name: req.Name, PricePaise: req.PricePaise, TaxRateBps: req.TaxRateBps, HSNSACCode: hsn, IsVeg: true, IsAvailable: true, Variants: vars, ModifierGroups: mods}
	m.items[it.ItemID] = it
	return it, nil
}
func (m *memPOS) GetMenuItem(_ context.Context, tenantID, itemID uuid.UUID) (pos.MenuItem, error) {
	it, ok := m.items[itemID]
	if !ok || it.TenantID != tenantID {
		return pos.MenuItem{}, pgx.ErrNoRows
	}
	return it, nil
}
func (m *memPOS) UpdateMenuItem(_ context.Context, tenantID, _, itemID uuid.UUID, req pos.UpdateMenuItemRequest) (pos.MenuItem, error) {
	it, ok := m.items[itemID]
	if !ok || it.TenantID != tenantID {
		return pos.MenuItem{}, pgx.ErrNoRows
	}
	if req.Name != nil {
		it.Name = *req.Name
	}
	if req.PricePaise != nil {
		it.PricePaise = *req.PricePaise
	}
	if req.IsAvailable != nil {
		it.IsAvailable = *req.IsAvailable
	}
	if req.Variants != nil {
		it.Variants = *req.Variants
	}
	if req.ModifierGroups != nil {
		it.ModifierGroups = *req.ModifierGroups
	}
	m.items[itemID] = it
	return it, nil
}
func (m *memPOS) ListMenuItems(_ context.Context, tenantID, _, outletID uuid.UUID) ([]pos.MenuItem, error) {
	var out []pos.MenuItem
	for _, it := range m.items {
		if it.TenantID == tenantID && it.OutletID == outletID {
			out = append(out, it)
		}
	}
	return out, nil
}
func (m *memPOS) GetMenuItemsByIDs(_ context.Context, tenantID, outletID uuid.UUID, ids []uuid.UUID) ([]pos.MenuItem, error) {
	var out []pos.MenuItem
	for _, id := range ids {
		if it, ok := m.items[id]; ok && it.TenantID == tenantID && it.OutletID == outletID {
			out = append(out, it)
		}
	}
	return out, nil
}
func (m *memPOS) CreateTable(_ context.Context, tenantID, _ uuid.UUID, req pos.CreateTableRequest) (pos.Table, error) {
	t := pos.Table{TableID: uuid.New(), TenantID: tenantID, OutletID: req.OutletID, FloorSection: req.FloorSection, TableCode: req.TableCode, Capacity: req.Capacity, SortOrder: req.SortOrder, IsActive: true, OccupancyStatus: "free", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
	m.tables[t.TableID] = t
	return t, nil
}
func (m *memPOS) GetTable(_ context.Context, tenantID, tableID uuid.UUID) (pos.Table, error) {
	t, ok := m.tables[tableID]
	if !ok || t.TenantID != tenantID {
		return pos.Table{}, pgx.ErrNoRows
	}
	return t, nil
}
func (m *memPOS) UpdateTable(_ context.Context, tenantID, _, tableID uuid.UUID, req pos.UpdateTableRequest) (pos.Table, error) {
	t, ok := m.tables[tableID]
	if !ok || t.TenantID != tenantID {
		return pos.Table{}, pgx.ErrNoRows
	}
	if req.FloorSection != nil {
		t.FloorSection = *req.FloorSection
	}
	if req.TableCode != nil {
		t.TableCode = *req.TableCode
	}
	if req.Capacity != nil {
		t.Capacity = *req.Capacity
	}
	if req.SortOrder != nil {
		t.SortOrder = *req.SortOrder
	}
	if req.IsActive != nil {
		t.IsActive = *req.IsActive
	}
	m.tables[tableID] = t
	return t, nil
}
func (m *memPOS) SoftDisableTable(_ context.Context, tenantID, _, tableID uuid.UUID) (pos.Table, error) {
	t, ok := m.tables[tableID]
	if !ok || t.TenantID != tenantID {
		return pos.Table{}, pgx.ErrNoRows
	}
	t.IsActive = false
	m.tables[tableID] = t
	return t, nil
}
func (m *memPOS) ListTablesWithActiveOrders(_ context.Context, tenantID, _, outletID uuid.UUID) ([]pos.Table, error) {
	var out []pos.Table
	for _, t := range m.tables {
		if t.TenantID == tenantID && t.OutletID == outletID {
			tbl := t
			tbl.OccupancyStatus = "free"
			for _, o := range m.orders {
				if o.TenantID == tenantID && o.TableID != nil && *o.TableID == tbl.TableID && (o.Status == "open" || o.Status == "in_kitchen" || o.Status == "ready") {
					oid := o.OrderID
					num := o.OrderNumber
					occ := o.CreatedAt
					tbl.ActiveOrderID = &oid
					tbl.ActiveOrderNumber = &num
					tbl.RunningTotalPaise = o.TotalPaise
					tbl.OccupiedSince = &occ
					if o.Status == "ready" {
						tbl.OccupancyStatus = "ready"
					} else {
						tbl.OccupancyStatus = "occupied"
					}
					break
				}
			}
			out = append(out, tbl)
		}
	}
	return out, nil
}
func (m *memPOS) CreateOrderWithKOT(_ context.Context, tenantID, actorID uuid.UUID, ord pos.Order, kot pos.KOT, items []pos.OrderItem) (pos.Order, error) {
	ord.OrderID = uuid.New()
	ord.TenantID = tenantID
	ord.CreatedBy = &actorID
	ord.CreatedAt = time.Now().UTC()
	kot.KOTID = uuid.New()
	kot.OrderID = ord.OrderID
	kot.OrderNumber = ord.OrderNumber
	kot.OrderType = ord.OrderType
	kot.TableLabel = ord.TableLabel
	kot.TableID = ord.TableID
	kot.CreatedAt = ord.CreatedAt
	for i := range items {
		items[i].OrderItemID = uuid.New()
		items[i].OrderID = ord.OrderID
		items[i].KOTID = &kot.KOTID
	}
	ord.Items = items
	ord.KOTs = []pos.KOT{kot}
	m.orders[ord.OrderID] = ord
	m.kots[kot.KOTID] = kot
	return ord, nil
}
func (m *memPOS) GetOrderWithDetails(_ context.Context, tenantID, orderID uuid.UUID) (pos.Order, error) {
	o, ok := m.orders[orderID]
	if !ok || o.TenantID != tenantID {
		return pos.Order{}, pgx.ErrNoRows
	}
	return o, nil
}
func (m *memPOS) GetActiveOrderByTable(_ context.Context, tenantID, tableID uuid.UUID) (pos.Order, error) {
	for _, o := range m.orders {
		if o.TenantID == tenantID && o.TableID != nil && *o.TableID == tableID && (o.Status == "open" || o.Status == "in_kitchen" || o.Status == "ready") {
			return o, nil
		}
	}
	return pos.Order{}, pgx.ErrNoRows
}
func (m *memPOS) ListOrders(_ context.Context, tenantID, _ uuid.UUID, _ *uuid.UUID, _ *string, _, _ int32) ([]pos.Order, error) {
	var out []pos.Order
	for _, o := range m.orders {
		if o.TenantID == tenantID {
			out = append(out, o)
		}
	}
	return out, nil
}
func (m *memPOS) AddKOTToOrder(_ context.Context, _, _ uuid.UUID, ord pos.Order, kot pos.KOT, newItems []pos.OrderItem) (pos.Order, pos.KOT, error) {
	kot.KOTID = uuid.New()
	kot.OrderNumber = ord.OrderNumber
	kot.OrderType = ord.OrderType
	kot.TableLabel = ord.TableLabel
	kot.TableID = ord.TableID
	kot.CreatedAt = time.Now().UTC()
	ord.KOTs = append(ord.KOTs, kot)
	ord.Items = append(ord.Items, newItems...)
	m.orders[ord.OrderID] = ord
	m.kots[kot.KOTID] = kot
	return ord, kot, nil
}
func (m *memPOS) ListActiveKOTsByOutlet(_ context.Context, tenantID, _, outletID uuid.UUID) ([]pos.KOT, error) {
	var out []pos.KOT
	for _, k := range m.kots {
		if k.TenantID == tenantID && k.OutletID == outletID && (k.Status == "pending" || k.Status == "preparing" || k.Status == "ready") {
			out = append(out, k)
		}
	}
	return out, nil
}
func (m *memPOS) UpdateKOTStatus(_ context.Context, tenantID, _, kotID uuid.UUID, status string) (pos.KOT, error) {
	k, ok := m.kots[kotID]
	if !ok || k.TenantID != tenantID {
		return pos.KOT{}, pgx.ErrNoRows
	}
	k.Status = status
	m.kots[kotID] = k
	if ord, exists := m.orders[k.OrderID]; exists && ord.Status != "billed" && ord.Status != "cancelled" {
		for i := range ord.KOTs {
			if ord.KOTs[i].KOTID == kotID {
				ord.KOTs[i].Status = status
			}
		}
		hasInFlight := false
		hasReady := false
		for _, okot := range ord.KOTs {
			switch okot.Status {
			case "pending", "preparing":
				hasInFlight = true
			case "ready", "served":
				hasReady = true
			}
		}
		if hasInFlight {
			ord.Status = "in_kitchen"
		} else if hasReady {
			ord.Status = "ready"
		}
		m.orders[k.OrderID] = ord
	}
	return k, nil
}
func (m *memPOS) CreateFinalizedInvoice(_ context.Context, tenantID, actorID uuid.UUID, prefix string, inv pos.Invoice, items []pos.InvoiceItem, payments []pos.Payment, markBilled bool) (pos.Invoice, error) {
	seqKey := tenantID.String() + ":" + inv.FYCode
	m.seqs[seqKey]++
	seq := m.seqs[seqKey]

	inv.InvoiceID = uuid.New()
	inv.SequenceNumber = seq
	inv.InvoiceNumber = pos.FormatInvoiceNumber(prefix, inv.DocumentType, inv.FYCode, seq)
	inv.IssuedBy = &actorID
	inv.IssuedAt = time.Now().UTC()
	for i := range items {
		items[i].InvoiceItemID = uuid.New()
		items[i].InvoiceID = inv.InvoiceID
	}
	for i := range payments {
		payments[i].PaymentID = uuid.New()
		payments[i].InvoiceID = inv.InvoiceID
	}
	inv.Items = items
	inv.Payments = payments
	m.invoices[inv.InvoiceID] = inv
	if markBilled && inv.OrderID != nil {
		o := m.orders[*inv.OrderID]
		o.Status = "billed"
		m.orders[*inv.OrderID] = o
	}
	return inv, nil
}
func (m *memPOS) GetInvoiceWithDetails(_ context.Context, tenantID, id uuid.UUID) (pos.Invoice, error) {
	inv, ok := m.invoices[id]
	if !ok || inv.TenantID != tenantID {
		return pos.Invoice{}, pgx.ErrNoRows
	}
	return inv, nil
}
func (m *memPOS) ListInvoices(_ context.Context, tenantID, _ uuid.UUID, _ *uuid.UUID, _ *string, _, _ int32) ([]pos.Invoice, error) {
	var out []pos.Invoice
	for _, inv := range m.invoices {
		if inv.TenantID == tenantID {
			out = append(out, inv)
		}
	}
	return out, nil
}
func (m *memPOS) ListInvoicesByOutletRange(_ context.Context, tenantID, _, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]pos.Invoice, error) {
	var out []pos.Invoice
	for _, inv := range m.invoices {
		if inv.TenantID == tenantID && inv.OutletID == outletID && !inv.IssuedAt.Before(fromUTC) && inv.IssuedAt.Before(toUTC) {
			out = append(out, inv)
		}
	}
	return out, nil
}
func (m *memPOS) ListInvoiceItemsByOutletRange(_ context.Context, tenantID, _, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]pos.InvoiceItemWithDocType, error) {
	var out []pos.InvoiceItemWithDocType
	for _, inv := range m.invoices {
		if inv.TenantID == tenantID && inv.OutletID == outletID && !inv.IssuedAt.Before(fromUTC) && inv.IssuedAt.Before(toUTC) {
			for _, it := range inv.Items {
				out = append(out, pos.InvoiceItemWithDocType{InvoiceItem: it, DocumentType: inv.DocumentType})
			}
		}
	}
	return out, nil
}
func (m *memPOS) ListPaymentsByOutletRange(_ context.Context, tenantID, _, outletID uuid.UUID, fromUTC, toUTC time.Time) ([]pos.Payment, error) {
	var out []pos.Payment
	for _, inv := range m.invoices {
		if inv.TenantID == tenantID && inv.OutletID == outletID && !inv.IssuedAt.Before(fromUTC) && inv.IssuedAt.Before(toUTC) {
			out = append(out, inv.Payments...)
		}
	}
	return out, nil
}
func (m *memPOS) SumCreditNotesForInvoice(_ context.Context, tenantID, parentID uuid.UUID) (int64, error) {
	var sum int64
	for _, inv := range m.invoices {
		if inv.TenantID == tenantID && inv.ParentInvoiceID != nil && *inv.ParentInvoiceID == parentID && inv.DocumentType == "credit_note" {
			if inv.TotalPaise < 0 {
				sum += -inv.TotalPaise
			} else {
				sum += inv.TotalPaise
			}
		}
	}
	return sum, nil
}
func (m *memPOS) SumCapturedPaymentsForInvoice(_ context.Context, tenantID, invoiceID uuid.UUID) (int64, error) {
	inv, ok := m.invoices[invoiceID]
	if !ok || inv.TenantID != tenantID {
		return 0, pgx.ErrNoRows
	}
	var sum int64
	for _, p := range inv.Payments {
		if p.Status == "captured" {
			sum += p.AmountPaise
		}
	}
	return sum, nil
}
func (m *memPOS) AddPayments(_ context.Context, _, actorID, invoiceID uuid.UUID, payments []pos.Payment) ([]pos.Payment, error) {
	inv := m.invoices[invoiceID]
	for i := range payments {
		payments[i].PaymentID = uuid.New()
		payments[i].InvoiceID = invoiceID
		payments[i].CollectedBy = &actorID
	}
	inv.Payments = append(inv.Payments, payments...)
	m.invoices[invoiceID] = inv
	return payments, nil
}

func doReq(t *testing.T, h http.Handler, method, path, token, tenantID, idempKey string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		buf = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, buf)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if tenantID != "" {
		req.Header.Set("X-Tenant-ID", tenantID)
	}
	if idempKey != "" {
		req.Header.Set("Idempotency-Key", idempKey)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestEndToEndMultiVerticalFlows(t *testing.T) {
	coreRepo := newMemCore()
	coreSvc := core.NewService(coreRepo)
	gateSvc := gate.NewService(newMemGate(), coreSvc)
	posSvc := pos.NewService(newMemPOS(), coreSvc)

	verifier := &stubVerifier{
		users: map[string]middleware.AuthClaims{
			"owner-tok":   {AuthUserID: uuid.New(), Email: "owner@banesons.in", Name: "Owner", Verified: true},
			"host-tok":    {AuthUserID: uuid.New(), Email: "host@banesons.in", Name: "Host", Verified: true},
			"guard-tok":   {AuthUserID: uuid.New(), Phone: "+919900112233", Name: "Guard", Verified: true},
			"cashier-tok": {AuthUserID: uuid.New(), Email: "cashier@banesons.in", Name: "Cashier", Verified: true},
		},
	}

	router := server.NewRouter(server.Dependencies{
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins:   []string{"http://localhost:5173"},
		TokenVerifier: verifier,
		CoreService:   coreSvc,
		GateService:   gateSvc,
		POSService:    posSvc,
	})

	// 1. Health & Auth checks
	if res := doReq(t, router, "GET", "/healthz", "", "", "", nil); res.Code != http.StatusOK {
		t.Fatalf("expected 200 on /healthz, got %d", res.Code)
	}
	if res := doReq(t, router, "GET", "/api/v1/core/me", "", "", "", nil); res.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", res.Code)
	}

	// 2. Owner creates tenant with only "gate" initially (also verifies slug auto-generation when omitted)
	res := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name": "Banesons HQ", "state_code": "27", "modules": []string{"gate"},
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create tenant failed (%d): %s", res.Code, res.Body.String())
	}
	var tenantResp core.Tenant
	_ = json.Unmarshal(res.Body.Bytes(), &tenantResp)
	if tenantResp.Slug != "banesons-hq" {
		t.Fatalf("expected auto-generated slug banesons-hq, got %q", tenantResp.Slug)
	}
	tid := tenantResp.TenantID.String()

	// 3. Guard, Host & Cashier resolve their users and get assigned per-tenant roles
	_ = doReq(t, router, "GET", "/api/v1/core/me", "guard-tok", "", "", nil)
	hostMe := doReq(t, router, "GET", "/api/v1/core/me", "host-tok", "", "", nil)
	var hostUser core.User
	_ = json.Unmarshal(hostMe.Body.Bytes(), &hostUser)
	_ = doReq(t, router, "GET", "/api/v1/core/me", "cashier-tok", "", "", nil)

	if res := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_mobile": "+919900112233", "user_name": "Guard", "role": "guard",
	}); res.Code != http.StatusOK {
		t.Fatalf("assign guard role failed (%d): %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "host@banesons.in", "user_name": "Host", "role": "host",
	}); res.Code != http.StatusOK {
		t.Fatalf("assign host role failed (%d): %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "cashier@banesons.in", "user_name": "Cashier", "role": "cashier",
	}); res.Code != http.StatusOK {
		t.Fatalf("assign cashier role failed (%d): %s", res.Code, res.Body.String())
	}

	// 4. Module isolation: POS is NOT enabled yet -> 403 module_disabled
	if res := doReq(t, router, "GET", "/api/v1/pos/outlets", "owner-tok", tid, "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when pos module disabled, got %d", res.Code)
	}

	// 5. Gate flow: Site -> Gate -> Destination -> Pass -> Guard cannot check in before approval -> Approve -> Check-in -> Check-out
	res = doReq(t, router, "POST", "/api/v1/gate/sites", "owner-tok", tid, "", map[string]any{"name": "Main Campus", "code": "CAMP-1"})
	if res.Code != http.StatusCreated {
		t.Fatalf("create site failed (%d): %s", res.Code, res.Body.String())
	}
	var site gate.Site
	_ = json.Unmarshal(res.Body.Bytes(), &site)

	res = doReq(t, router, "POST", "/api/v1/gate/gates", "owner-tok", tid, "", map[string]any{"site_id": site.SiteID, "name": "North Gate", "code": "NG-1"})
	if res.Code != http.StatusCreated {
		t.Fatalf("create gate failed (%d): %s", res.Code, res.Body.String())
	}
	var g gate.Gate
	_ = json.Unmarshal(res.Body.Bytes(), &g)

	res = doReq(t, router, "POST", "/api/v1/gate/passes", "guard-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "host_user_id": hostUser.UserID, "visitor_name": "Rohan Visitor", "visitor_mobile": "+919820011223",
		"metadata": map[string]any{"flat_number": "A-402"},
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create pass failed (%d): %s", res.Code, res.Body.String())
	}
	var pass gate.Pass
	_ = json.Unmarshal(res.Body.Bytes(), &pass)

	// Guard cannot check in pending pass
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/check-in", "guard-tok", tid, "", map[string]any{"gate_id": g.GateID}); res.Code != http.StatusConflict {
		t.Fatalf("expected 409 check-in on pending pass, got %d", res.Code)
	}
	// Guard cannot approve pass (403)
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/approve", "guard-tok", tid, "", map[string]any{}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 guard approving pass, got %d", res.Code)
	}
	// Society Owner (non-occupant / non-host) CANNOT approve pass OR browse visitor logs directly (403)
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/approve", "owner-tok", tid, "", map[string]any{}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 society owner approving pass, got %d", res.Code)
	}
	if res := doReq(t, router, "GET", "/api/v1/gate/passes", "owner-tok", tid, "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 society owner listing visitor passes directly, got %d", res.Code)
	}
	if res := doReq(t, router, "GET", "/api/v1/gate/events", "owner-tok", tid, "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 society owner listing visitor events directly, got %d", res.Code)
	}
	// Host (invitee) approves, guard checks in and out
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/approve", "host-tok", tid, "", map[string]any{}); res.Code != http.StatusOK {
		t.Fatalf("host approve pass failed (%d): %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/check-in", "guard-tok", tid, "", map[string]any{"gate_id": g.GateID}); res.Code != http.StatusOK {
		t.Fatalf("check-in failed (%d): %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+pass.PassID.String()+"/check-out", "guard-tok", tid, "", map[string]any{"gate_id": g.GateID}); res.Code != http.StatusOK {
		t.Fatalf("check-out failed (%d): %s", res.Code, res.Body.String())
	}

	// 6. Enable POS module & run billing + idempotency + credit note flow
	if res := doReq(t, router, "PUT", "/api/v1/core/modules", "owner-tok", tid, "", map[string]any{"module_key": "pos", "is_enabled": true}); res.Code != http.StatusOK {
		t.Fatalf("enable pos module failed (%d): %s", res.Code, res.Body.String())
	}

	// Cashier cannot create outlet
	if res := doReq(t, router, "POST", "/api/v1/pos/outlets", "cashier-tok", tid, "", map[string]any{"name": "Cafe", "code": "C1"}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cashier creating outlet, got %d", res.Code)
	}

	res = doReq(t, router, "POST", "/api/v1/pos/outlets", "owner-tok", tid, "", map[string]any{"name": "Cafe", "code": "C1", "state_code": "27", "invoice_prefix": "CAF"})
	if res.Code != http.StatusCreated {
		t.Fatalf("create outlet failed (%d): %s", res.Code, res.Body.String())
	}
	var outlet pos.Outlet
	_ = json.Unmarshal(res.Body.Bytes(), &outlet)

	res = doReq(t, router, "POST", "/api/v1/pos/menu-items", "owner-tok", tid, "", map[string]any{
		"outlet_id": outlet.OutletID, "sku": "ITEM-1", "name": "Dosa", "price_paise": 20000, "tax_rate_bps": 500,
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create menu item failed (%d): %s", res.Code, res.Body.String())
	}
	var item pos.MenuItem
	_ = json.Unmarshal(res.Body.Bytes(), &item)

	orderPayload := map[string]any{
		"outlet_id": outlet.OutletID,
		"items":     []map[string]any{{"menu_item_id": item.ItemID, "quantity": 2}},
	}
	// Missing Idempotency-Key -> 400
	if res := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "", orderPayload); res.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 missing idempotency key, got %d", res.Code)
	}
	// With Idempotency-Key -> 201, replay -> 201 + X-Idempotent-Replay: true
	res = doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "idem-order-1", orderPayload)
	if res.Code != http.StatusCreated {
		t.Fatalf("create order failed (%d): %s", res.Code, res.Body.String())
	}
	var ord pos.Order
	_ = json.Unmarshal(res.Body.Bytes(), &ord)
	if ord.TotalPaise != 42000 { // 2 * 20000 + 5% = 42000
		t.Fatalf("expected order total 42000 paise, got %d", ord.TotalPaise)
	}
	replay := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "idem-order-1", orderPayload)
	if replay.Code != http.StatusCreated || replay.Header().Get("X-Idempotent-Replay") != "true" {
		t.Fatalf("expected idempotent replay, got %d header=%q", replay.Code, replay.Header().Get("X-Idempotent-Replay"))
	}
	// Reusing same key with different payload -> 409
	if clash := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "idem-order-1", map[string]any{
		"outlet_id": outlet.OutletID, "items": []map[string]any{{"menu_item_id": item.ItemID, "quantity": 3}},
	}); clash.Code != http.StatusConflict {
		t.Fatalf("expected 409 on idempotency payload mismatch, got %d", clash.Code)
	}

	// Invoice with split payment (20000 UPI + 22000 cash = 42000)
	res = doReq(t, router, "POST", "/api/v1/pos/invoices", "cashier-tok", tid, "idem-inv-1", map[string]any{
		"outlet_id":     outlet.OutletID,
		"order_id":      ord.OrderID,
		"customer_name": "Ananya",
		"payments": []map[string]any{
			{"payment_method": "upi", "amount_paise": 20000},
			{"payment_method": "cash", "amount_paise": 22000},
		},
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create invoice failed (%d): %s", res.Code, res.Body.String())
	}
	var inv pos.Invoice
	_ = json.Unmarshal(res.Body.Bytes(), &inv)
	if inv.SequenceNumber != 1 || inv.TotalPaise != 42000 || inv.CGSTPaise != 1000 || inv.SGSTPaise != 1000 {
		t.Fatalf("unexpected invoice calculation: %+v", inv)
	}

	// Issue full credit note (owner/manager only; cashier gets 403)
	if res := doReq(t, router, "POST", "/api/v1/pos/invoices/"+inv.InvoiceID.String()+"/credit-notes", "cashier-tok", tid, "idem-cn-0", map[string]any{"reason": "Refund", "full": true}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 cashier issuing credit note, got %d", res.Code)
	}
	res = doReq(t, router, "POST", "/api/v1/pos/invoices/"+inv.InvoiceID.String()+"/credit-notes", "owner-tok", tid, "idem-cn-1", map[string]any{"reason": "Order cancelled", "full": true})
	if res.Code != http.StatusCreated {
		t.Fatalf("issue credit note failed (%d): %s", res.Code, res.Body.String())
	}
	var cn pos.Invoice
	_ = json.Unmarshal(res.Body.Bytes(), &cn)
	if cn.DocumentType != "credit_note" || cn.SequenceNumber != 2 || cn.TotalPaise != -42000 {
		t.Fatalf("unexpected credit note: %+v", cn)
	}

	// Second credit note on already fully credited invoice -> 409
	if res := doReq(t, router, "POST", "/api/v1/pos/invoices/"+inv.InvoiceID.String()+"/credit-notes", "owner-tok", tid, "idem-cn-2", map[string]any{"reason": "Duplicate", "full": true}); res.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double credit note, got %d", res.Code)
	}

	// 7. Super Admin tests
	// Non-super-admin cannot access /v1/admin/tenants
	if res := doReq(t, router, "GET", "/v1/admin/tenants", "owner-tok", "", "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for non-super-admin on /v1/admin/tenants, got %d", res.Code)
	}
	// Promote owner to platform admin in store and test cross-tenant access + suspend
	ownerUser, _ := coreRepo.GetUserByEmail(context.Background(), "owner@banesons.in")
	coreRepo.admins[ownerUser.UserID] = core.PlatformAdmin{UserID: ownerUser.UserID, IsActive: true}

	// Verify GET /v1/me reports isSuperAdmin: true
	meRes := doReq(t, router, "GET", "/v1/me", "owner-tok", "", "", nil)
	if meRes.Code != http.StatusOK {
		t.Fatalf("GET /v1/me failed (%d): %s", meRes.Code, meRes.Body.String())
	}
	var boot core.BootstrapResponse
	_ = json.Unmarshal(meRes.Body.Bytes(), &boot)
	if !boot.IsSuperAdmin {
		t.Fatalf("expected isSuperAdmin=true in /v1/me")
	}

	// Create a second tenant via guard-tok (owner is NOT a member of this tenant)
	res2 := doReq(t, router, "POST", "/api/v1/core/tenants", "guard-tok", "", "", map[string]any{"name": "Other Org", "modules": []string{"gate"}})
	if res2.Code != http.StatusCreated {
		t.Fatalf("create second tenant failed: %d", res2.Code)
	}
	var tenant2 core.Tenant
	_ = json.Unmarshal(res2.Body.Bytes(), &tenant2)

	// Super admin can access tenant2 without membership row
	if res := doReq(t, router, "GET", "/api/v1/gate/sites", "owner-tok", tenant2.TenantID.String(), "", nil); res.Code != http.StatusOK {
		t.Fatalf("expected super admin to access tenant2 without membership, got %d: %s", res.Code, res.Body.String())
	}
	// Super admin suspends tenant2 -> access via X-Tenant-ID is blocked
	suspended := false
	if res := doReq(t, router, "PATCH", "/v1/admin/tenants/"+tenant2.TenantID.String(), "owner-tok", "", "", map[string]any{"is_active": &suspended}); res.Code != http.StatusOK {
		t.Fatalf("suspend tenant2 failed (%d): %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "GET", "/api/v1/gate/sites", "owner-tok", tenant2.TenantID.String(), "", nil); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on suspended tenant, got %d", res.Code)
	}
}

func TestCoreUnitsAndGateV2Flows(t *testing.T) {
	coreRepo := newMemCore()
	coreSvc := core.NewService(coreRepo)
	sseHub := core.NewSSEHub()
	coreSvc.SetPushDispatchers(sseHub, nil)
	gateSvc := gate.NewService(newMemGate(), coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)
	gateSvc.SetAuditLogger(coreSvc)
	gateSvc.SetNotifier(sseHub, sseHub)
	posSvc := pos.NewService(newMemPOS(), coreSvc)

	now := time.Now().UTC()
	gateSvc.SetNowFunc(func() time.Time { return now })

	verifier := &stubVerifier{
		users: map[string]middleware.AuthClaims{
			"super-tok":        {AuthUserID: uuid.New(), Email: "super@platform.in", Name: "Platform Super", Verified: true},
			"owner-tok":        {AuthUserID: uuid.New(), Email: "owner@society.in", Name: "Society Owner", Verified: true},
			"member-admin-tok": {AuthUserID: uuid.New(), Email: "madmin@society.in", Name: "Flat Owner", Verified: true},
			"member-tok":       {AuthUserID: uuid.New(), Email: "member@society.in", Name: "Family Member", Verified: true},
			"tenant-admin-tok": {AuthUserID: uuid.New(), Email: "tadmin@society.in", Name: "Primary Tenant", Verified: true},
			"tenant-tok":       {AuthUserID: uuid.New(), Email: "tenant@society.in", Name: "Roommate Tenant", Verified: true},
			"guard-tok":        {AuthUserID: uuid.New(), Phone: "+919911223344", Name: "Main Guard", Verified: true},
		},
	}

	router := server.NewRouter(server.Dependencies{
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins:   []string{"http://localhost:5173"},
		TokenVerifier: verifier,
		CoreService:   coreSvc,
		GateService:   gateSvc,
		POSService:    posSvc,
	})

	// 1. Setup tenant + users + site + gate (static_requires_pin = true)
	res := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name": "Emerald Residency", "modules": []string{"gate"},
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create tenant: %d %s", res.Code, res.Body.String())
	}
	var tenant core.Tenant
	_ = json.Unmarshal(res.Body.Bytes(), &tenant)
	tid := tenant.TenantID.String()

	// Super Admin setup
	superMe := doReq(t, router, "GET", "/v1/me", "super-tok", "", "", nil)
	var superBoot core.BootstrapResponse
	_ = json.Unmarshal(superMe.Body.Bytes(), &superBoot)
	_, _ = coreRepo.GrantPlatformAdmin(context.Background(), superBoot.User.UserID, superBoot.User.UserID, nil)

	for _, tok := range []string{"member-admin-tok", "member-tok", "tenant-admin-tok", "tenant-tok", "guard-tok"} {
		_ = doReq(t, router, "GET", "/v1/me", tok, "", "", nil)
	}
	if res := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_mobile": "+919911223344", "user_name": "Main Guard", "role": "guard",
	}); res.Code != http.StatusOK {
		t.Fatalf("assign guard: %d %s", res.Code, res.Body.String())
	}

	// 2. Bulk JSON dryRun + commit + CSV import + template download
	dryRes := doReq(t, router, "POST", "/v1/core/units/bulk", "owner-tok", tid, "", map[string]any{
		"dryRun": true,
		"units": []map[string]any{
			{"block_tower": "A", "floor": "4", "unit_code": "A-401", "name": "Flat A-401", "unit_type": "flat", "occupancy_mode": "owner"},
			{"block_tower": "A", "floor": "4", "unit_code": "A-402", "name": "Flat A-402", "unit_type": "flat", "occupancy_mode": "owner"},
			{"block_tower": "A", "floor": "4", "unit_code": "A-403", "name": "Flat A-403", "unit_type": "flat", "occupancy_mode": "vacant"},
		},
	})
	if dryRes.Code != http.StatusOK {
		t.Fatalf("bulk dryRun failed: %d %s", dryRes.Code, dryRes.Body.String())
	}
	var dryParsed core.BulkUnitsResponse
	_ = json.Unmarshal(dryRes.Body.Bytes(), &dryParsed)
	if !dryParsed.DryRun || dryParsed.ValidCount != 3 || dryParsed.Upserted != 0 {
		t.Fatalf("unexpected dryRun response: %+v", dryParsed)
	}

	bulkRes := doReq(t, router, "POST", "/v1/core/units/bulk", "owner-tok", tid, "", map[string]any{
		"dryRun": false,
		"units": []map[string]any{
			{"block_tower": "A", "floor": "4", "unit_code": "A-401", "name": "Flat A-401", "unit_type": "flat", "occupancy_mode": "owner"},
			{"block_tower": "A", "floor": "4", "unit_code": "A-402", "name": "Flat A-402", "unit_type": "flat", "occupancy_mode": "owner"},
			{"block_tower": "A", "floor": "4", "unit_code": "A-403", "name": "Flat A-403", "unit_type": "flat", "occupancy_mode": "vacant"},
		},
	})
	if bulkRes.Code != http.StatusOK {
		t.Fatalf("bulk upsert failed: %d %s", bulkRes.Code, bulkRes.Body.String())
	}
	var bulkParsed core.BulkUnitsResponse
	_ = json.Unmarshal(bulkRes.Body.Bytes(), &bulkParsed)
	if bulkParsed.Upserted != 3 {
		t.Fatalf("expected 3 upserted units, got %d", bulkParsed.Upserted)
	}

	// Download xlsx template & import CSV
	tplRes := doReq(t, router, "GET", "/v1/core/units/template", "owner-tok", tid, "", nil)
	if tplRes.Code != http.StatusOK || !strings.Contains(tplRes.Header().Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("expected xlsx template, got %d %s", tplRes.Code, tplRes.Header().Get("Content-Type"))
	}
	var mbuf bytes.Buffer
	mw := multipart.NewWriter(&mbuf)
	fw, _ := mw.CreateFormFile("file", "units.csv")
	_, _ = fw.Write([]byte("block_tower,floor,unit_code,name,unit_type,occupancy_mode\nB,1,B-101,Flat B-101,flat,owner\n"))
	_ = mw.Close()
	impReq := httptest.NewRequest("POST", "/v1/core/units/import", &mbuf)
	impReq.Header.Set("Authorization", "Bearer owner-tok")
	impReq.Header.Set("X-Tenant-ID", tid)
	impReq.Header.Set("Content-Type", mw.FormDataContentType())
	impRec := httptest.NewRecorder()
	router.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("csv import failed: %d %s", impRec.Code, impRec.Body.String())
	}

	var unitA401, unitA402, unitA403 core.Unit
	for _, u := range bulkParsed.Units {
		switch u.UnitCode {
		case "A-401":
			unitA401 = u
		case "A-402":
			unitA402 = u
		case "A-403":
			unitA403 = u
		}
	}

	// 3. Role delegation & occupancy-aware routing
	// Tenant owner assigns member_admin to A-402
	if res := doReq(t, router, "PUT", "/v1/core/units/"+unitA402.UnitID.String()+"/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "madmin@society.in", "user_name": "Flat Owner", "role": "member_admin",
	}); res.Code != http.StatusOK {
		t.Fatalf("assign member_admin: %d %s", res.Code, res.Body.String())
	}
	// member_admin assigns member and switches occupancy_mode to tenant + assigns tenant_admin
	if res := doReq(t, router, "PUT", "/v1/core/units/"+unitA402.UnitID.String()+"/memberships", "member-admin-tok", tid, "", map[string]any{
		"user_email": "member@society.in", "user_name": "Family Member", "role": "member",
	}); res.Code != http.StatusOK {
		t.Fatalf("member_admin assign member: %d %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "PATCH", "/v1/core/units/"+unitA402.UnitID.String(), "member-admin-tok", tid, "", map[string]any{
		"occupancy_mode": "tenant",
	}); res.Code != http.StatusOK {
		t.Fatalf("member_admin switch occupancy_mode: %d %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "PUT", "/v1/core/units/"+unitA402.UnitID.String()+"/memberships", "member-admin-tok", tid, "", map[string]any{
		"user_email": "tadmin@society.in", "user_name": "Primary Tenant", "role": "tenant_admin",
	}); res.Code != http.StatusOK {
		t.Fatalf("member_admin assign tenant_admin: %d %s", res.Code, res.Body.String())
	}
	// tenant_admin assigns tenant, but CANNOT assign member_admin (403)
	if res := doReq(t, router, "PUT", "/v1/core/units/"+unitA402.UnitID.String()+"/memberships", "tenant-admin-tok", tid, "", map[string]any{
		"user_email": "tenant@society.in", "user_name": "Roommate Tenant", "role": "tenant",
	}); res.Code != http.StatusOK {
		t.Fatalf("tenant_admin assign tenant: %d %s", res.Code, res.Body.String())
	}
	if res := doReq(t, router, "PUT", "/v1/core/units/"+unitA402.UnitID.String()+"/memberships", "tenant-admin-tok", tid, "", map[string]any{
		"user_email": "other@society.in", "user_name": "Other", "role": "member_admin",
	}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 tenant_admin assigning member_admin, got %d", res.Code)
	}

	// Verify rental routing: A-402 in tenant mode notifies ONLY tenant_admin + tenant
	recips, err := coreSvc.ResolveUnitApprovalRecipients(context.Background(), tenant.TenantID, unitA402.UnitID)
	if err != nil || len(recips) != 2 {
		t.Fatalf("expected 2 tenant recipients, got %+v err=%v", recips, err)
	}
	for _, r := range recips {
		if r.Role != "tenant_admin" && r.Role != "tenant" {
			t.Fatalf("unexpected non-tenant recipient %+v in tenant occupancy_mode", r)
		}
	}

	// 4. Dual Gate QR (Static + Rotating Dynamic + 60s grace window) + Step 1 Geofence & OTP Anti-Spam
	latVal, lngVal := 19.0822, 72.8417
	radVal := 200
	siteRes := doReq(t, router, "POST", "/api/v1/gate/sites", "owner-tok", tid, "", map[string]any{
		"name": "Main Campus", "code": "MAIN", "latitude": latVal, "longitude": lngVal, "geofence_radius_m": radVal,
	})
	var site gate.Site
	_ = json.Unmarshal(siteRes.Body.Bytes(), &site)

	gateRes := doReq(t, router, "POST", "/api/v1/gate/gates", "owner-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "name": "North Gate", "code": "NG1", "qr_mode": "both", "static_requires_pin": true,
	})
	var g gate.Gate
	_ = json.Unmarshal(gateRes.Body.Bytes(), &g)

	qrRes := doReq(t, router, "GET", "/v1/gate/gates/"+g.GateID.String()+"/qr-token", "guard-tok", tid, "", nil)
	if qrRes.Code != http.StatusOK {
		t.Fatalf("get qr-token: %d %s", qrRes.Code, qrRes.Body.String())
	}
	var qr gate.GateQRTokenResponse
	_ = json.Unmarshal(qrRes.Body.Bytes(), &qr)
	if qr.DynamicToken == "" || qr.StaticQRToken == "" || len(qr.RotatingPIN) != 4 {
		t.Fatalf("unexpected qr token response: %+v", qr)
	}

	// Public scan works with dynamic token and NEVER exposes units or resident PII before OTP+GPS verification
	scanRes := doReq(t, router, "GET", "/v1/public/gate/scan?token="+qr.DynamicToken, "", "", "", nil)
	if scanRes.Code != http.StatusOK || strings.Contains(scanRes.Body.String(), "tenant@society.in") || strings.Contains(scanRes.Body.String(), `"units"`) || strings.Contains(scanRes.Body.String(), "A-402") {
		t.Fatalf("unexpected public scan (must hide units/PII): %d %s", scanRes.Code, scanRes.Body.String())
	}
	var scanParsed gate.PublicScanResponse
	_ = json.Unmarshal(scanRes.Body.Bytes(), &scanParsed)
	if !scanParsed.GeofenceRequired || scanParsed.GeofenceRadiusM != 200 {
		t.Fatalf("expected geofence_required=true and radius=200, got %+v", scanParsed)
	}

	// Advance clock by 60s (1 bucket): previous dynamic token still valid in 60s grace window!
	now = now.Add(60 * time.Second)
	if graceRes := doReq(t, router, "GET", "/v1/public/gate/scan?token="+qr.DynamicToken, "", "", "", nil); graceRes.Code != http.StatusOK {
		t.Fatalf("expected dynamic token grace window to accept previous 60s bucket, got %d", graceRes.Code)
	}
	// Advance another 70s (2+ buckets old): dynamic token rejected as expired
	now = now.Add(70 * time.Second)
	if expRes := doReq(t, router, "GET", "/v1/public/gate/scan?token="+qr.DynamicToken, "", "", "", nil); expRes.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on expired dynamic token, got %d", expRes.Code)
	}

	// Refresh QR token at new time
	qrRes = doReq(t, router, "GET", "/v1/gate/gates/"+g.GateID.String()+"/qr-token", "guard-tok", tid, "", nil)
	_ = json.Unmarshal(qrRes.Body.Bytes(), &qr)

	// Step 1 anti-spam checks:
	// - otp/request missing location -> 403 location_required
	if noLocRes := doReq(t, router, "POST", "/v1/public/gate/otp/request", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233",
	}); noLocRes.Code != http.StatusForbidden {
		t.Fatalf("expected 403 location_required on otp/request without GPS, got %d %s", noLocRes.Code, noLocRes.Body.String())
	}
	// - otp/request outside geofence (~1.1km north) -> 403 outside_gate_geofence
	if farRes := doReq(t, router, "POST", "/v1/public/gate/otp/request", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233", "latitude": 19.0922, "longitude": 72.8417, "accuracy_m": 15,
	}); farRes.Code != http.StatusForbidden {
		t.Fatalf("expected 403 outside_gate_geofence on otp/request far from gate, got %d %s", farRes.Code, farRes.Body.String())
	}
	// - requests without visitor_session_token -> 401 visitor_session_required
	if bypassRes := doReq(t, router, "POST", "/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.DynamicToken, "unit_id": unitA402.UnitID, "visitor_name": "Bypass", "visitor_mobile": "+919811122233", "pass_type": "visitor",
		"latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	}); bypassRes.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 bypassing Step 1 visitor_session_token, got %d %s", bypassRes.Code, bypassRes.Body.String())
	}

	// - otp/request inside geofence succeeds
	otpReqRes := doReq(t, router, "POST", "/v1/public/gate/otp/request", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233", "latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 12,
	})
	if otpReqRes.Code != http.StatusOK {
		t.Fatalf("otp/request inside geofence failed: %d %s", otpReqRes.Code, otpReqRes.Body.String())
	}
	// - otp/verify with invalid OTP returns 401 (does NOT return units)
	if badOtpRes := doReq(t, router, "POST", "/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233", "otp": "000000", "latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 12,
	}); badOtpRes.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong OTP, got %d %s", badOtpRes.Code, badOtpRes.Body.String())
	}
	// - otp/verify with 121212 inside geofence returns visitor_session_token + active non-vacant units ONLY
	otpVerRes := doReq(t, router, "POST", "/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233", "otp": "121212", "latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 12,
	})
	if otpVerRes.Code != http.StatusOK {
		t.Fatalf("otp/verify inside geofence failed: %d %s", otpVerRes.Code, otpVerRes.Body.String())
	}
	var otpVer gate.PublicOTPVerifyResponse
	_ = json.Unmarshal(otpVerRes.Body.Bytes(), &otpVer)
	if otpVer.VisitorSessionToken == "" || otpVer.IsReturningVisitor || len(otpVer.Units) != 3 {
		t.Fatalf("expected visitor_session_token + 3 non-vacant units (excluding vacant A-403), got %+v", otpVer)
	}
	for _, u := range otpVer.Units {
		if u.UnitCode == "A-403" || u.OccupancyMode == "vacant" {
			t.Fatalf("expected vacant unit A-403 to be excluded, got %+v", u)
		}
	}

	// Vacant unit A-403 still rejects visitor request if forced directly by UUID
	vacRes := doReq(t, router, "POST", "/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.DynamicToken, "visitor_session_token": otpVer.VisitorSessionToken, "unit_id": unitA403.UnitID,
		"visitor_name": "Courier", "visitor_mobile": "+919811122233", "pass_type": "delivery",
		"latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	})
	if vacRes.Code != http.StatusConflict {
		t.Fatalf("expected 409 on vacant unit, got %d %s", vacRes.Code, vacRes.Body.String())
	}

	// Requests missing GPS fail with 403 location_required
	if reqNoLoc := doReq(t, router, "POST", "/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "visitor_session_token": otpVer.VisitorSessionToken, "gate_pin": qr.RotatingPIN, "unit_id": unitA402.UnitID,
		"visitor_name": "Ramesh Plumber", "visitor_mobile": "+919811122233", "pass_type": "contractor", "purpose": "Sink repair",
	}); reqNoLoc.Code != http.StatusForbidden {
		t.Fatalf("expected 403 location_required on requests without GPS, got %d", reqNoLoc.Code)
	}

	// 5. Public Visitor QR Request -> 60s timeout -> Manual Approval after phone call -> Guest stays isVerified=false
	reqRes := doReq(t, router, "POST", "/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "visitor_session_token": otpVer.VisitorSessionToken, "gate_pin": qr.RotatingPIN, "unit_id": unitA402.UnitID,
		"visitor_name": "Ramesh Plumber", "visitor_mobile": "+919811122233", "pass_type": "contractor", "purpose": "Sink repair",
		"latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	})
	if reqRes.Code != http.StatusCreated {
		t.Fatalf("public gate request failed: %d %s", reqRes.Code, reqRes.Body.String())
	}
	var pubReq gate.PublicGateRequestResponse
	_ = json.Unmarshal(reqRes.Body.Bytes(), &pubReq)

	// Verify walk-in guest user in core.users has is_verified == false
	guestUser, err := coreRepo.GetUserByMobile(context.Background(), "+919811122233")
	if err != nil || guestUser.IsVerified || guestUser.AccountType != "guest" {
		t.Fatalf("expected guest user with isVerified=false, got %+v err=%v", guestUser, err)
	}

	// Returning visitor calling otp/verify gets existing_name + is_returning_visitor=true while staying isVerified=false
	retOtpRes := doReq(t, router, "POST", "/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": qr.StaticQRToken, "mobile": "+919811122233", "otp": "121212", "latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	})
	if retOtpRes.Code != http.StatusOK {
		t.Fatalf("returning visitor otp/verify failed: %d %s", retOtpRes.Code, retOtpRes.Body.String())
	}
	var retOtp gate.PublicOTPVerifyResponse
	_ = json.Unmarshal(retOtpRes.Body.Bytes(), &retOtp)
	if !retOtp.IsReturningVisitor || retOtp.ExistingName != "Ramesh Plumber" {
		t.Fatalf("expected returning visitor prefill Ramesh Plumber, got %+v", retOtp)
	}

	// Advance clock by 65s -> poll status transitions to timed_out with fallback_action
	now = now.Add(65 * time.Second)
	stRes := doReq(t, router, "GET", "/v1/public/gate/requests/"+pubReq.PassID.String()+"/status?poll_token="+pubReq.PollToken, "", "", "", nil)
	if stRes.Code != http.StatusOK {
		t.Fatalf("status poll failed: %d", stRes.Code)
	}
	var st gate.PublicRequestStatusResponse
	_ = json.Unmarshal(stRes.Body.Bytes(), &st)
	if st.Status != "timed_out" || st.FallbackAction != "call_member_for_manual_allow" {
		t.Fatalf("expected timed_out + call_member_for_manual_allow, got %+v", st)
	}

	// Owner (member_admin) CANNOT decide for tenant-occupied unit A-402 (403)
	if res := doReq(t, router, "POST", "/v1/gate/passes/"+pubReq.PassID.String()+"/decide", "member-admin-tok", tid, "", map[string]any{
		"decision": "approve",
	}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 member_admin deciding on tenant unit, got %d", res.Code)
	}

	// Tenant approves timed_out pass manually after phone call -> succeeds! Second tenant rejecting gets 409!
	dec1 := doReq(t, router, "POST", "/v1/gate/passes/"+pubReq.PassID.String()+"/decide", "tenant-admin-tok", tid, "", map[string]any{
		"decision": "approve", "notes": "Spoke on phone",
	})
	if dec1.Code != http.StatusOK {
		t.Fatalf("manual decide after timeout failed: %d %s", dec1.Code, dec1.Body.String())
	}
	dec2 := doReq(t, router, "POST", "/v1/gate/passes/"+pubReq.PassID.String()+"/decide", "tenant-tok", tid, "", map[string]any{
		"decision": "reject",
	})
	if dec2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on second concurrent/follow-up decide, got %d %s", dec2.Code, dec2.Body.String())
	}

	// Visitor poll now sees approved!
	stRes2 := doReq(t, router, "GET", "/v1/public/gate/requests/"+pubReq.PassID.String()+"/status?poll_token="+pubReq.PollToken, "", "", "", nil)
	var st2 gate.PublicRequestStatusResponse
	_ = json.Unmarshal(stRes2.Body.Bytes(), &st2)
	if st2.Status != "approved" || st2.PassCode == "" {
		t.Fatalf("expected approved with pass_code after manual decide, got %+v", st2)
	}

	// 6. 6-Digit Pre-Approved Code + single-use consumption
	preRes := doReq(t, router, "POST", "/v1/gate/passes/preapprove", "tenant-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "unit_id": unitA402.UnitID, "visitor_name": "Swiggy Delivery", "pass_type": "delivery", "ttl_minutes": 120,
	})
	if preRes.Code != http.StatusCreated {
		t.Fatalf("preapprove failed: %d %s", preRes.Code, preRes.Body.String())
	}
	var prePass gate.Pass
	_ = json.Unmarshal(preRes.Body.Bytes(), &prePass)
	if len(prePass.PassCode) != 6 || prePass.EntryMode != "preapproved_code" {
		t.Fatalf("expected 6-digit preapproved_code, got %+v", prePass)
	}

	// Refresh QR token and redeem code publicly
	qrRes = doReq(t, router, "GET", "/v1/gate/gates/"+g.GateID.String()+"/qr-token", "guard-tok", tid, "", nil)
	_ = json.Unmarshal(qrRes.Body.Bytes(), &qr)
	redRes := doReq(t, router, "POST", "/v1/public/gate/redeem-code", "", "", "", map[string]any{
		"token": qr.DynamicToken, "code": prePass.PassCode,
	})
	if redRes.Code != http.StatusOK {
		t.Fatalf("redeem code failed: %d %s", redRes.Code, redRes.Body.String())
	}
	// Second redemption of single-use code fails (409)
	if red2 := doReq(t, router, "POST", "/v1/public/gate/redeem-code", "", "", "", map[string]any{
		"token": qr.DynamicToken, "code": prePass.PassCode,
	}); red2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on second single-use redemption, got %d", red2.Code)
	}

	// 7. Frequent Staff multi-unit pass + guard verify-code check-in
	staffRes := doReq(t, router, "POST", "/v1/gate/passes/frequent-staff", "owner-tok", tid, "", map[string]any{
		"site_id":        site.SiteID,
		"unit_ids":       []uuid.UUID{unitA401.UnitID, unitA402.UnitID},
		"visitor_name":   "Sunita Maid",
		"visitor_mobile": "+919822233344",
		"pass_type":      "staff",
		"schedule":       map[string]any{"days": []int{0, 1, 2, 3, 4, 5, 6}, "start": "00:00", "end": "23:59"},
	})
	if staffRes.Code != http.StatusCreated {
		t.Fatalf("frequent-staff failed: %d %s", staffRes.Code, staffRes.Body.String())
	}
	var staffBody struct {
		Pass  gate.Pass       `json:"pass"`
		Units []gate.PassUnit `json:"units"`
	}
	_ = json.Unmarshal(staffRes.Body.Bytes(), &staffBody)
	if len(staffBody.Units) != 2 || len(staffBody.Pass.PassCode) != 6 {
		t.Fatalf("expected 2 linked units and 6-digit code, got %+v", staffBody)
	}
	// Guard checks in twice on reusable pass
	for i := 0; i < 2; i++ {
		vRes := doReq(t, router, "POST", "/v1/gate/passes/verify-code", "guard-tok", tid, "", map[string]any{
			"site_id": site.SiteID, "gate_id": g.GateID, "code": staffBody.Pass.PassCode, "check_in": true,
		})
		if vRes.Code != http.StatusOK {
			t.Fatalf("frequent staff verify-code #%d failed: %d %s", i+1, vRes.Code, vRes.Body.String())
		}
	}

	// 8. Rate-limit guard verify-code after 5 failed attempts
	for i := 0; i < 5; i++ {
		failRes := doReq(t, router, "POST", "/v1/gate/passes/verify-code", "guard-tok", tid, "", map[string]any{
			"site_id": site.SiteID, "code": "000000", "check_in": true,
		})
		if failRes.Code != http.StatusNotFound {
			t.Fatalf("expected 404 on wrong code attempt %d, got %d", i+1, failRes.Code)
		}
	}
	if blocked := doReq(t, router, "POST", "/v1/gate/passes/verify-code", "guard-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "code": "000000", "check_in": true,
	}); blocked.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 rate_limited after 5 failed attempts, got %d", blocked.Code)
	}

	// 9. Test Push Notification endpoint
	if pushRes := doReq(t, router, "POST", "/api/v1/core/push-subscriptions/test", "tenant-tok", tid, "", nil); pushRes.Code != http.StatusOK {
		t.Fatalf("expected 200 on push-subscriptions/test, got %d %s", pushRes.Code, pushRes.Body.String())
	} else {
		var tp core.TestPushNotificationResponse
		_ = json.Unmarshal(pushRes.Body.Bytes(), &tp)
		if !tp.SSEDelivered {
			t.Fatalf("expected sseDelivered=true in push test response, got %+v", tp)
		}
	}

	// 10. Strict Approval Isolation, Export Request Workflow, Geofence & Midnight Auto-Checkout
	// Configure site geofence (19.0822, 72.8417, 200m)
	latVal, lngVal = 19.0822, 72.8417
	radVal = 200
	if patchSite := doReq(t, router, "PATCH", "/api/v1/gate/sites/"+site.SiteID.String(), "owner-tok", tid, "", map[string]any{
		"latitude": latVal, "longitude": lngVal, "geofence_radius_m": radVal,
	}); patchSite.Code != http.StatusOK {
		t.Fatalf("patch site coordinates failed: %d %s", patchSite.Code, patchSite.Body.String())
	}

	// Create a new pending QR request for A-402 (after Step 1 OTP+GPS verification for returning/new visitor)
	qrRes = doReq(t, router, "GET", "/v1/gate/gates/"+g.GateID.String()+"/qr-token", "guard-tok", tid, "", nil)
	_ = json.Unmarshal(qrRes.Body.Bytes(), &qr)
	geoOtpVerRes := doReq(t, router, "POST", "/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": qr.DynamicToken, "mobile": "+919855566677", "otp": "121212", "latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	})
	if geoOtpVerRes.Code != http.StatusOK {
		t.Fatalf("otp/verify for geofence guest failed: %d %s", geoOtpVerRes.Code, geoOtpVerRes.Body.String())
	}
	var geoOtpVer gate.PublicOTPVerifyResponse
	_ = json.Unmarshal(geoOtpVerRes.Body.Bytes(), &geoOtpVer)

	geoReqRes := doReq(t, router, "POST", "/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.DynamicToken, "visitor_session_token": geoOtpVer.VisitorSessionToken, "unit_id": unitA402.UnitID,
		"visitor_name": "Geofence Guest", "visitor_mobile": "+919855566677", "pass_type": "visitor",
		"latitude": 19.0822, "longitude": 72.8417, "accuracy_m": 10,
	})
	if geoReqRes.Code != http.StatusCreated {
		t.Fatalf("create geofence test request failed: %d %s", geoReqRes.Code, geoReqRes.Body.String())
	}
	var geoPub gate.PublicGateRequestResponse
	_ = json.Unmarshal(geoReqRes.Body.Bytes(), &geoPub)

	// Super Admin and Society Owner CANNOT approve/reject (403 approval_restricted_to_occupants)
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+geoPub.PassID.String()+"/decide", "super-tok", tid, "", map[string]any{"decision": "approve"}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 super admin deciding pass, got %d", res.Code)
	}
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+geoPub.PassID.String()+"/decide", "owner-tok", tid, "", map[string]any{"decision": "approve"}); res.Code != http.StatusForbidden {
		t.Fatalf("expected 403 society owner deciding pass, got %d", res.Code)
	}

	// Super Admin sees read-only pass (can_decide == false), Tenant sees can_decide == true
	superGet := doReq(t, router, "GET", "/api/v1/gate/passes/"+geoPub.PassID.String(), "super-tok", tid, "", nil)
	var superPass gate.Pass
	_ = json.Unmarshal(superGet.Body.Bytes(), &superPass)
	if superPass.CanDecide {
		t.Fatalf("expected super admin can_decide=false")
	}
	tenGet := doReq(t, router, "GET", "/api/v1/gate/passes/"+geoPub.PassID.String(), "tenant-tok", tid, "", nil)
	var tenPass gate.Pass
	_ = json.Unmarshal(tenGet.Body.Bytes(), &tenPass)
	if !tenPass.CanDecide {
		t.Fatalf("expected active tenant can_decide=true")
	}

	// Tenant approves & guard checks in
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+geoPub.PassID.String()+"/decide", "tenant-tok", tid, "", map[string]any{"decision": "approve"}); res.Code != http.StatusOK {
		t.Fatalf("tenant decide failed: %d", res.Code)
	}
	if res := doReq(t, router, "POST", "/api/v1/gate/passes/"+geoPub.PassID.String()+"/check-in", "guard-tok", tid, "", map[string]any{"gate_id": g.GateID}); res.Code != http.StatusOK {
		t.Fatalf("guard check-in geofence pass failed: %d", res.Code)
	}

	// Geofence: noisy GPS (accuracy 150m > 100m) ignored
	pingNoisy := doReq(t, router, "POST", "/api/v1/public/gate/requests/"+geoPub.PassID.String()+"/location", "", "", "", map[string]any{
		"poll_token": geoPub.PollToken, "latitude": 19.1000, "longitude": 72.8600, "accuracy_m": 150,
	})
	var pRes gate.PublicLocationPingResponse
	_ = json.Unmarshal(pingNoisy.Body.Bytes(), &pRes)
	if !pRes.Ignored || pRes.AutoCheckedOut || pRes.OutsideGeofenceStrikes != 0 {
		t.Fatalf("expected noisy reading ignored without strike, got %+v", pRes)
	}
	// Strike 1 outside (~1.1km north) -> not checked out yet
	pingOut1 := doReq(t, router, "POST", "/api/v1/public/gate/requests/"+geoPub.PassID.String()+"/location", "", "", "", map[string]any{
		"poll_token": geoPub.PollToken, "latitude": 19.0922, "longitude": 72.8417, "accuracy_m": 15,
	})
	_ = json.Unmarshal(pingOut1.Body.Bytes(), &pRes)
	if pRes.AutoCheckedOut || pRes.OutsideGeofenceStrikes != 1 {
		t.Fatalf("expected 1 outside strike without checkout, got %+v", pRes)
	}
	// Back inside resets strike to 0
	pingIn := doReq(t, router, "POST", "/api/v1/public/gate/requests/"+geoPub.PassID.String()+"/location", "", "", "", map[string]any{
		"poll_token": geoPub.PollToken, "latitude": 19.0823, "longitude": 72.8418, "accuracy_m": 10,
	})
	_ = json.Unmarshal(pingIn.Body.Bytes(), &pRes)
	if pRes.AutoCheckedOut || pRes.OutsideGeofenceStrikes != 0 {
		t.Fatalf("expected strike reset inside radius, got %+v", pRes)
	}
	// 2 consecutive accurate outside readings -> auto_checked_out == true!
	_ = doReq(t, router, "POST", "/api/v1/public/gate/requests/"+geoPub.PassID.String()+"/location", "", "", "", map[string]any{
		"poll_token": geoPub.PollToken, "latitude": 19.0922, "longitude": 72.8417, "accuracy_m": 15,
	})
	pingOut2 := doReq(t, router, "POST", "/api/v1/public/gate/requests/"+geoPub.PassID.String()+"/location", "", "", "", map[string]any{
		"poll_token": geoPub.PollToken, "latitude": 19.0925, "longitude": 72.8417, "accuracy_m": 12,
	})
	_ = json.Unmarshal(pingOut2.Body.Bytes(), &pRes)
	if !pRes.AutoCheckedOut || pRes.Status != "checked_out" {
		t.Fatalf("expected auto_checked_out=true after 2 outside readings, got %+v", pRes)
	}

	// Society Owner Export Request + Super Admin CSV Fulfillment
	if directRes := doReq(t, router, "GET", "/api/v1/gate/passes", "owner-tok", tid, "", nil); directRes.Code != http.StatusForbidden {
		t.Fatalf("expected 403 society owner direct pass listing, got %d", directRes.Code)
	}
	todayStr := now.In(time.FixedZone("IST", 5*3600+30*60)).Format("2006-01-02")
	expCreate := doReq(t, router, "POST", "/api/v1/gate/export-requests", "owner-tok", tid, "", map[string]any{
		"from_date": todayStr, "to_date": todayStr, "reason": "Quarterly audit compliance",
	})
	if expCreate.Code != http.StatusCreated {
		t.Fatalf("create export request failed: %d %s", expCreate.Code, expCreate.Body.String())
	}
	var expReq gate.DataExportRequest
	_ = json.Unmarshal(expCreate.Body.Bytes(), &expReq)

	// Non-super admin blocked from admin export endpoints
	if forb := doReq(t, router, "GET", "/api/v1/admin/gate-export-requests", "owner-tok", "", "", nil); forb.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on admin export list for non-super, got %d", forb.Code)
	}
	dlRes := doReq(t, router, "GET", "/api/v1/admin/gate-export-requests/"+expReq.RequestID.String()+"/download", "super-tok", "", "", nil)
	if dlRes.Code != http.StatusOK || !strings.Contains(dlRes.Body.String(), "checkout_reason") || !strings.Contains(dlRes.Body.String(), "auto_geofence") {
		t.Fatalf("expected CSV with auto_geofence row, got %d %s", dlRes.Code, dlRes.Body.String())
	}

	// 11. Workspace Address & GPS Location Update + Site & POS Outlet Auto-Inheritance
	patchTenant := doReq(t, router, "PATCH", "/api/v1/core/tenants/current", "owner-tok", tid, "", map[string]any{
		"address_line1": "Pratap CHS, Vakola", "city": "Mumbai", "state": "Maharashtra", "pincode": "400055",
		"latitude": 19.077444, "longitude": 72.848778, "geofence_radius_m": 300,
	})
	if patchTenant.Code != http.StatusOK {
		t.Fatalf("patch current tenant failed: %d %s", patchTenant.Code, patchTenant.Body.String())
	}
	var updatedTenant core.Tenant
	_ = json.Unmarshal(patchTenant.Body.Bytes(), &updatedTenant)
	if updatedTenant.Latitude == nil || *updatedTenant.Latitude != 19.077444 || updatedTenant.GeofenceRadiusM != 300 {
		t.Fatalf("expected updated tenant location/radius, got %+v", updatedTenant)
	}

	// Create Gate Site without address/coords -> inherits from tenant
	inhSiteRes := doReq(t, router, "POST", "/api/v1/gate/sites", "owner-tok", tid, "", map[string]any{
		"name": "East Wing", "code": "EAST",
	})
	if inhSiteRes.Code != http.StatusCreated {
		t.Fatalf("create inherited site failed: %d %s", inhSiteRes.Code, inhSiteRes.Body.String())
	}
	var inhSite gate.Site
	_ = json.Unmarshal(inhSiteRes.Body.Bytes(), &inhSite)
	if inhSite.Address == nil || !strings.Contains(*inhSite.Address, "Mumbai") || inhSite.Latitude == nil || *inhSite.Latitude != 19.077444 || inhSite.GeofenceRadiusM != 300 {
		t.Fatalf("expected site to inherit tenant address/coords/radius, got %+v", inhSite)
	}

	// Enable POS module via Admin and verify Outlet inherits tenant address
	_ = doReq(t, router, "PUT", "/v1/admin/tenants/"+tid+"/modules/pos", "super-tok", "", "", map[string]any{"is_enabled": true})
	outRes := doReq(t, router, "POST", "/api/v1/pos/outlets", "owner-tok", tid, "", map[string]any{
		"name": "Bistro", "code": "BST",
	})
	if outRes.Code != http.StatusCreated {
		t.Fatalf("create inherited outlet failed: %d %s", outRes.Code, outRes.Body.String())
	}
	var inhOutlet pos.Outlet
	_ = json.Unmarshal(outRes.Body.Bytes(), &inhOutlet)
	if inhOutlet.Address == nil || !strings.Contains(*inhOutlet.Address, "Mumbai") {
		t.Fatalf("expected outlet to inherit tenant address, got %+v", inhOutlet)
	}
}

func TestPostmanCollectionV3YAML(t *testing.T) {
	postmanRoot := filepath.Join("..", "..", "..", "postman")
	colRoot := filepath.Join(postmanRoot, "collections", "Project X API")
	envPath := filepath.Join(postmanRoot, "environments", "Project X - Local.environment.yaml")
	manifestPath := filepath.Join(postmanRoot, ".postman", "resources.yaml")

	var defCount, reqCount int
	err := filepath.WalkDir(postmanRoot, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".json") {
			t.Fatalf("unexpected legacy Postman JSON file %s; Postman Local Mode requires v3 YAML", path)
		}
		if d.Name() == "definition.yaml" {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content := string(data)
			if !strings.Contains(content, "$kind: collection") {
				t.Fatalf("%s missing '$kind: collection'", path)
			}
			defCount++
		} else if strings.HasSuffix(d.Name(), ".request.yaml") {
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			content := string(data)
			for _, required := range []string{"$kind: http-request", "url:", "method:", "order:"} {
				if !strings.Contains(content, required) {
					t.Fatalf("%s missing %q", path, required)
				}
			}
			reqCount++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", postmanRoot, err)
	}
	if _, err := os.Stat(filepath.Join(colRoot, ".resources", "definition.yaml")); err != nil {
		t.Fatalf("missing root collection definition.yaml: %v", err)
	}
	if defCount < 2 || reqCount == 0 {
		t.Fatalf("expected v3 YAML definitions and requests under %s, got defs=%d reqs=%d", colRoot, defCount, reqCount)
	}

	envData, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatalf("read %s: %v", envPath, err)
	}
	envContent := string(envData)
	for _, required := range []string{"name: Project X - Local", "values:", "_postman_variable_scope: environment"} {
		if !strings.Contains(envContent, required) {
			t.Fatalf("%s missing %q", envPath, required)
		}
	}

	manifestData, err := os.ReadFile(manifestPath)
	if err != nil {
		t.Fatalf("read %s: %v", manifestPath, err)
	}
	if strings.Contains(string(manifestData), ".json") {
		t.Fatalf("%s still references legacy .json files", manifestPath)
	}
}

func doMultipartPhotoReq(t *testing.T, router http.Handler, method, path, bearer, tenantID, fieldName, filename string, fileData []byte, fields map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	part, err := mw.CreateFormFile(fieldName, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(fileData); err != nil {
		t.Fatalf("write file data: %v", err)
	}
	_ = mw.Close()

	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if tenantID != "" {
		req.Header.Set("X-Tenant-ID", tenantID)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestGatePilotPolishFlows(t *testing.T) {
	coreRepo := newMemCore()
	coreSvc := core.NewService(coreRepo)
	sseHub := core.NewSSEHub()
	coreSvc.SetPushDispatchers(sseHub, nil)
	gateSvc := gate.NewService(newMemGate(), coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)
	gateSvc.SetAuditLogger(coreSvc)
	gateSvc.SetNotifier(sseHub, sseHub)
	memStore := newMemStorage()
	gateSvc.SetStorage(memStore)
	posSvc := pos.NewService(newMemPOS(), coreSvc)

	now := time.Now().UTC()
	gateSvc.SetNowFunc(func() time.Time { return now })

	verifier := &stubVerifier{
		users: map[string]middleware.AuthClaims{
			"super-tok":        {AuthUserID: uuid.New(), Email: "super@platform.in", Name: "Platform Super", Verified: true},
			"owner-tok":        {AuthUserID: uuid.New(), Email: "owner@society.in", Name: "Society Owner", Verified: true},
			"member-admin-tok": {AuthUserID: uuid.New(), Email: "madmin@society.in", Name: "Flat Owner", Verified: true},
			"tenant-admin-tok": {AuthUserID: uuid.New(), Email: "tadmin@society.in", Name: "Primary Tenant", Verified: true},
			"joiner-tok":       {AuthUserID: uuid.New(), Email: "joiner@society.in", Name: "New Joiner", Verified: true},
			"joiner2-tok":      {AuthUserID: uuid.New(), Email: "joiner2@society.in", Name: "Second Joiner", Verified: true},
			"guard-tok":        {AuthUserID: uuid.New(), Phone: "+919911223345", Name: "Shift Guard", Verified: true},
		},
	}

	router := server.NewRouter(server.Dependencies{
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins:   []string{"http://localhost:5173"},
		TokenVerifier: verifier,
		CoreService:   coreSvc,
		GateService:   gateSvc,
		POSService:    posSvc,
	})

	// Setup workspace, Super Admin, Unit, Site, Gate, Guard
	superMe := doReq(t, router, "GET", "/v1/me", "super-tok", "", "", nil)
	var superBoot core.BootstrapResponse
	_ = json.Unmarshal(superMe.Body.Bytes(), &superBoot)
	_, _ = coreRepo.GrantPlatformAdmin(context.Background(), superBoot.User.UserID, superBoot.User.UserID, nil)

	res := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name": "Pilot Society", "modules": []string{"gate"},
	})
	if res.Code != http.StatusCreated {
		t.Fatalf("create tenant: %d %s", res.Code, res.Body.String())
	}
	var tenant core.Tenant
	_ = json.Unmarshal(res.Body.Bytes(), &tenant)
	tid := tenant.TenantID.String()

	for _, tok := range []string{"member-admin-tok", "tenant-admin-tok", "joiner-tok", "joiner2-tok", "guard-tok"} {
		_ = doReq(t, router, "GET", "/v1/me", tok, "", "", nil)
	}
	_ = doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_mobile": "+919911223345", "user_name": "Shift Guard", "role": "guard",
	})

	bulkRes := doReq(t, router, "POST", "/v1/core/units/bulk", "owner-tok", tid, "", map[string]any{
		"dryRun": false,
		"units": []map[string]any{
			{"block_tower": "A", "floor": "1", "unit_code": "A-101", "name": "Flat A-101", "unit_type": "flat", "occupancy_mode": "owner"},
		},
	})
	var bulkParsed core.BulkUnitsResponse
	_ = json.Unmarshal(bulkRes.Body.Bytes(), &bulkParsed)
	unitID := bulkParsed.Units[0].UnitID.String()

	// Assign member_admin & tenant_admin
	if r := doReq(t, router, "PUT", "/v1/core/units/"+unitID+"/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "madmin@society.in", "user_name": "Flat Owner", "role": "member_admin", "can_approve": true,
	}); r.Code != http.StatusOK {
		t.Fatalf("assign member_admin: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(t, router, "PUT", "/v1/core/units/"+unitID+"/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "tadmin@society.in", "user_name": "Primary Tenant", "role": "tenant_admin", "can_approve": true,
	}); r.Code != http.StatusOK {
		t.Fatalf("assign tenant_admin: %d %s", r.Code, r.Body.String())
	}

	// 1. Unit Invite Role Delegation & Single-Use Atomic Redemption
	badDelegation := doReq(t, router, "POST", "/api/v1/core/units/"+unitID+"/invites", "member-admin-tok", tid, "", map[string]any{
		"role": "member_admin", "max_uses": 1, "expires_in_hours": 24,
	})
	if badDelegation.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when member_admin tries to invite member_admin, got %d %s", badDelegation.Code, badDelegation.Body.String())
	}
	badTenantDelegation := doReq(t, router, "POST", "/api/v1/core/units/"+unitID+"/invites", "tenant-admin-tok", tid, "", map[string]any{
		"role": "member", "max_uses": 1, "expires_in_hours": 24,
	})
	if badTenantDelegation.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when tenant_admin tries to invite member, got %d %s", badTenantDelegation.Code, badTenantDelegation.Body.String())
	}

	invRes := doReq(t, router, "POST", "/api/v1/core/units/"+unitID+"/invites", "member-admin-tok", tid, "", map[string]any{
		"role": "member", "max_uses": 1, "expires_in_hours": 24,
	})
	if invRes.Code != http.StatusCreated {
		t.Fatalf("create unit invite: %d %s", invRes.Code, invRes.Body.String())
	}
	var inv core.UnitInvite
	_ = json.Unmarshal(invRes.Body.Bytes(), &inv)

	// Public preview without auth
	pubInv := doReq(t, router, "GET", "/api/v1/public/invites/"+inv.InviteCode, "", "", "", nil)
	if pubInv.Code != http.StatusOK || !strings.Contains(pubInv.Body.String(), "A-101") {
		t.Fatalf("public invite preview failed: %d %s", pubInv.Code, pubInv.Body.String())
	}

	// Redeem once succeeds, second time returns 409 exhausted
	redeem1 := doReq(t, router, "POST", "/api/v1/core/invites/"+inv.InviteCode+"/redeem", "joiner-tok", "", "", nil)
	if redeem1.Code != http.StatusOK {
		t.Fatalf("redeem invite 1 failed: %d %s", redeem1.Code, redeem1.Body.String())
	}
	redeem2 := doReq(t, router, "POST", "/api/v1/core/invites/"+inv.InviteCode+"/redeem", "joiner2-tok", "", "", nil)
	if redeem2.Code != http.StatusConflict {
		t.Fatalf("expected 409 on exhausted invite, got %d %s", redeem2.Code, redeem2.Body.String())
	}

	// Create and revoke invite -> public preview fails 410/404
	inv2Res := doReq(t, router, "POST", "/api/v1/core/units/"+unitID+"/invites", "tenant-admin-tok", tid, "", map[string]any{
		"role": "tenant", "max_uses": 2, "expires_in_hours": 24,
	})
	var inv2 core.UnitInvite
	_ = json.Unmarshal(inv2Res.Body.Bytes(), &inv2)
	revRes := doReq(t, router, "DELETE", "/api/v1/core/invites/"+inv2.InviteID.String(), "owner-tok", tid, "", nil)
	if revRes.Code != http.StatusOK {
		t.Fatalf("revoke invite failed: %d %s", revRes.Code, revRes.Body.String())
	}
	revRedeem := doReq(t, router, "POST", "/api/v1/core/invites/"+inv2.InviteCode+"/redeem", "joiner2-tok", "", "", nil)
	if revRedeem.Code != http.StatusGone {
		t.Fatalf("expected 410 on revoked invite redeem, got %d %s", revRedeem.Code, revRedeem.Body.String())
	}

	// 2. Site + Gate + Visitor Photo MIME/Size Validation + Tenant Prefix + Summary Privacy
	siteRes := doReq(t, router, "POST", "/api/v1/gate/sites", "owner-tok", tid, "", map[string]any{
		"name": "Pilot Campus", "code": "PILOT", "latitude": 19.077444, "longitude": 72.848778, "geofence_radius_m": 250,
	})
	var site gate.Site
	_ = json.Unmarshal(siteRes.Body.Bytes(), &site)

	gateRes := doReq(t, router, "POST", "/api/v1/gate/gates", "owner-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "name": "North Gate", "code": "NG1", "qr_mode": "both",
	})
	var g gate.Gate
	_ = json.Unmarshal(gateRes.Body.Bytes(), &g)
	qrRes := doReq(t, router, "GET", "/v1/gate/gates/"+g.GateID.String()+"/qr-token", "guard-tok", tid, "", nil)
	var qr gate.GateQRTokenResponse
	_ = json.Unmarshal(qrRes.Body.Bytes(), &qr)

	otpRes := doReq(t, router, "POST", "/api/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": qr.DynamicToken, "mobile": "+919822334455", "otp": "121212",
		"latitude": 19.077444, "longitude": 72.848778, "accuracy_m": 15,
	})
	if otpRes.Code != http.StatusOK {
		t.Fatalf("otp verify failed: %d %s", otpRes.Code, otpRes.Body.String())
	}
	var otpBody gate.PublicOTPVerifyResponse
	_ = json.Unmarshal(otpRes.Body.Bytes(), &otpBody)

	// Reject non-JPEG/WEBP (PNG header)
	pngBytes := []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	badMime := doMultipartPhotoReq(t, router, "POST", "/api/v1/public/gate/requests/photo", "", "", "photo", "selfie.png", pngBytes, map[string]string{
		"visitor_session_token": otpBody.VisitorSessionToken,
	})
	if badMime.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on PNG upload, got %d %s", badMime.Code, badMime.Body.String())
	}

	// Accept valid JPEG bytes
	jpegBytes := []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01, 0xFF, 0xD9}
	okPhoto := doMultipartPhotoReq(t, router, "POST", "/api/v1/public/gate/requests/photo", "", "", "photo", "selfie.jpg", jpegBytes, map[string]string{
		"visitor_session_token": otpBody.VisitorSessionToken,
	})
	if okPhoto.Code != http.StatusCreated {
		t.Fatalf("expected 201 on JPEG upload, got %d %s", okPhoto.Code, okPhoto.Body.String())
	}
	var photoResp gate.PublicVisitorPhotoUploadResponse
	_ = json.Unmarshal(okPhoto.Body.Bytes(), &photoResp)
	if !strings.HasPrefix(photoResp.PhotoPath, tid+"/") {
		t.Fatalf("expected photo_path prefixed by tenant_id, got %q", photoResp.PhotoPath)
	}

	// Cross-tenant photo_path rejected with 403
	crossTenantReq := doReq(t, router, "POST", "/api/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.DynamicToken, "visitor_session_token": otpBody.VisitorSessionToken,
		"unit_id": unitID, "visitor_name": "Selfie Visitor", "visitor_mobile": "+919822334455",
		"pass_type": "visitor", "visitor_photo_path": uuid.NewString() + "/2026-12/bad.jpg",
		"latitude": 19.077444, "longitude": 72.848778, "accuracy_m": 15,
	})
	if crossTenantReq.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on cross-tenant visitor_photo_path, got %d %s", crossTenantReq.Code, crossTenantReq.Body.String())
	}

	// Valid request with selfie photo_path
	goodReq := doReq(t, router, "POST", "/api/v1/public/gate/requests", "", "", "", map[string]any{
		"token": qr.DynamicToken, "visitor_session_token": otpBody.VisitorSessionToken,
		"unit_id": unitID, "visitor_name": "Selfie Visitor", "visitor_mobile": "+919822334455",
		"pass_type": "visitor", "visitor_photo_path": photoResp.PhotoPath,
		"latitude": 19.077444, "longitude": 72.848778, "accuracy_m": 15,
	})
	if goodReq.Code != http.StatusCreated {
		t.Fatalf("submit gate request with photo failed: %d %s", goodReq.Code, goodReq.Body.String())
	}
	var pubCreated gate.PublicGateRequestResponse
	_ = json.Unmarshal(goodReq.Body.Bytes(), &pubCreated)

	// Resident /gate/my-passes sees signed visitor_photo_url
	myPasses := doReq(t, router, "GET", "/api/v1/gate/my-passes", "member-admin-tok", tid, "", nil)
	if myPasses.Code != http.StatusOK || !strings.Contains(myPasses.Body.String(), "visitor_photo_url") {
		t.Fatalf("expected signed visitor_photo_url in my-passes, got %d %s", myPasses.Code, myPasses.Body.String())
	}

	// Resident approves, Guard checks in
	_ = doReq(t, router, "POST", "/api/v1/gate/passes/"+pubCreated.PassID.String()+"/decide", "member-admin-tok", tid, "", map[string]any{
		"decision": "approve",
	})
	_ = doReq(t, router, "POST", "/api/v1/gate/passes/"+pubCreated.PassID.String()+"/check-in", "guard-tok", tid, "", map[string]any{
		"gate_id": g.GateID,
	})

	// 3. Guard Site Summary Privacy & Counters
	adminSum := doReq(t, router, "GET", "/api/v1/gate/sites/"+site.SiteID.String()+"/summary", "owner-tok", tid, "", nil)
	if adminSum.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when non-super Society Admin fetches site summary, got %d %s", adminSum.Code, adminSum.Body.String())
	}

	guardSum := doReq(t, router, "GET", "/api/v1/gate/sites/"+site.SiteID.String()+"/summary", "guard-tok", tid, "", nil)
	if guardSum.Code != http.StatusOK {
		t.Fatalf("expected 200 for guard site summary, got %d %s", guardSum.Code, guardSum.Body.String())
	}
	var summary gate.SiteSummaryResponse
	_ = json.Unmarshal(guardSum.Body.Bytes(), &summary)
	if summary.CurrentlyInsideCount != 1 || summary.TodayCheckinsCount != 1 || len(summary.CurrentlyInside) != 1 || summary.CurrentlyInside[0].VisitorPhotoURL == nil {
		t.Fatalf("unexpected site summary: %+v", summary)
	}

	superSum := doReq(t, router, "GET", "/api/v1/gate/sites/"+site.SiteID.String()+"/summary", "super-tok", tid, "", nil)
	if superSum.Code != http.StatusOK {
		t.Fatalf("expected 200 for Super Admin site summary, got %d %s", superSum.Code, superSum.Body.String())
	}
}

func TestPOSPilotPolishFlows(t *testing.T) {
	coreRepo := newMemCore()
	coreSvc := core.NewService(coreRepo)
	sseHub := core.NewSSEHub()
	gateSvc := gate.NewService(newMemGate(), coreSvc)
	posSvc := pos.NewService(newMemPOS(), coreSvc)
	posSvc.SetSSEHub(sseHub)

	verifier := &stubVerifier{
		users: map[string]middleware.AuthClaims{
			"owner-tok":   {AuthUserID: uuid.New(), Email: "pos-owner@bistro.in", Name: "Bistro Owner", Verified: true},
			"kitchen-tok": {AuthUserID: uuid.New(), Email: "chef@bistro.in", Name: "Head Chef", Verified: true},
			"cashier-tok": {AuthUserID: uuid.New(), Email: "cashier@bistro.in", Name: "Desk Cashier", Verified: true},
		},
	}

	router := server.NewRouter(server.Dependencies{
		Logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
		CORSOrigins:   []string{"http://localhost:5173"},
		TokenVerifier: verifier,
		CoreService:   coreSvc,
		GateService:   gateSvc,
		POSService:    posSvc,
	})

	tenRes := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name": "Bistro Pilot", "modules": []string{"pos"},
	})
	if tenRes.Code != http.StatusCreated {
		t.Fatalf("create tenant: %d %s", tenRes.Code, tenRes.Body.String())
	}
	var tenant core.Tenant
	_ = json.Unmarshal(tenRes.Body.Bytes(), &tenant)
	tid := tenant.TenantID.String()

	_ = doReq(t, router, "GET", "/v1/me", "kitchen-tok", "", "", nil)
	_ = doReq(t, router, "GET", "/v1/me", "cashier-tok", "", "", nil)
	if r := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "chef@bistro.in", "user_name": "Head Chef", "role": "kitchen",
	}); r.Code != http.StatusOK {
		t.Fatalf("assign kitchen role: %d %s", r.Code, r.Body.String())
	}
	if r := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
		"user_email": "cashier@bistro.in", "user_name": "Desk Cashier", "role": "cashier",
	}); r.Code != http.StatusOK {
		t.Fatalf("assign cashier role: %d %s", r.Code, r.Body.String())
	}

	outRes := doReq(t, router, "POST", "/api/v1/pos/outlets", "owner-tok", tid, "", map[string]any{
		"name": "Main Bistro", "code": "MAIN", "state_code": "27", "invoice_prefix": "BST",
	})
	var outlet pos.Outlet
	_ = json.Unmarshal(outRes.Body.Bytes(), &outlet)
	oid := outlet.OutletID.String()

	// 1. Create Tables & verify initial occupancy_status == free
	tRes := doReq(t, router, "POST", "/api/v1/pos/tables", "owner-tok", tid, "", map[string]any{
		"outlet_id": oid, "floor_section": "Main Hall", "table_code": "T1", "capacity": 4, "sort_order": 1,
	})
	if tRes.Code != http.StatusCreated {
		t.Fatalf("create table: %d %s", tRes.Code, tRes.Body.String())
	}
	var tbl pos.Table
	_ = json.Unmarshal(tRes.Body.Bytes(), &tbl)
	if tbl.OccupancyStatus != "free" {
		t.Fatalf("expected initial free status, got %s", tbl.OccupancyStatus)
	}

	// 2. Menu item with Half/Full variants & modifiers (integer paise math)
	itemRes := doReq(t, router, "POST", "/api/v1/pos/menu-items", "owner-tok", tid, "", map[string]any{
		"outlet_id": oid, "sku": "PNR-01", "name": "Paneer Tikka", "price_paise": 28000, "tax_rate_bps": 500,
		"variants": []map[string]any{
			{"code": "HALF", "label": "Half", "price_paise": 18000},
			{"code": "FULL", "label": "Full", "price_paise": 28000},
		},
		"modifier_groups": []map[string]any{
			{
				"name": "Add-ons", "max_select": 2,
				"options": []map[string]any{
					{"code": "EXTRA_CHEESE", "label": "Extra Cheese", "price_delta_paise": 4000},
					{"code": "JAIN", "label": "Jain", "price_delta_paise": 0},
				},
			},
		},
	})
	if itemRes.Code != http.StatusCreated {
		t.Fatalf("create menu item: %d %s", itemRes.Code, itemRes.Body.String())
	}
	var item pos.MenuItem
	_ = json.Unmarshal(itemRes.Body.Bytes(), &item)

	// 3. Create dine-in order on Table T1 with Half (18000) + Extra Cheese (4000) + Jain (0) = 22000 x 2 = 44000 subtotal + 2200 tax = 46200
	ordRes := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "idem-pos-t1", map[string]any{
		"outlet_id": oid, "order_type": "dine_in", "table_id": tbl.TableID,
		"items": []map[string]any{
			{"menu_item_id": item.ItemID, "quantity": 2, "variant_code": "HALF", "modifier_codes": []string{"EXTRA_CHEESE", "JAIN"}},
		},
	})
	if ordRes.Code != http.StatusCreated {
		t.Fatalf("create order: %d %s", ordRes.Code, ordRes.Body.String())
	}
	var ord pos.Order
	_ = json.Unmarshal(ordRes.Body.Bytes(), &ord)
	if ord.SubtotalPaise != 44000 || ord.TaxPaise != 2200 || ord.TotalPaise != 46200 {
		t.Fatalf("unexpected variant/modifier paise math: sub=%d tax=%d tot=%d", ord.SubtotalPaise, ord.TaxPaise, ord.TotalPaise)
	}
	if len(ord.Items) != 1 || ord.Items[0].ItemName != "Paneer Tikka (Half) + Extra Cheese + Jain" {
		t.Fatalf("unexpected formatted item snapshot: %+v", ord.Items)
	}

	// Duplicate active dine-in order on same table rejected (409)
	dupRes := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, "idem-pos-t1-dup", map[string]any{
		"outlet_id": oid, "order_type": "dine_in", "table_id": tbl.TableID,
		"items": []map[string]any{{"menu_item_id": item.ItemID, "quantity": 1}},
	})
	if dupRes.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate table order, got %d %s", dupRes.Code, dupRes.Body.String())
	}

	// Table status is now occupied
	tblList1 := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/tables", "cashier-tok", tid, "", nil)
	if !strings.Contains(tblList1.Body.String(), `"occupancy_status":"occupied"`) {
		t.Fatalf("expected occupied table status, got %s", tblList1.Body.String())
	}

	// KDS lists active KOT, kitchen marks ready -> table flips to ready
	kotsRes := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/kots", "kitchen-tok", tid, "", nil)
	if kotsRes.Code != http.StatusOK || !strings.Contains(kotsRes.Body.String(), ord.KOTs[0].KOTNumber) {
		t.Fatalf("list active kots failed: %d %s", kotsRes.Code, kotsRes.Body.String())
	}
	_ = doReq(t, router, "PATCH", "/api/v1/pos/kots/"+ord.KOTs[0].KOTID.String()+"/status", "kitchen-tok", tid, "", map[string]any{
		"status": "ready",
	})
	tblList2 := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/tables", "cashier-tok", tid, "", nil)
	if !strings.Contains(tblList2.Body.String(), `"occupancy_status":"ready"`) {
		t.Fatalf("expected ready table status after KOT ready, got %s", tblList2.Body.String())
	}

	// 4. Finalize GST Invoice with split payments (Cash 20000 + UPI 26200) -> table flips back to free
	invRes := doReq(t, router, "POST", "/api/v1/pos/invoices", "cashier-tok", tid, "idem-inv-t1", map[string]any{
		"outlet_id": oid, "order_id": ord.OrderID, "customer_name": "Table Guest",
		"payments": []map[string]any{
			{"payment_method": "cash", "amount_paise": 20000},
			{"payment_method": "upi", "amount_paise": 26200},
		},
	})
	if invRes.Code != http.StatusCreated {
		t.Fatalf("create invoice: %d %s", invRes.Code, invRes.Body.String())
	}
	var inv pos.Invoice
	_ = json.Unmarshal(invRes.Body.Bytes(), &inv)

	tblList3 := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/tables", "cashier-tok", tid, "", nil)
	if !strings.Contains(tblList3.Body.String(), `"occupancy_status":"free"`) {
		t.Fatalf("expected free table status after billing, got %s", tblList3.Body.String())
	}

	// Issue partial credit note (10500) and verify Z-Report reconciliation + GSTR-1 CSV
	cnRes := doReq(t, router, "POST", "/api/v1/pos/invoices/"+inv.InvoiceID.String()+"/credit-notes", "owner-tok", tid, "idem-cn-t1", map[string]any{
		"reason": "Partial refund", "full": false, "amount_paise": 10500,
	})
	if cnRes.Code != http.StatusCreated {
		t.Fatalf("issue partial credit note: %d %s", cnRes.Code, cnRes.Body.String())
	}

	ist, _ := time.LoadLocation("Asia/Kolkata")
	today := time.Now().In(ist).Format("2006-01-02")
	zRes := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/z-report?date="+today, "owner-tok", tid, "", nil)
	if zRes.Code != http.StatusOK {
		t.Fatalf("z-report failed: %d %s", zRes.Code, zRes.Body.String())
	}
	var zr pos.ZReportResponse
	_ = json.Unmarshal(zRes.Body.Bytes(), &zr)
	if zr.TaxInvoiceCount != 1 || zr.CreditNoteCount != 1 || zr.GrossSalesPaise != 44000 || zr.CreditNotesPaise != 10500 || zr.NetBilledPaise != 35700 || zr.TotalCollectedPaise != 46200 || zr.OutstandingPaise != 0 {
		t.Fatalf("unexpected Z-Report reconciliation: %+v", zr)
	}
	if zr.NetTaxablePaise+zr.TotalTaxPaise+zr.RoundOffPaise != zr.NetBilledPaise {
		t.Fatalf("Z-Report equation failed: taxable(%d)+tax(%d)+round(%d) != billed(%d)", zr.NetTaxablePaise, zr.TotalTaxPaise, zr.RoundOffPaise, zr.NetBilledPaise)
	}

	csvRes := doReq(t, router, "GET", "/api/v1/pos/outlets/"+oid+"/gstr1-export?from="+today+"&to="+today, "owner-tok", tid, "", nil)
	if csvRes.Code != http.StatusOK || !strings.Contains(csvRes.Body.String(), "440.00,5,11.00,11.00,0.00,462.00") || !strings.Contains(csvRes.Body.String(), "-105.00") {
		t.Fatalf("unexpected GSTR-1 CSV (%d): %s", csvRes.Code, csvRes.Body.String())
	}
}
