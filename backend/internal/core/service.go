package core

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
)

var (
	slugRegexp      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)
	moduleKeyRegexp = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
)

// GuestResolver allows vertical modules to resolve or create walk-in guest users without duplicating core.users logic.
type GuestResolver interface {
	ResolveOrCreateGuest(ctx context.Context, name string, mobile, email *string) (User, error)
	LookupUser(ctx context.Context, mobile, email string) (User, error)
}

// Service implements core identity, tenancy, membership, module, and audit logic.
type Service struct {
	repo           Repository
	vapidPublicKey string
	sseHub         *SSEHub
	webPush        *WebPushNotifier
}

// NewService constructs a core Service.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// SetVAPIDPublicKey configures the optional Web Push VAPID public key.
func (s *Service) SetVAPIDPublicKey(pub string) {
	s.vapidPublicKey = strings.TrimSpace(pub)
}

// SetPushDispatchers wires the SSE hub and Web Push notifier for test notification delivery.
func (s *Service) SetPushDispatchers(hub *SSEHub, wp *WebPushNotifier) {
	s.sseHub = hub
	s.webPush = wp
	if wp != nil && wp.PublicKey() != "" {
		s.vapidPublicKey = wp.PublicKey()
	}
}

// SendTestPushNotification dispatches a test alert to the caller's SSE stream and active Web Push subscriptions.
func (s *Service) SendTestPushNotification(ctx context.Context, tenantID, userID uuid.UUID) (TestPushNotificationResponse, error) {
	evt := NotificationEvent{
		EventID:       uuid.New(),
		TenantID:      tenantID,
		Type:          "test_notification",
		Title:         "Project X Test Alert",
		Body:          "Web Push & live SSE gate notifications are active on this device.",
		TargetUserIDs: []uuid.UUID{userID},
		CreatedAt:     time.Now().UTC(),
	}
	res := TestPushNotificationResponse{
		VAPIDEnabled: s.vapidPublicKey != "" || (s.webPush != nil && s.webPush.Enabled()),
	}
	if s.sseHub != nil {
		_ = s.sseHub.Notify(ctx, evt)
		res.SSEDelivered = true
	}
	if s.webPush != nil && s.webPush.Enabled() {
		sent, failed, err := s.webPush.SendToUsers(ctx, evt)
		if err != nil {
			return res, err
		}
		res.Sent = sent
		res.Failed = failed
	}
	return res, nil
}

// VAPIDPublicKey returns the configured Web Push VAPID public key (empty if unset).
func (s *Service) VAPIDPublicKey() string {
	return s.vapidPublicKey
}

func toPgInt4(v int) pgtype.Int4 {
	return pgtype.Int4{Int32: int32(v), Valid: true}
}

func cleanPtr(s *string) *string {
	if s == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*s)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// ResolveOrProvisionUser maps Supabase AuthClaims to core.users, upgrading walk-in guests instead of duplicating rows.
func (s *Service) ResolveOrProvisionUser(ctx context.Context, claims middleware.AuthClaims) (middleware.Principal, error) {
	user, err := s.repo.GetUserByAuthUserID(ctx, claims.AuthUserID)
	if err == nil {
		return s.withSuperAdminFlag(ctx, user)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return middleware.Principal{}, err
	}

	var mobilePtr, emailPtr *string
	if claims.Phone != "" {
		p := claims.Phone
		mobilePtr = &p
	}
	if claims.Email != "" {
		e := strings.ToLower(claims.Email)
		emailPtr = &e
	}

	if mobilePtr == nil && emailPtr == nil {
		return middleware.Principal{}, httpx.NewError(http.StatusBadRequest, "missing_contact", "authenticated user must have mobile or email")
	}

	// Guest-to-User Upgrade: check for an existing walk-in guest matching mobile or email.
	var existingGuest *User
	if mobilePtr != nil {
		if u, err := s.repo.GetUserByMobile(ctx, *mobilePtr); err == nil {
			existingGuest = &u
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return middleware.Principal{}, err
		}
	}
	if existingGuest == nil && emailPtr != nil {
		if u, err := s.repo.GetUserByEmail(ctx, *emailPtr); err == nil {
			existingGuest = &u
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return middleware.Principal{}, err
		}
	}

	if existingGuest != nil {
		if !existingGuest.IsActive {
			return middleware.Principal{}, httpx.NewError(http.StatusForbidden, "account_disabled", "user account is globally disabled")
		}
		if existingGuest.AuthUserID != nil {
			return middleware.Principal{}, httpx.NewError(http.StatusConflict, "contact_already_registered", "contact already belongs to another registered user")
		}
		upgraded, err := s.repo.UpgradeGuestUser(ctx, existingGuest.UserID, claims.AuthUserID, claims.Name, mobilePtr, emailPtr)
		if err != nil {
			return middleware.Principal{}, err
		}
		return s.withSuperAdminFlag(ctx, upgraded)
	}

	authID := claims.AuthUserID
	created, err := s.repo.CreateUser(ctx, &authID, claims.Name, mobilePtr, emailPtr, true, claims.Verified)
	if err != nil {
		return middleware.Principal{}, err
	}
	return s.withSuperAdminFlag(ctx, created)
}

