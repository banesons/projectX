package core_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/core"
	"projectx/backend/internal/middleware"
)

type memCoreRepo struct {
	users map[uuid.UUID]core.User
}

func newMemCoreRepo() *memCoreRepo {
	return &memCoreRepo{users: make(map[uuid.UUID]core.User)}
}

func (m *memCoreRepo) GetUserByID(_ context.Context, userID uuid.UUID) (core.User, error) {
	u, ok := m.users[userID]
	if !ok {
		return core.User{}, pgx.ErrNoRows
	}
	return u, nil
}

func (m *memCoreRepo) GetUserByAuthUserID(_ context.Context, authUserID uuid.UUID) (core.User, error) {
	for _, u := range m.users {
		if u.AuthUserID != nil && *u.AuthUserID == authUserID {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}

func (m *memCoreRepo) GetUserByMobile(_ context.Context, mobile string) (core.User, error) {
	for _, u := range m.users {
		if u.UserMobile != nil && *u.UserMobile == mobile {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}

func (m *memCoreRepo) GetUserByEmail(_ context.Context, email string) (core.User, error) {
	for _, u := range m.users {
		if u.UserEmail != nil && *u.UserEmail == email {
			return u, nil
		}
	}
	return core.User{}, pgx.ErrNoRows
}

func (m *memCoreRepo) CreateUser(_ context.Context, authUserID *uuid.UUID, name string, mobile, email *string, isActive, isVerified bool) (core.User, error) {
	now := time.Now().UTC()
	u := core.User{
		UserID:      uuid.New(),
		AuthUserID:  authUserID,
		UserName:    name,
		UserMobile:  mobile,
		UserEmail:   email,
		IsActive:    isActive,
		IsVerified:  isVerified,
		AccountType: core.AccountTypeFor(authUserID),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.users[u.UserID] = u
	return u, nil
}

func (m *memCoreRepo) UpgradeGuestUser(_ context.Context, userID, authUserID uuid.UUID, name string, mobile, email *string) (core.User, error) {
	u, ok := m.users[userID]
	if !ok || u.AuthUserID != nil {
		return core.User{}, pgx.ErrNoRows
	}
	u.AuthUserID = &authUserID
	if name != "" {
		u.UserName = name
	}
	if mobile != nil {
		u.UserMobile = mobile
	}
	if email != nil {
		u.UserEmail = email
	}
	u.IsVerified = true
	u.AccountType = core.AccountTypeFor(&authUserID)
	m.users[userID] = u
	return u, nil
}

func (m *memCoreRepo) UpdateUserProfile(_ context.Context, userID uuid.UUID, name string, mobile, email *string) (core.User, error) {
	u, ok := m.users[userID]
	if !ok {
		return core.User{}, pgx.ErrNoRows
	}
	if name != "" {
		u.UserName = name
	}
	if mobile != nil {
		u.UserMobile = mobile
	}
	if email != nil {
		u.UserEmail = email
	}
	m.users[userID] = u
	return u, nil
}

// Unused interface methods for this focused unit test
func (m *memCoreRepo) CreateTenantWithOwner(context.Context, uuid.UUID, core.CreateTenantRequest) (core.Tenant, error) {
	return core.Tenant{}, nil
}
func (m *memCoreRepo) GetTenantByID(context.Context, uuid.UUID) (core.Tenant, error) {
	return core.Tenant{}, nil
}
func (m *memCoreRepo) ListUserTenants(context.Context, uuid.UUID) ([]core.Tenant, error) {
	return nil, nil
}
func (m *memCoreRepo) ListAllTenants(context.Context) ([]core.Tenant, error) {
	return nil, nil
}
func (m *memCoreRepo) UpdateTenant(context.Context, core.Tenant) (core.Tenant, error) {
	return core.Tenant{}, nil
}
func (m *memCoreRepo) IsSuperAdmin(context.Context, uuid.UUID) (bool, error) {
	return false, nil
}
func (m *memCoreRepo) ListPlatformAdmins(context.Context) ([]core.PlatformAdmin, error) {
	return nil, nil
}
func (m *memCoreRepo) GrantPlatformAdmin(context.Context, uuid.UUID, uuid.UUID, *string) (core.PlatformAdmin, error) {
	return core.PlatformAdmin{}, nil
}
func (m *memCoreRepo) RevokePlatformAdmin(context.Context, uuid.UUID) (core.PlatformAdmin, error) {
	return core.PlatformAdmin{}, nil
}
func (m *memCoreRepo) GetTenantMembership(context.Context, uuid.UUID, uuid.UUID) (core.TenantMembership, error) {
	return core.TenantMembership{}, nil
}
func (m *memCoreRepo) UpsertTenantMembership(context.Context, uuid.UUID, uuid.UUID, string, bool, json.RawMessage) (core.TenantMembership, error) {
	return core.TenantMembership{}, nil
}
func (m *memCoreRepo) ListTenantMemberships(context.Context, uuid.UUID) ([]core.TenantMembership, error) {
	return nil, nil
}
func (m *memCoreRepo) UpsertTenantModule(context.Context, uuid.UUID, string, bool, json.RawMessage) (core.TenantModule, error) {
	return core.TenantModule{}, nil
}
func (m *memCoreRepo) ListTenantModules(context.Context, uuid.UUID) ([]core.TenantModule, error) {
	return nil, nil
}
func (m *memCoreRepo) IsTenantModuleEnabled(context.Context, uuid.UUID, string) (bool, error) {
	return false, nil
}
func (m *memCoreRepo) InsertAuditLog(context.Context, *uuid.UUID, *uuid.UUID, string, string, string, *uuid.UUID, json.RawMessage, *string) (core.AuditLog, error) {
	return core.AuditLog{}, nil
}
func (m *memCoreRepo) ListAuditLogs(context.Context, uuid.UUID, int32, int32) ([]core.AuditLog, error) {
	return nil, nil
}
func (m *memCoreRepo) GetIdempotencyRecord(context.Context, uuid.UUID, string, string, string) (*middleware.IdempotencyRecord, error) {
	return nil, nil
}
func (m *memCoreRepo) SaveIdempotencyRecord(context.Context, uuid.UUID, uuid.UUID, string, string, string, string, int, []byte) error {
	return nil
}
func (m *memCoreRepo) CreateUnit(context.Context, uuid.UUID, uuid.UUID, core.CreateUnitRequest) (core.Unit, error) {
	return core.Unit{}, nil
}
func (m *memCoreRepo) UpsertUnit(context.Context, uuid.UUID, uuid.UUID, core.BulkUnitItem) (core.Unit, error) {
	return core.Unit{}, nil
}
func (m *memCoreRepo) BulkUpsertUnits(context.Context, uuid.UUID, uuid.UUID, []core.BulkUnitItem) ([]core.Unit, error) {
	return nil, nil
}
func (m *memCoreRepo) GetUnitByID(context.Context, uuid.UUID, uuid.UUID) (core.Unit, error) {
	return core.Unit{}, nil
}
func (m *memCoreRepo) GetUnitByCode(context.Context, uuid.UUID, string) (core.Unit, error) {
	return core.Unit{}, nil
}
func (m *memCoreRepo) ListUnits(context.Context, uuid.UUID, *string, *string, *string, *string, int32, int32) ([]core.Unit, error) {
	return nil, nil
}
func (m *memCoreRepo) ListPublicActiveUnits(context.Context, uuid.UUID) ([]core.PublicUnit, error) {
	return nil, nil
}
func (m *memCoreRepo) UpdateUnit(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, core.UpdateUnitRequest) (core.Unit, error) {
	return core.Unit{}, nil
}
func (m *memCoreRepo) DeleteUnit(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (m *memCoreRepo) UpsertUnitMembership(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, bool, bool, bool, *time.Time, *time.Time, json.RawMessage, bool) (core.UnitMembership, error) {
	return core.UnitMembership{}, nil
}
func (m *memCoreRepo) GetUnitMembership(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (core.UnitMembership, error) {
	return core.UnitMembership{}, nil
}
func (m *memCoreRepo) ListUnitMemberships(context.Context, uuid.UUID, uuid.UUID) ([]core.UnitMembership, error) {
	return nil, nil
}
func (m *memCoreRepo) ListUserUnitMemberships(context.Context, uuid.UUID, uuid.UUID) ([]core.UnitMembership, error) {
	return nil, nil
}
func (m *memCoreRepo) DeleteUnitMembership(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error {
	return nil
}
func (m *memCoreRepo) ResolveUnitApprovalRecipients(context.Context, uuid.UUID, uuid.UUID, []string) ([]core.UnitRecipient, error) {
	return nil, nil
}
func (m *memCoreRepo) UpsertPushSubscription(context.Context, uuid.UUID, uuid.UUID, core.UpsertPushSubscriptionRequest) (core.PushSubscription, error) {
	return core.PushSubscription{}, nil
}
func (m *memCoreRepo) DeletePushSubscriptionByEndpoint(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (m *memCoreRepo) ListActivePushSubscriptionsByUsers(context.Context, uuid.UUID, []uuid.UUID) ([]core.PushSubscription, error) {
	return nil, nil
}
func (m *memCoreRepo) CreateUnitInvite(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string, string, int, time.Time) (core.UnitInvite, error) {
	return core.UnitInvite{}, nil
}
func (m *memCoreRepo) ListUnitInvites(context.Context, uuid.UUID, uuid.UUID) ([]core.UnitInvite, error) {
	return nil, nil
}
func (m *memCoreRepo) GetUnitInviteByID(context.Context, uuid.UUID, uuid.UUID) (core.UnitInvite, error) {
	return core.UnitInvite{}, nil
}
func (m *memCoreRepo) RevokeUnitInvite(context.Context, uuid.UUID, uuid.UUID) (core.UnitInvite, error) {
	return core.UnitInvite{}, nil
}
func (m *memCoreRepo) GetUnitInvitePublicByCode(context.Context, string) (core.PublicUnitInviteRecord, error) {
	return core.PublicUnitInviteRecord{}, nil
}
func (m *memCoreRepo) RedeemUnitInviteAtomic(context.Context, uuid.UUID, string, time.Time) (core.UnitInvite, core.UnitMembership, error) {
	return core.UnitInvite{}, core.UnitMembership{}, nil
}
func (m *memCoreRepo) GetCoreDashboardSummary(context.Context, uuid.UUID, uuid.UUID, time.Time) (core.CoreDashboardSummary, error) {
	return core.CoreDashboardSummary{}, nil
}
func (m *memCoreRepo) GetGateDashboardSummary(context.Context, uuid.UUID, uuid.UUID, time.Time, time.Time, time.Time) (core.GateDashboardSummary, error) {
	return core.GateDashboardSummary{}, nil
}
func (m *memCoreRepo) GetPOSDashboardSummary(context.Context, uuid.UUID, uuid.UUID, time.Time, time.Time) (core.POSDashboardSummary, error) {
	return core.POSDashboardSummary{PaymentsByMethod: []core.DashboardPaymentTotal{}}, nil
}

func TestGuestToUserUpgradePreservesSingleRow(t *testing.T) {
	ctx := context.Background()
	repo := newMemCoreRepo()
	svc := core.NewService(repo)

	mobile := "+919820011223"
	guest, err := svc.ResolveOrCreateGuest(ctx, "Walk-In Visitor", &mobile, nil)
	if err != nil {
		t.Fatalf("create guest: %v", err)
	}
	if guest.AuthUserID != nil || guest.AccountType != "guest" || guest.IsVerified || !guest.IsActive {
		t.Fatalf("unexpected guest fields: %+v", guest)
	}

	authID := uuid.New()
	principal, err := svc.ResolveOrProvisionUser(ctx, middleware.AuthClaims{
		AuthUserID: authID,
		Phone:      mobile,
		Name:       "Walk-In Visitor Verified",
		Verified:   true,
	})
	if err != nil {
		t.Fatalf("upgrade guest: %v", err)
	}
	if principal.UserID != guest.UserID {
		t.Fatalf("expected guest row %s to be upgraded, got new row %s", guest.UserID, principal.UserID)
	}
	if principal.AuthUserID == nil || !principal.IsVerified {
		t.Fatalf("expected upgraded user flags true, got %+v", principal)
	}
	upgraded, err := svc.GetMe(ctx, principal.UserID)
	if err != nil || upgraded.AccountType != "registered" {
		t.Fatalf("expected accountType=registered, got %+v err=%v", upgraded, err)
	}
	if len(repo.users) != 1 {
		t.Fatalf("expected 1 row in core.users, got %d", len(repo.users))
	}
}

func TestUserJSONContractMapping(t *testing.T) {
	mobile := "+919800000000"
	authID := uuid.New()
	u := core.User{
		UserID:      uuid.New(),
		AuthUserID:  &authID,
		UserName:    "Test User",
		UserMobile:  &mobile,
		IsActive:    true,
		IsVerified:  true,
		AccountType: core.AccountTypeFor(&authID),
	}
	raw, err := json.Marshal(u)
	if err != nil {
		t.Fatalf("marshal user: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal user map: %v", err)
	}
	for _, key := range []string{"user_id", "user_name", "user_mobile", "user_email", "isActive", "isVerified", "accountType"} {
		if _, ok := m[key]; !ok {
			t.Fatalf("expected JSON key %q in User DTO, got %v", key, m)
		}
	}
	for _, removed := range []string{"isUser", "isVerify"} {
		if _, ok := m[removed]; ok {
			t.Fatalf("did not expect deprecated JSON key %q in User DTO", removed)
		}
	}
}

func TestApplyUnitMemberSummariesRentalPriority(t *testing.T) {
	ownerID := uuid.New()
	tenantAdminID := uuid.New()
	tenantID := uuid.New()
	u := core.Unit{
		UnitID:        uuid.New(),
		UnitCode:      "A-202",
		OccupancyMode: "tenant",
	}
	core.ApplyUnitMemberSummaries(&u, []core.UnitMemberSummary{
		{UserID: ownerID, UserName: "Owner Raj", Role: "member_admin", CanApprove: true, NotifyEnabled: true},
		{UserID: tenantID, UserName: "Roommate Sid", Role: "tenant", CanApprove: true, NotifyEnabled: true},
		{UserID: tenantAdminID, UserName: "Priya Tenant", Role: "tenant_admin", CanApprove: true, NotifyEnabled: true},
	})
	if u.MemberCount != 3 || u.ActiveOccupantCount != 2 {
		t.Fatalf("expected member_count=3 active_occupant_count=2, got %d / %d", u.MemberCount, u.ActiveOccupantCount)
	}
	if u.PrimaryContactName == nil || *u.PrimaryContactName != "Priya Tenant" || u.PrimaryContactRole == nil || *u.PrimaryContactRole != "tenant_admin" {
		t.Fatalf("expected primary contact Priya Tenant (tenant_admin), got %v (%v)", u.PrimaryContactName, u.PrimaryContactRole)
	}
}
