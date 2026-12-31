package core

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ValidTenantRoles lists the supported per-tenant membership roles.
var ValidTenantRoles = map[string]bool{
	"owner":   true,
	"admin":   true,
	"manager": true,
	"guard":   true,
	"host":    true,
	"cashier": true,
	"kitchen": true,
	"viewer":  true,
}

// User is the locked master user API contract.
type User struct {
	UserID      uuid.UUID  `json:"user_id"`
	AuthUserID  *uuid.UUID `json:"auth_user_id,omitempty"`
	UserName    string     `json:"user_name"`
	UserMobile  *string    `json:"user_mobile"`
	UserEmail   *string    `json:"user_email"`
	IsActive    bool       `json:"isActive"`
	IsVerified  bool       `json:"isVerified"`
	AccountType string     `json:"accountType"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// AccountTypeFor derives "registered" vs "guest" strictly from auth_user_id.
func AccountTypeFor(authUserID *uuid.UUID) string {
	if authUserID != nil {
		return "registered"
	}
	return "guest"
}

// Tenant represents an organization/property/restaurant tenant.
type Tenant struct {
	TenantID        uuid.UUID       `json:"tenant_id"`
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	LegalName       *string         `json:"legal_name,omitempty"`
	GSTIN           *string         `json:"gstin,omitempty"`
	StateCode       *string         `json:"state_code,omitempty"`
	Timezone        string          `json:"timezone"`
	AddressLine1    *string         `json:"address_line1,omitempty"`
	AddressLine2    *string         `json:"address_line2,omitempty"`
	City            *string         `json:"city,omitempty"`
	State           *string         `json:"state,omitempty"`
	Pincode         *string         `json:"pincode,omitempty"`
	Latitude        *float64        `json:"latitude,omitempty"`
	Longitude       *float64        `json:"longitude,omitempty"`
	GeofenceRadiusM int             `json:"geofence_radius_m"`
	IsActive        bool            `json:"is_active"`
	Settings        json.RawMessage `json:"settings"`
	MemberRole      string          `json:"member_role,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

// FormattedAddress returns a single-line human-readable address built from tenant address fields, or nil when blank.
func (t Tenant) FormattedAddress() *string {
	parts := make([]string, 0, 5)
	for _, p := range []*string{t.AddressLine1, t.AddressLine2, t.City, t.State, t.Pincode} {
		if p != nil {
			if s := strings.TrimSpace(*p); s != "" {
				parts = append(parts, s)
			}
		}
	}
	if len(parts) == 0 {
		return nil
	}
	joined := strings.Join(parts, ", ")
	return &joined
}

// TenantMembership represents a user's per-tenant role and active status.
type TenantMembership struct {
	MembershipID uuid.UUID       `json:"membership_id"`
	TenantID     uuid.UUID       `json:"tenant_id"`
	UserID       uuid.UUID       `json:"user_id"`
	Role         string          `json:"role"`
	IsActive     bool            `json:"is_active"`
	Metadata     json.RawMessage `json:"metadata"`
	User         *User           `json:"user,omitempty"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// TenantModule represents an enabled vertical module for a tenant.
type TenantModule struct {
	TenantModuleID uuid.UUID       `json:"tenant_module_id"`
	TenantID       uuid.UUID       `json:"tenant_id"`
	ModuleKey      string          `json:"module_key"`
	IsEnabled      bool            `json:"is_enabled"`
	Config         json.RawMessage `json:"config"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// AuditLog records security and business audit events.
type AuditLog struct {
	AuditID     uuid.UUID       `json:"audit_id"`
	TenantID    *uuid.UUID      `json:"tenant_id,omitempty"`
	ActorUserID *uuid.UUID      `json:"actor_user_id,omitempty"`
	ModuleKey   string          `json:"module_key"`
	Action      string          `json:"action"`
	EntityType  string          `json:"entity_type"`
	EntityID    *uuid.UUID      `json:"entity_id,omitempty"`
	Payload     json.RawMessage `json:"payload"`
	IPAddress   *string         `json:"ip_address,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
}

// UpdateProfileRequest updates the current user's core profile.
type UpdateProfileRequest struct {
	UserName   string  `json:"user_name"`
	UserMobile *string `json:"user_mobile"`
	UserEmail  *string `json:"user_email"`
}

// CreateTenantRequest creates a new tenant and enables initial vertical modules.
type CreateTenantRequest struct {
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	LegalName       *string         `json:"legal_name"`
	GSTIN           *string         `json:"gstin"`
	StateCode       *string         `json:"state_code"`
	Timezone        string          `json:"timezone"`
	AddressLine1    *string         `json:"address_line1"`
	AddressLine2    *string         `json:"address_line2"`
	City            *string         `json:"city"`
	State           *string         `json:"state"`
	Pincode         *string         `json:"pincode"`
	Latitude        *float64        `json:"latitude"`
	Longitude       *float64        `json:"longitude"`
	GeofenceRadiusM int             `json:"geofence_radius_m"`
	Modules         []string        `json:"modules"`
	Settings        json.RawMessage `json:"settings"`
}

// UpdateTenantRequest updates the current tenant's profile, address, and GPS geofence defaults.
type UpdateTenantRequest struct {
	Name            string   `json:"name"`
	LegalName       *string  `json:"legal_name"`
	GSTIN           *string  `json:"gstin"`
	StateCode       *string  `json:"state_code"`
	Timezone        string   `json:"timezone"`
	AddressLine1    *string  `json:"address_line1"`
	AddressLine2    *string  `json:"address_line2"`
	City            *string  `json:"city"`
	State           *string  `json:"state"`
	Pincode         *string  `json:"pincode"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	ClearLocation   bool     `json:"clear_location"`
	GeofenceRadiusM *int     `json:"geofence_radius_m"`
}

// UpsertMembershipRequest adds or updates a user's membership in the current tenant.
type UpsertMembershipRequest struct {
	UserID     *uuid.UUID      `json:"user_id"`
	UserName   string          `json:"user_name"`
	UserMobile *string         `json:"user_mobile"`
	UserEmail  *string         `json:"user_email"`
	Role       string          `json:"role"`
	IsActive   *bool           `json:"is_active"`
	Metadata   json.RawMessage `json:"metadata"`
}

// UpsertModuleRequest enables or disables a vertical module for the current tenant.
type UpsertModuleRequest struct {
	ModuleKey string          `json:"module_key"`
	IsEnabled bool            `json:"is_enabled"`
	Config    json.RawMessage `json:"config"`
}

// TenantWithModules bundles a tenant membership entry with its configured modules.
type TenantWithModules struct {
	Tenant
	Modules []TenantModule `json:"modules"`
}

// BootstrapResponse returns the current user, super-admin status, their active tenants, and enabled modules per tenant.
type BootstrapResponse struct {
	User         User                `json:"user"`
	IsSuperAdmin bool                `json:"isSuperAdmin"`
	Tenants      []TenantWithModules `json:"tenants"`
}

// PlatformAdmin represents a row in core.platform_admins joined with core.users.
type PlatformAdmin struct {
	UserID    uuid.UUID  `json:"user_id"`
	IsActive  bool       `json:"is_active"`
	GrantedBy *uuid.UUID `json:"granted_by,omitempty"`
	Notes     *string    `json:"notes,omitempty"`
	User      *User      `json:"user,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// AdminUpdateTenantRequest updates tenant status, name, address, or GPS location as a platform super admin.
type AdminUpdateTenantRequest struct {
	Name            string   `json:"name"`
	IsActive        *bool    `json:"is_active"`
	LegalName       *string  `json:"legal_name"`
	GSTIN           *string  `json:"gstin"`
	StateCode       *string  `json:"state_code"`
	Timezone        string   `json:"timezone"`
	AddressLine1    *string  `json:"address_line1"`
	AddressLine2    *string  `json:"address_line2"`
	City            *string  `json:"city"`
	State           *string  `json:"state"`
	Pincode         *string  `json:"pincode"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	ClearLocation   bool     `json:"clear_location"`
	GeofenceRadiusM *int     `json:"geofence_radius_m"`
}

// AdminModuleRequest sets module enabled state and config for a specific tenant.
type AdminModuleRequest struct {
	IsEnabled bool            `json:"is_enabled"`
	Config    json.RawMessage `json:"config"`
}

// GrantPlatformAdminRequest grants super-admin privileges to an existing or looked-up user.
type GrantPlatformAdminRequest struct {
	UserID     *uuid.UUID `json:"user_id"`
	UserEmail  *string    `json:"user_email"`
	UserMobile *string    `json:"user_mobile"`
	Notes      *string    `json:"notes"`
}

// ValidUnitTypes lists supported spatial unit types.
var ValidUnitTypes = map[string]bool{
	"flat":   true,
	"villa":  true,
	"shop":   true,
	"office": true,
	"dock":   true,
	"other":  true,
}

// ValidOccupancyModes lists supported unit occupancy modes.
var ValidOccupancyModes = map[string]bool{
	"owner":  true,
	"tenant": true,
	"vacant": true,
}

// ValidUnitRoles lists supported unit membership roles.
var ValidUnitRoles = map[string]bool{
	"member_admin": true,
	"member":       true,
	"tenant_admin": true,
	"tenant":       true,
}

// UnitMemberSummary provides lightweight member preview metadata for unit directory cards.
type UnitMemberSummary struct {
	UserID        uuid.UUID `json:"user_id"`
	UserName      string    `json:"user_name"`
	UserMobile    *string   `json:"user_mobile,omitempty"`
	Role          string    `json:"role"`
	CanApprove    bool      `json:"can_approve"`
	NotifyEnabled bool      `json:"notify_enabled"`
}

// Unit represents a reusable spatial unit (flat, villa, shop, office, dock).
type Unit struct {
	UnitID               uuid.UUID           `json:"unit_id"`
	TenantID             uuid.UUID           `json:"tenant_id"`
	BlockTower           string              `json:"block_tower"`
	Floor                string              `json:"floor"`
	UnitCode             string              `json:"unit_code"`
	Name                 string              `json:"name"`
	UnitType             string              `json:"unit_type"`
	OccupancyMode        string              `json:"occupancy_mode"`
	IsActive             bool                `json:"is_active"`
	Metadata             json.RawMessage     `json:"metadata"`
	MemberCount          int                 `json:"member_count"`
	ActiveOccupantCount  int                 `json:"active_occupant_count"`
	PrimaryContactName   *string             `json:"primary_contact_name,omitempty"`
	PrimaryContactMobile *string             `json:"primary_contact_mobile,omitempty"`
	PrimaryContactRole   *string             `json:"primary_contact_role,omitempty"`
	Members              []UnitMemberSummary `json:"members"`
	CreatedAt            time.Time           `json:"created_at"`
	UpdatedAt            time.Time           `json:"updated_at"`
}

// PublicUnit exposes non-PII spatial metadata for public gate QR selection.
type PublicUnit struct {
	UnitID        uuid.UUID `json:"unit_id"`
	BlockTower    string    `json:"block_tower"`
	Floor         string    `json:"floor"`
	UnitCode      string    `json:"unit_code"`
	Name          string    `json:"name"`
	UnitType      string    `json:"unit_type"`
	OccupancyMode string    `json:"occupancy_mode"`
}

// UnitMembership binds a core.users account to a core.units row with a unit role.
type UnitMembership struct {
	UnitMembershipID uuid.UUID       `json:"unit_membership_id"`
	TenantID         uuid.UUID       `json:"tenant_id"`
	UnitID           uuid.UUID       `json:"unit_id"`
	UserID           uuid.UUID       `json:"user_id"`
	Role             string          `json:"role"`
	CanApprove       bool            `json:"can_approve"`
	NotifyEnabled    bool            `json:"notify_enabled"`
	IsActive         bool            `json:"is_active"`
	MoveInDate       *string         `json:"move_in_date,omitempty"`
	MoveOutDate      *string         `json:"move_out_date,omitempty"`
	Metadata         json.RawMessage `json:"metadata"`
	User             *User           `json:"user,omitempty"`
	Unit             *Unit           `json:"unit,omitempty"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

// UnitRecipient represents a resolved notification/approval recipient for a unit.
type UnitRecipient struct {
	UnitMembershipID uuid.UUID `json:"unit_membership_id"`
	TenantID         uuid.UUID `json:"tenant_id"`
	UnitID           uuid.UUID `json:"unit_id"`
	UserID           uuid.UUID `json:"user_id"`
	Role             string    `json:"role"`
	UserName         string    `json:"user_name"`
	UserMobile       *string   `json:"user_mobile,omitempty"`
	UserEmail        *string   `json:"user_email,omitempty"`
}

// PushSubscription stores Web Push (VAPID) browser subscription credentials.
type PushSubscription struct {
	SubscriptionID uuid.UUID `json:"subscription_id"`
	TenantID       uuid.UUID `json:"tenant_id"`
	UserID         uuid.UUID `json:"user_id"`
	Endpoint       string    `json:"endpoint"`
	P256dh         string    `json:"p256dh"`
	AuthKey        string    `json:"auth_key"`
	UserAgent      *string   `json:"user_agent,omitempty"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
}

type CreateUnitRequest struct {
	BlockTower    string          `json:"block_tower"`
	Floor         string          `json:"floor"`
	UnitCode      string          `json:"unit_code"`
	Name          string          `json:"name"`
	UnitType      string          `json:"unit_type"`
	OccupancyMode string          `json:"occupancy_mode"`
	IsActive      *bool           `json:"is_active"`
	Metadata      json.RawMessage `json:"metadata"`
}

type UpdateUnitRequest struct {
	BlockTower    string          `json:"block_tower"`
	Floor         string          `json:"floor"`
	UnitCode      string          `json:"unit_code"`
	Name          string          `json:"name"`
	UnitType      string          `json:"unit_type"`
	OccupancyMode string          `json:"occupancy_mode"`
	IsActive      *bool           `json:"is_active"`
	Metadata      json.RawMessage `json:"metadata"`
}

type UpsertUnitMembershipRequest struct {
	UserID        *uuid.UUID      `json:"user_id"`
	UserName      string          `json:"user_name"`
	UserMobile    *string         `json:"user_mobile"`
	UserEmail     *string         `json:"user_email"`
	Role          string          `json:"role"`
	CanApprove    *bool           `json:"can_approve"`
	NotifyEnabled *bool           `json:"notify_enabled"`
	IsActive      *bool           `json:"is_active"`
	MoveInDate    *string         `json:"move_in_date"`
	MoveOutDate   *string         `json:"move_out_date"`
	Metadata      json.RawMessage `json:"metadata"`
}

type BulkUnitItem struct {
	BlockTower    string          `json:"block_tower"`
	Floor         string          `json:"floor"`
	UnitCode      string          `json:"unit_code"`
	Name          string          `json:"name"`
	UnitType      string          `json:"unit_type"`
	OccupancyMode string          `json:"occupancy_mode"`
	IsActive      *bool           `json:"is_active"`
	Metadata      json.RawMessage `json:"metadata"`
}

type BulkUnitsRequest struct {
	DryRun      bool           `json:"dryRun"`
	DryRunSnake *bool          `json:"dry_run"`
	Units       []BulkUnitItem `json:"units"`
}

type BulkUnitError struct {
	Row      int    `json:"row"`
	UnitCode string `json:"unit_code,omitempty"`
	Field    string `json:"field,omitempty"`
	Message  string `json:"message"`
}

type BulkUnitPreviewItem struct {
	Row           int    `json:"row"`
	Action        string `json:"action"` // create | update | error
	BlockTower    string `json:"block_tower"`
	Floor         string `json:"floor"`
	UnitCode      string `json:"unit_code"`
	Name          string `json:"name"`
	UnitType      string `json:"unit_type"`
	OccupancyMode string `json:"occupancy_mode"`
}

type BulkUnitsResponse struct {
	DryRun     bool                  `json:"dryRun"`
	Total      int                   `json:"total"`
	ValidCount int                   `json:"valid_count"`
	ErrorCount int                   `json:"error_count"`
	Upserted   int                   `json:"upserted"`
	Preview    []BulkUnitPreviewItem `json:"preview,omitempty"`
	Errors     []BulkUnitError       `json:"errors"`
	Units      []Unit                `json:"units,omitempty"`
}

type UpsertPushSubscriptionRequest struct {
	Endpoint  string  `json:"endpoint"`
	P256dh    string  `json:"p256dh"`
	AuthKey   string  `json:"auth_key"`
	UserAgent *string `json:"user_agent"`
}

type DeletePushSubscriptionRequest struct {
	Endpoint string `json:"endpoint"`
}

type TestPushNotificationResponse struct {
	Sent         int  `json:"sent"`
	Failed       int  `json:"failed"`
	SSEDelivered bool `json:"sseDelivered"`
	VAPIDEnabled bool `json:"vapidEnabled"`
}

// UnitInvite represents a reusable self-onboarding invite link for a spatial unit.
type UnitInvite struct {
	InviteID        uuid.UUID  `json:"invite_id"`
	TenantID        uuid.UUID  `json:"tenant_id"`
	UnitID          uuid.UUID  `json:"unit_id"`
	Role            string     `json:"role"`
	InviteCode      string     `json:"invite_code"`
	MaxUses         int        `json:"max_uses"`
	UsedCount       int        `json:"used_count"`
	ExpiresAt       time.Time  `json:"expires_at"`
	IsActive        bool       `json:"is_active"`
	CreatedByUserID *uuid.UUID `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// PublicUnitInvite is the redacted invite summary returned without auth before sign-in/redemption.
type PublicUnitInvite struct {
	TenantName string    `json:"tenant_name"`
	UnitCode   string    `json:"unit_code"`
	BlockTower string    `json:"block_tower"`
	Floor      string    `json:"floor"`
	Role       string    `json:"role"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type PublicUnitInviteRecord struct {
	UnitInvite
	TenantName     string
	TenantIsActive bool
	UnitCode       string
	BlockTower     string
	Floor          string
	UnitIsActive   bool
}

type CreateUnitInviteRequest struct {
	Role           string `json:"role"`
	MaxUses        int    `json:"max_uses"`
	ExpiresInHours int    `json:"expires_in_hours"`
}

type RedeemUnitInviteResponse struct {
	Invite     UnitInvite     `json:"invite"`
	Membership UnitMembership `json:"membership"`
	TenantID   uuid.UUID      `json:"tenant_id"`
	UnitCode   string         `json:"unit_code"`
}

// CoreDashboardSummary holds tenant-scoped spatial unit, membership, and invite aggregates.
type CoreDashboardSummary struct {
	TotalUnits        int `json:"total_units"`
	OwnerUnits        int `json:"owner_units"`
	TenantUnits       int `json:"tenant_units"`
	VacantUnits       int `json:"vacant_units"`
	ActiveMemberships int `json:"active_memberships"`
	ActiveInvites     int `json:"active_invites"`
}

// GateDashboardSummary holds strictly non-PII gate traffic aggregates.
type GateDashboardSummary struct {
	CurrentlyInsideCount     int `json:"currently_inside_count"`
	PendingApprovalsCount    int `json:"pending_approvals_count"`
	TodayCheckinsCount       int `json:"today_checkins_count"`
	TodayCheckoutsCount      int `json:"today_checkouts_count"`
	ActiveFrequentStaffCount int `json:"active_frequent_staff_count"`
}

// DashboardPaymentTotal aggregates today's captured payments by method in integer paise.
type DashboardPaymentTotal struct {
	PaymentMethod string `json:"payment_method"`
	AmountPaise   int64  `json:"amount_paise"`
	Count         int    `json:"count"`
}

// POSDashboardSummary holds live restaurant KPI totals in integer paise.
type POSDashboardSummary struct {
	TodayNetSalesPaise  int64                   `json:"today_net_sales_paise"`
	TodayInvoiceCount   int                     `json:"today_invoice_count"`
	OpenOrdersCount     int                     `json:"open_orders_count"`
	ActiveKotsCount     int                     `json:"active_kots_count"`
	OccupiedTablesCount int                     `json:"occupied_tables_count"`
	TotalTablesCount    int                     `json:"total_tables_count"`
	PaymentsByMethod    []DashboardPaymentTotal `json:"payments_by_method"`
}

// WorkspaceDashboardResponse returns active module summaries for the current tenant.
type WorkspaceDashboardResponse struct {
	TenantID       uuid.UUID             `json:"tenant_id"`
	Date           string                `json:"date"`
	Timezone       string                `json:"timezone"`
	EnabledModules []string              `json:"enabled_modules"`
	Core           CoreDashboardSummary  `json:"core"`
	Gate           *GateDashboardSummary `json:"gate,omitempty"`
	POS            *POSDashboardSummary  `json:"pos,omitempty"`
}