func (s *Service) withSuperAdminFlag(ctx context.Context, u User) (middleware.Principal, error) {
	p := toPrincipal(u)
	if u.IsActive {
		isSuper, err := s.repo.IsSuperAdmin(ctx, u.UserID)
		if err != nil {
			return middleware.Principal{}, err
		}
		p.IsSuperAdmin = isSuper
	}
	return p, nil
}

// ResolveOrCreateGuest finds an existing user by mobile/email or creates a walk-in guest (auth_user_id = NULL).
func (s *Service) ResolveOrCreateGuest(ctx context.Context, name string, mobile, email *string) (User, error) {
	name = strings.TrimSpace(name)
	mobile = cleanPtr(mobile)
	email = cleanPtr(email)
	if email != nil {
		lower := strings.ToLower(*email)
		email = &lower
	}

	if name == "" {
		return User{}, httpx.NewError(http.StatusBadRequest, "invalid_user_name", "user_name is required")
	}
	if mobile == nil && email == nil {
		return User{}, httpx.NewError(http.StatusBadRequest, "missing_contact", "user_mobile or user_email is required")
	}

	if mobile != nil {
		if existing, err := s.repo.GetUserByMobile(ctx, *mobile); err == nil {
			if !existing.IsActive {
				return User{}, httpx.NewError(http.StatusForbidden, "user_disabled", "user is globally disabled")
			}
			return existing, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return User{}, err
		}
	}
	if email != nil {
		if existing, err := s.repo.GetUserByEmail(ctx, *email); err == nil {
			if !existing.IsActive {
				return User{}, httpx.NewError(http.StatusForbidden, "user_disabled", "user is globally disabled")
			}
			return existing, nil
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return User{}, err
		}
	}

	return s.repo.CreateUser(ctx, nil, name, mobile, email, true, false)
}

func toPrincipal(u User) middleware.Principal {
	return middleware.Principal{
		UserID:     u.UserID,
		AuthUserID: u.AuthUserID,
		Name:       u.UserName,
		Mobile:     u.UserMobile,
		Email:      u.UserEmail,
		IsActive:   u.IsActive,
		IsVerified: u.IsVerified,
	}
}

// GetMe returns the current authenticated User DTO.
func (s *Service) GetMe(ctx context.Context, userID uuid.UUID) (User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

// GetUserByID returns a core.users DTO by user_id.
func (s *Service) GetUserByID(ctx context.Context, userID uuid.UUID) (User, error) {
	return s.repo.GetUserByID(ctx, userID)
}

// Bootstrap returns the authenticated user profile, super-admin flag, active tenants, and each tenant's modules.
func (s *Service) Bootstrap(ctx context.Context, userID uuid.UUID) (BootstrapResponse, error) {
	u, err := s.repo.GetUserByID(ctx, userID)
	if err != nil {
		return BootstrapResponse{}, err
	}
	isSuper, err := s.repo.IsSuperAdmin(ctx, userID)
	if err != nil {
		return BootstrapResponse{}, err
	}

	var tenants []Tenant
	if isSuper {
		all, err := s.repo.ListAllTenants(ctx)
		if err != nil {
			return BootstrapResponse{}, err
		}
		userTenants, err := s.repo.ListUserTenants(ctx, userID)
		if err != nil {
			return BootstrapResponse{}, err
		}
		roleMap := make(map[uuid.UUID]string, len(userTenants))
		for _, ut := range userTenants {
			roleMap[ut.TenantID] = ut.MemberRole
		}
		for _, t := range all {
			if !t.IsActive {
				continue
			}
			if r, ok := roleMap[t.TenantID]; ok {
				t.MemberRole = r
			} else {
				t.MemberRole = "super_admin"
			}
			tenants = append(tenants, t)
		}
	} else {
		tenants, err = s.repo.ListUserTenants(ctx, userID)
		if err != nil {
			return BootstrapResponse{}, err
		}
	}

	enriched := make([]TenantWithModules, 0, len(tenants))
	for _, t := range tenants {
		mods, err := s.repo.ListTenantModules(ctx, t.TenantID)
		if err != nil {
			return BootstrapResponse{}, err
		}
		enriched = append(enriched, TenantWithModules{
			Tenant:  t,
			Modules: mods,
		})
	}
	return BootstrapResponse{
		User:         u,
		IsSuperAdmin: isSuper,
		Tenants:      enriched,
	}, nil
}

// LookupUser finds a master core.users record by mobile or email (respecting locked contract fields).
func (s *Service) LookupUser(ctx context.Context, mobile, email string) (User, error) {
	mobile = strings.TrimSpace(mobile)
	email = strings.ToLower(strings.TrimSpace(email))
	if mobile == "" && email == "" {
		return User{}, httpx.NewError(http.StatusBadRequest, "missing_lookup_param", "mobile or email query parameter is required")
	}
	if mobile != "" {
		return s.repo.GetUserByMobile(ctx, mobile)
	}
	return s.repo.GetUserByEmail(ctx, email)
}

// UpdateProfile updates the current user's name/mobile/email.
func (s *Service) UpdateProfile(ctx context.Context, userID uuid.UUID, req UpdateProfileRequest) (User, error) {
	name := strings.TrimSpace(req.UserName)
	mobile := cleanPtr(req.UserMobile)
	email := cleanPtr(req.UserEmail)
	if email != nil {
		lower := strings.ToLower(*email)
		email = &lower
	}
	if name == "" && mobile == nil && email == nil {
		return User{}, httpx.NewError(http.StatusBadRequest, "empty_update", "provide at least one profile field to update")
	}
	return s.repo.UpdateUserProfile(ctx, userID, name, mobile, email)
}

// CreateTenant creates a new tenant and assigns the caller as owner.
func (s *Service) CreateTenant(ctx context.Context, actorUserID uuid.UUID, req CreateTenantRequest) (Tenant, error) {
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		return Tenant{}, httpx.NewError(http.StatusBadRequest, "invalid_name", "tenant name is required")
	}
	req.Slug = strings.ToLower(strings.TrimSpace(req.Slug))
	if req.Slug == "" {
		req.Slug = generateSlug(req.Name)
	}
	if !slugRegexp.MatchString(req.Slug) {
		return Tenant{}, httpx.NewError(http.StatusBadRequest, "invalid_slug", "slug must be 3-64 lowercase alphanumeric or hyphen characters")
	}
	for _, m := range req.Modules {
		if !moduleKeyRegexp.MatchString(m) {
			return Tenant{}, httpx.NewError(http.StatusBadRequest, "invalid_module_key", "invalid module_key: "+m)
		}
	}
	req.AddressLine1 = cleanPtr(req.AddressLine1)
	req.AddressLine2 = cleanPtr(req.AddressLine2)
	req.City = cleanPtr(req.City)
	req.State = cleanPtr(req.State)
	req.Pincode = cleanPtr(req.Pincode)
	radius, err := validateTenantLocation(req.Latitude, req.Longitude, req.GeofenceRadiusM)
	if err != nil {
		return Tenant{}, err
	}
	req.GeofenceRadiusM = radius
	return s.repo.CreateTenantWithOwner(ctx, actorUserID, req)
}

func validateTenantLocation(lat, lng *float64, radius int) (int, error) {
	if (lat == nil) != (lng == nil) {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "both latitude and longitude must be provided together")
	}
	if lat != nil && lng != nil {
		if math.IsNaN(*lat) || math.IsNaN(*lng) || *lat < -90 || *lat > 90 || *lng < -180 || *lng > 180 {
			return 0, httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "latitude must be between -90 and 90, longitude between -180 and 180")
		}
	}
	if radius == 0 {
		radius = 200
	}
	if radius < 50 || radius > 5000 {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_geofence_radius", "geofence_radius_m must be between 50 and 5000 meters")
	}
	return radius, nil
}

// UpdateCurrentTenant updates workspace metadata, address, and GPS location defaults.
func (s *Service) UpdateCurrentTenant(ctx context.Context, tenantID, actorUserID uuid.UUID, req UpdateTenantRequest) (Tenant, error) {
	existing, err := s.repo.GetTenantByID(ctx, tenantID)
	if err != nil {
		return Tenant{}, err
	}
	merged, err := mergeTenantPatch(existing, AdminUpdateTenantRequest{
		Name:            req.Name,
		LegalName:       req.LegalName,
		GSTIN:           req.GSTIN,
		StateCode:       req.StateCode,
		Timezone:        req.Timezone,
		AddressLine1:    req.AddressLine1,
		AddressLine2:    req.AddressLine2,
		City:            req.City,
		State:           req.State,
		Pincode:         req.Pincode,
		Latitude:        req.Latitude,
		Longitude:       req.Longitude,
		ClearLocation:   req.ClearLocation,
		GeofenceRadiusM: req.GeofenceRadiusM,
	})
	if err != nil {
		return Tenant{}, err
	}
	updated, err := s.repo.UpdateTenant(ctx, merged)
	if err != nil {
		return Tenant{}, err
	}
	payload, _ := json.Marshal(req)
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorUserID, "core", "tenant.updated", "tenant", &tenantID, payload, nil)
	return updated, nil
}

func mergeTenantPatch(existing Tenant, req AdminUpdateTenantRequest) (Tenant, error) {
	if n := strings.TrimSpace(req.Name); n != "" {
		existing.Name = n
	}
	if req.IsActive != nil {
		existing.IsActive = *req.IsActive
	}
	if req.LegalName != nil {
		existing.LegalName = cleanPtr(req.LegalName)
	}
	if req.GSTIN != nil {
		existing.GSTIN = cleanPtr(req.GSTIN)
	}
	if req.StateCode != nil {
		existing.StateCode = cleanPtr(req.StateCode)
	}
	if tz := strings.TrimSpace(req.Timezone); tz != "" {
		existing.Timezone = tz
	}
	if req.AddressLine1 != nil {
		existing.AddressLine1 = cleanPtr(req.AddressLine1)
	}
	if req.AddressLine2 != nil {
		existing.AddressLine2 = cleanPtr(req.AddressLine2)
	}
	if req.City != nil {
		existing.City = cleanPtr(req.City)
	}
	if req.State != nil {
		existing.State = cleanPtr(req.State)
	}
	if req.Pincode != nil {
		existing.Pincode = cleanPtr(req.Pincode)
	}
	if req.ClearLocation {
		existing.Latitude = nil
		existing.Longitude = nil
	} else if req.Latitude != nil || req.Longitude != nil {
		existing.Latitude = req.Latitude
		existing.Longitude = req.Longitude
	}
	radius := existing.GeofenceRadiusM
	if req.GeofenceRadiusM != nil {
		radius = *req.GeofenceRadiusM
	}
	validRadius, err := validateTenantLocation(existing.Latitude, existing.Longitude, radius)
	if err != nil {
		return Tenant{}, err
	}
	existing.GeofenceRadiusM = validRadius
	return existing, nil
}

func generateSlug(name string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			prevDash = false
		case !prevDash && b.Len() > 0:
			b.WriteByte('-')
			prevDash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 56 {
		s = strings.TrimRight(s[:56], "-")
	}
	if len(s) < 3 {
		suffix := strings.ReplaceAll(uuid.NewString()[:4], "-", "")
		if s == "" {
			s = "tenant-" + suffix
		} else {
			s = s + "-" + suffix
		}
	}
	return s
}

// ListUserTenants lists active tenants for the caller.
func (s *Service) ListUserTenants(ctx context.Context, userID uuid.UUID) ([]Tenant, error) {
	return s.repo.ListUserTenants(ctx, userID)
}

// GetTenant returns a tenant by ID.
func (s *Service) GetTenant(ctx context.Context, tenantID uuid.UUID) (Tenant, error) {
	return s.repo.GetTenantByID(ctx, tenantID)
}

// CheckTenantActive satisfies middleware.TenantAccessChecker for super admins.
func (s *Service) CheckTenantActive(ctx context.Context, tenantID uuid.UUID) (bool, error) {
	t, err := s.repo.GetTenantByID(ctx, tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	return t.IsActive, nil
}

// CheckMembership satisfies middleware.TenantAccessChecker.
func (s *Service) CheckMembership(ctx context.Context, tenantID, userID uuid.UUID) (string, bool, error) {
	t, err := s.repo.GetTenantByID(ctx, tenantID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	if !t.IsActive {
		return "", false, nil
	}

	m, err := s.repo.GetTenantMembership(ctx, tenantID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", false, nil
		}
		return "", false, err
	}
	return m.Role, m.IsActive, nil
}

// IsModuleEnabled satisfies middleware.TenantAccessChecker.
func (s *Service) IsModuleEnabled(ctx context.Context, tenantID uuid.UUID, moduleKey string) (bool, error) {
	return s.repo.IsTenantModuleEnabled(ctx, tenantID, moduleKey)
}

// UpsertMembership assigns or updates a user's role in the tenant.
func (s *Service) UpsertMembership(ctx context.Context, tenantID, actorUserID uuid.UUID, req UpsertMembershipRequest) (TenantMembership, error) {
	if !ValidTenantRoles[req.Role] {
		return TenantMembership{}, httpx.NewError(http.StatusBadRequest, "invalid_role", "unsupported tenant role: "+req.Role)
	}

	var targetUserID uuid.UUID
	if req.UserID != nil {
		u, err := s.repo.GetUserByID(ctx, *req.UserID)
		if err != nil {
			return TenantMembership{}, err
		}
		targetUserID = u.UserID
	} else {
		u, err := s.ResolveOrCreateGuest(ctx, req.UserName, req.UserMobile, req.UserEmail)
		if err != nil {
			return TenantMembership{}, err
		}
		targetUserID = u.UserID
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	m, err := s.repo.UpsertTenantMembership(ctx, tenantID, targetUserID, req.Role, isActive, req.Metadata)
	if err != nil {
		return TenantMembership{}, err
	}

	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorUserID, "core", "membership.upserted", "tenant_membership", &m.MembershipID, req.Metadata, nil)
	return m, nil
}

// ListMemberships lists memberships in a tenant.
func (s *Service) ListMemberships(ctx context.Context, tenantID uuid.UUID) ([]TenantMembership, error) {
	return s.repo.ListTenantMemberships(ctx, tenantID)
}

// UpsertModule enables, disables, or configures a vertical module for a tenant.
func (s *Service) UpsertModule(ctx context.Context, tenantID, actorUserID uuid.UUID, req UpsertModuleRequest) (TenantModule, error) {
	req.ModuleKey = strings.ToLower(strings.TrimSpace(req.ModuleKey))
	if !moduleKeyRegexp.MatchString(req.ModuleKey) {
		return TenantModule{}, httpx.NewError(http.StatusBadRequest, "invalid_module_key", "invalid module_key")
	}
	m, err := s.repo.UpsertTenantModule(ctx, tenantID, req.ModuleKey, req.IsEnabled, req.Config)
	if err != nil {
		return TenantModule{}, err
	}
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorUserID, "core", "module.upserted", "tenant_module", &m.TenantModuleID, req.Config, nil)
	return m, nil
}

// ListModules lists vertical modules configured for a tenant.
func (s *Service) ListModules(ctx context.Context, tenantID uuid.UUID) ([]TenantModule, error) {
	return s.repo.ListTenantModules(ctx, tenantID)
}

// ListAuditLogs lists recent audit entries for a tenant.
func (s *Service) ListAuditLogs(ctx context.Context, tenantID uuid.UUID, limit, offset int32) ([]AuditLog, error) {
	return s.repo.ListAuditLogs(ctx, tenantID, limit, offset)
}

// RecordAudit writes an audit log entry.
func (s *Service) RecordAudit(ctx context.Context, tenantID, actorUserID *uuid.UUID, moduleKey, action, entityType string, entityID *uuid.UUID, payload json.RawMessage) {
	_, _ = s.repo.InsertAuditLog(ctx, tenantID, actorUserID, moduleKey, action, entityType, entityID, payload, nil)
}

// GetIdempotencyRecord satisfies middleware.IdempotencyStore.
func (s *Service) GetIdempotencyRecord(ctx context.Context, tenantID uuid.UUID, method, path, key string) (*middleware.IdempotencyRecord, error) {
	return s.repo.GetIdempotencyRecord(ctx, tenantID, method, path, key)
}

// SaveIdempotencyRecord satisfies middleware.IdempotencyStore.
func (s *Service) SaveIdempotencyRecord(ctx context.Context, tenantID, actorUserID uuid.UUID, method, path, key, requestHash string, status int, body []byte) error {
	return s.repo.SaveIdempotencyRecord(ctx, tenantID, actorUserID, method, path, key, requestHash, status, body)
}

// Super Admin operations

func (s *Service) AdminListTenants(ctx context.Context) ([]TenantWithModules, error) {
	tenants, err := s.repo.ListAllTenants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]TenantWithModules, 0, len(tenants))
	for _, t := range tenants {
		mods, err := s.repo.ListTenantModules(ctx, t.TenantID)
		if err != nil {
			return nil, err
		}
		out = append(out, TenantWithModules{Tenant: t, Modules: mods})
	}
	return out, nil
}

func (s *Service) AdminUpdateTenant(ctx context.Context, actorUserID, tenantID uuid.UUID, req AdminUpdateTenantRequest) (Tenant, error) {
	req.Name = strings.TrimSpace(req.Name)
	hasPatch := req.Name != "" || req.IsActive != nil || req.LegalName != nil || req.GSTIN != nil || req.StateCode != nil ||
		strings.TrimSpace(req.Timezone) != "" || req.AddressLine1 != nil || req.AddressLine2 != nil || req.City != nil ||
		req.State != nil || req.Pincode != nil || req.Latitude != nil || req.Longitude != nil || req.ClearLocation || req.GeofenceRadiusM != nil
	if !hasPatch {
		return Tenant{}, httpx.NewError(http.StatusBadRequest, "empty_update", "provide at least one tenant field to update")
	}
	existing, err := s.repo.GetTenantByID(ctx, tenantID)
	if err != nil {
		return Tenant{}, err
	}
	merged, err := mergeTenantPatch(existing, req)
	if err != nil {
		return Tenant{}, err
	}
	t, err := s.repo.UpdateTenant(ctx, merged)
	if err != nil {
		return Tenant{}, err
	}
	payload, _ := json.Marshal(req)
	_, _ = s.repo.InsertAuditLog(ctx, &tenantID, &actorUserID, "core", "admin.tenant.updated", "tenant", &tenantID, payload, nil)
	return t, nil
}

func (s *Service) ListPlatformAdmins(ctx context.Context) ([]PlatformAdmin, error) {
	return s.repo.ListPlatformAdmins(ctx)
}

func (s *Service) GrantPlatformAdmin(ctx context.Context, actorUserID uuid.UUID, req GrantPlatformAdminRequest) (PlatformAdmin, error) {
	var target User
	var err error
	switch {
	case req.UserID != nil:
		target, err = s.repo.GetUserByID(ctx, *req.UserID)
	case req.UserEmail != nil && strings.TrimSpace(*req.UserEmail) != "":
		target, err = s.repo.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(*req.UserEmail)))
	case req.UserMobile != nil && strings.TrimSpace(*req.UserMobile) != "":
		target, err = s.repo.GetUserByMobile(ctx, strings.TrimSpace(*req.UserMobile))
	default:
		return PlatformAdmin{}, httpx.NewError(http.StatusBadRequest, "missing_target_user", "user_id, user_email, or user_mobile is required")
	}
	if err != nil {
		return PlatformAdmin{}, err
	}
	if !target.IsActive || target.AuthUserID == nil {
		return PlatformAdmin{}, httpx.NewError(http.StatusBadRequest, "invalid_platform_admin_target", "target must be an active registered user")
	}
	pa, err := s.repo.GrantPlatformAdmin(ctx, target.UserID, actorUserID, req.Notes)
	if err != nil {
		return PlatformAdmin{}, err
	}
	pa.User = &target
	_, _ = s.repo.InsertAuditLog(ctx, nil, &actorUserID, "core", "admin.platform_admin.granted", "platform_admin", &target.UserID, json.RawMessage(`{}`), nil)
	return pa, nil
}

func (s *Service) RevokePlatformAdmin(ctx context.Context, actorUserID, targetUserID uuid.UUID) (PlatformAdmin, error) {
	if actorUserID == targetUserID {
		return PlatformAdmin{}, httpx.NewError(http.StatusConflict, "cannot_revoke_self", "cannot revoke your own super admin access")
	}
	pa, err := s.repo.RevokePlatformAdmin(ctx, targetUserID)
	if err != nil {
		return PlatformAdmin{}, err
	}
	_, _ = s.repo.InsertAuditLog(ctx, nil, &actorUserID, "core", "admin.platform_admin.revoked", "platform_admin", &targetUserID, json.RawMessage(`{}`), nil)
	return pa, nil
}

// RecordAuditLog records an audit log entry for vertical modules without exposing repository internals.
func (s *Service) RecordAuditLog(ctx context.Context, tenantID, actorUserID *uuid.UUID, moduleKey, action, entityType string, entityID *uuid.UUID, payload json.RawMessage, ipAddress *string) error {
	_, err := s.repo.InsertAuditLog(ctx, tenantID, actorUserID, moduleKey, action, entityType, entityID, payload, ipAddress)
	return err
}
