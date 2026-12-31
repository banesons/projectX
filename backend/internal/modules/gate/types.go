package gate

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/core"
)

type Site struct {
	SiteID          uuid.UUID       `json:"site_id"`
	TenantID        uuid.UUID       `json:"tenant_id"`
	Name            string          `json:"name"`
	Code            string          `json:"code"`
	Address         *string         `json:"address,omitempty"`
	Timezone        string          `json:"timezone"`
	Latitude        *float64        `json:"latitude,omitempty"`
	Longitude       *float64        `json:"longitude,omitempty"`
	GeofenceRadiusM int             `json:"geofence_radius_m"`
	IsActive        bool            `json:"is_active"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Gate struct {
	GateID            uuid.UUID       `json:"gate_id"`
	TenantID          uuid.UUID       `json:"tenant_id"`
	SiteID            uuid.UUID       `json:"site_id"`
	Name              string          `json:"name"`
	Code              string          `json:"code"`
	GateType          string          `json:"gate_type"`
	QRMode            string          `json:"qr_mode"`
	StaticQRToken     string          `json:"static_qr_token,omitempty"`
	StaticRequiresPIN bool            `json:"static_requires_pin"`
	QRSecret          string          `json:"-"`
	IsActive          bool            `json:"is_active"`
	Metadata          json.RawMessage `json:"metadata"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// PublicGateInfo holds validated public gate & site metadata (qrSecret stays internal).
type PublicGateInfo struct {
	GateID            uuid.UUID
	TenantID          uuid.UUID
	SiteID            uuid.UUID
	GateName          string
	GateCode          string
	SiteName          string
	SiteTimezone      string
	SiteLatitude      *float64
	SiteLongitude     *float64
	GeofenceRadiusM   int
	TenantName        string
	QRMode            string
	StaticQRToken     string
	StaticRequiresPIN bool
	QRSecret          string
}

type Destination struct {
	DestinationID   uuid.UUID       `json:"destination_id"`
	TenantID        uuid.UUID       `json:"tenant_id"`
	SiteID          uuid.UUID       `json:"site_id"`
	UnitID          *uuid.UUID      `json:"unit_id,omitempty"`
	Name            string          `json:"name"`
	Code            string          `json:"code"`
	DestinationType string          `json:"destination_type"`
	HostUserID      *uuid.UUID      `json:"host_user_id,omitempty"`
	IsActive        bool            `json:"is_active"`
	Metadata        json.RawMessage `json:"metadata"`
	CreatedAt       time.Time       `json:"created_at"`
	UpdatedAt       time.Time       `json:"updated_at"`
}

type Pass struct {
	PassID                 uuid.UUID       `json:"pass_id"`
	TenantID               uuid.UUID       `json:"tenant_id"`
	SiteID                 uuid.UUID       `json:"site_id"`
	DestinationID          *uuid.UUID      `json:"destination_id,omitempty"`
	UnitID                 *uuid.UUID      `json:"unit_id,omitempty"`
	GateID                 *uuid.UUID      `json:"gate_id,omitempty"`
	PollToken              *string         `json:"poll_token,omitempty"`
	VisitorUserID          uuid.UUID       `json:"visitor_user_id"`
	HostUserID             *uuid.UUID      `json:"host_user_id,omitempty"`
	VisitorName            string          `json:"visitor_name"`
	VisitorMobile          *string         `json:"visitor_mobile,omitempty"`
	PassCode               string          `json:"pass_code"`
	PassType               string          `json:"pass_type"`
	EntryMode              string          `json:"entry_mode"`
	Status                 string          `json:"status"`
	Purpose                *string         `json:"purpose,omitempty"`
	VehicleNumber          *string         `json:"vehicle_number,omitempty"`
	ValidFrom              time.Time       `json:"valid_from"`
	ValidUntil             time.Time       `json:"valid_until"`
	MaxUses                *int            `json:"max_uses,omitempty"`
	UsedCount              int             `json:"used_count"`
	ApprovalExpiresAt      *time.Time      `json:"approval_expires_at,omitempty"`
	Schedule               json.RawMessage `json:"schedule"`
	ApprovedBy             *uuid.UUID      `json:"approved_by,omitempty"`
	ApprovedAt             *time.Time      `json:"approved_at,omitempty"`
	CheckedInAt            *time.Time      `json:"checked_in_at,omitempty"`
	CheckedOutAt           *time.Time      `json:"checked_out_at,omitempty"`
	CheckoutReason         *string         `json:"checkout_reason,omitempty"`
	LastLocationAt         *time.Time      `json:"last_location_at,omitempty"`
	OutsideGeofenceStrikes int             `json:"outside_geofence_strikes"`
	VisitorPhotoPath       *string         `json:"visitor_photo_path,omitempty"`
	VisitorPhotoURL        *string         `json:"visitor_photo_url,omitempty"`
	CanDecide              bool            `json:"can_decide"`
	Metadata               json.RawMessage `json:"metadata"`
	CreatedBy              *uuid.UUID      `json:"created_by,omitempty"`
	CreatedAt              time.Time       `json:"created_at"`
	UpdatedAt              time.Time       `json:"updated_at"`
}

type PassUnit struct {
	PassID        uuid.UUID `json:"pass_id"`
	UnitID        uuid.UUID `json:"unit_id"`
	TenantID      uuid.UUID `json:"tenant_id"`
	NotifyOnEntry bool      `json:"notify_on_entry"`
	BlockTower    string    `json:"block_tower,omitempty"`
	Floor         string    `json:"floor,omitempty"`
	UnitCode      string    `json:"unit_code,omitempty"`
	UnitName      string    `json:"unit_name,omitempty"`
	OccupancyMode string    `json:"occupancy_mode,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type GateEvent struct {
	EventID          uuid.UUID       `json:"event_id"`
	TenantID         uuid.UUID       `json:"tenant_id"`
	SiteID           uuid.UUID       `json:"site_id"`
	GateID           *uuid.UUID      `json:"gate_id,omitempty"`
	PassID           *uuid.UUID      `json:"pass_id,omitempty"`
	DestinationID    *uuid.UUID      `json:"destination_id,omitempty"`
	VisitorUserID    uuid.UUID       `json:"visitor_user_id"`
	GuardUserID      *uuid.UUID      `json:"guard_user_id,omitempty"`
	VisitorName      string          `json:"visitor_name"`
	VisitorMobile    *string         `json:"visitor_mobile,omitempty"`
	EventType        string          `json:"event_type"`
	Notes            *string         `json:"notes,omitempty"`
	VisitorPhotoPath *string         `json:"visitor_photo_path,omitempty"`
	VisitorPhotoURL  *string         `json:"visitor_photo_url,omitempty"`
	Metadata         json.RawMessage `json:"metadata"`
	OccurredAt       time.Time       `json:"occurred_at"`
	CreatedAt        time.Time       `json:"created_at"`
}

type CreateSiteRequest struct {
	Name            string          `json:"name"`
	Code            string          `json:"code"`
	Address         *string         `json:"address"`
	Timezone        string          `json:"timezone"`
	Latitude        *float64        `json:"latitude"`
	Longitude       *float64        `json:"longitude"`
	GeofenceRadiusM int             `json:"geofence_radius_m"`
	Metadata        json.RawMessage `json:"metadata"`
}

type UpdateSiteRequest struct {
	Name            string   `json:"name"`
	Address         *string  `json:"address"`
	Timezone        string   `json:"timezone"`
	Latitude        *float64 `json:"latitude"`
	Longitude       *float64 `json:"longitude"`
	ClearLocation   bool     `json:"clear_location"`
	GeofenceRadiusM *int     `json:"geofence_radius_m"`
	IsActive        *bool    `json:"is_active"`
}

type CreateGateRequest struct {
	SiteID            uuid.UUID       `json:"site_id"`
	Name              string          `json:"name"`
	Code              string          `json:"code"`
	GateType          string          `json:"gate_type"`
	QRMode            string          `json:"qr_mode"`
	StaticRequiresPIN bool            `json:"static_requires_pin"`
	Metadata          json.RawMessage `json:"metadata"`
}

type CreateDestinationRequest struct {
	SiteID          uuid.UUID       `json:"site_id"`
	UnitID          *uuid.UUID      `json:"unit_id"`
	Name            string          `json:"name"`
	Code            string          `json:"code"`
	DestinationType string          `json:"destination_type"`
	HostUserID      *uuid.UUID      `json:"host_user_id"`
	Metadata        json.RawMessage `json:"metadata"`
}

type CreatePassRequest struct {
	SiteID        uuid.UUID       `json:"site_id"`
	DestinationID *uuid.UUID      `json:"destination_id"`
	UnitID        *uuid.UUID      `json:"unit_id"`
	VisitorName   string          `json:"visitor_name"`
	VisitorMobile *string         `json:"visitor_mobile"`
	VisitorEmail  *string         `json:"visitor_email"`
	HostUserID    *uuid.UUID      `json:"host_user_id"`
	PassType      string          `json:"pass_type"`
	Purpose       *string         `json:"purpose"`
	VehicleNumber *string         `json:"vehicle_number"`
	ValidFrom     *time.Time      `json:"valid_from"`
	ValidUntil    *time.Time      `json:"valid_until"`
	PreApprove    bool            `json:"pre_approve"`
	Metadata      json.RawMessage `json:"metadata"`
}

type PassDecisionRequest struct {
	Notes    *string         `json:"notes"`
	Metadata json.RawMessage `json:"metadata"`
}

type GateScanRequest struct {
	GateID   *uuid.UUID      `json:"gate_id"`
	Notes    *string         `json:"notes"`
	Metadata json.RawMessage `json:"metadata"`
}

// PublicPass is the read-only visitor pass view rendered by the SSR /pass/[id] route.
type PublicPass struct {
	PassID          uuid.UUID  `json:"pass_id"`
	PassCode        string     `json:"pass_code"`
	PassType        string     `json:"pass_type"`
	Status          string     `json:"status"`
	VisitorName     string     `json:"visitor_name"`
	TenantName      string     `json:"tenant_name"`
	SiteName        string     `json:"site_name"`
	DestinationName string     `json:"destination_name,omitempty"`
	Purpose         *string    `json:"purpose,omitempty"`
	VehicleNumber   *string    `json:"vehicle_number,omitempty"`
	ValidFrom       time.Time  `json:"valid_from"`
	ValidUntil      time.Time  `json:"valid_until"`
	CheckedInAt     *time.Time `json:"checked_in_at,omitempty"`
	CheckedOutAt    *time.Time `json:"checked_out_at,omitempty"`
}

// GateQRTokenResponse returns both rotating dynamic QR payload and static poster token.
type GateQRTokenResponse struct {
	GateID            uuid.UUID `json:"gate_id"`
	SiteID            uuid.UUID `json:"site_id"`
	GateName          string    `json:"gate_name"`
	QRMode            string    `json:"qr_mode"`
	DynamicToken      string    `json:"dynamic_token,omitempty"`
	DynamicQRPath     string    `json:"dynamic_qr_path,omitempty"`
	ExpiresAt         time.Time `json:"expires_at"`
	TTLSeconds        int       `json:"ttl_seconds"`
	StaticQRToken     string    `json:"static_qr_token,omitempty"`
	StaticQRPath      string    `json:"static_qr_path,omitempty"`
	StaticRequiresPIN bool      `json:"static_requires_pin"`
	RotatingPIN       string    `json:"rotating_pin,omitempty"`
}

type PublicScanResponse struct {
	GateID            uuid.UUID `json:"gate_id"`
	SiteID            uuid.UUID `json:"site_id"`
	TenantName        string    `json:"tenant_name"`
	SiteName          string    `json:"site_name"`
	GateName          string    `json:"gate_name"`
	GateMode          string    `json:"gate_mode"` // static | dynamic
	QRMode            string    `json:"qr_mode"`   // static | dynamic | both
	StaticRequiresPIN bool      `json:"static_requires_pin"`
	GeofenceRequired  bool      `json:"geofence_required"`
	GeofenceRadiusM   int       `json:"geofence_radius_m"`
}

type PublicOTPRequestInput struct {
	Token     string   `json:"token"`
	Mobile    string   `json:"mobile"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type PublicOTPRequestResponse struct {
	Sent             bool   `json:"sent"`
	Mode             string `json:"mode"`
	Mobile           string `json:"mobile"`
	ExpiresInSeconds int    `json:"expires_in_seconds"`
}

type PublicOTPVerifyInput struct {
	Token     string   `json:"token"`
	Mobile    string   `json:"mobile"`
	OTP       string   `json:"otp"`
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	AccuracyM *float64 `json:"accuracy_m"`
}

type PublicOTPVerifyResponse struct {
	VisitorSessionToken string            `json:"visitor_session_token"`
	Mobile              string            `json:"mobile"`
	ExistingName        string            `json:"existing_name"`
	IsReturningVisitor  bool              `json:"is_returning_visitor"`
	Units               []core.PublicUnit `json:"units"`
}

type PublicGateRequestInput struct {
	Token               string          `json:"token"`
	VisitorSessionToken string          `json:"visitor_session_token"`
	GatePIN             string          `json:"gate_pin"`
	UnitID              uuid.UUID       `json:"unit_id"`
	VisitorName         string          `json:"visitor_name"`
	VisitorMobile       string          `json:"visitor_mobile"`
	PassType            string          `json:"pass_type"`
	Purpose             *string         `json:"purpose"`
	VehicleNumber       *string         `json:"vehicle_number"`
	Latitude            *float64        `json:"latitude"`
	Longitude           *float64        `json:"longitude"`
	AccuracyM           *float64        `json:"accuracy_m"`
	VisitorPhotoPath    *string         `json:"visitor_photo_path"`
	Metadata            json.RawMessage `json:"metadata"`
}

type PublicGateRequestResponse struct {
	PassID            uuid.UUID `json:"pass_id"`
	Status            string    `json:"status"`
	ApprovalExpiresAt time.Time `json:"approval_expires_at"`
	PollToken         string    `json:"poll_token"`
	UnitCode          string    `json:"unit_code"`
	GateName          string    `json:"gate_name"`
	VisitorName       string    `json:"visitor_name"`
}

type PublicRequestStatusResponse struct {
	PassID            uuid.UUID  `json:"pass_id"`
	Status            string     `json:"status"`
	ApprovalExpiresAt *time.Time `json:"approval_expires_at,omitempty"`
	PassCode          string     `json:"pass_code,omitempty"`
	FallbackAction    string     `json:"fallback_action,omitempty"`
	VisitorName       string     `json:"visitor_name"`
	CheckedInAt       *time.Time `json:"checked_in_at,omitempty"`
}

type DecidePassRequest struct {
	Decision string          `json:"decision"` // approve | reject
	Notes    *string         `json:"notes"`
	Metadata json.RawMessage `json:"metadata"`
}

type PreApprovePassRequest struct {
	SiteID        uuid.UUID       `json:"site_id"`
	UnitID        *uuid.UUID      `json:"unit_id"`
	DestinationID *uuid.UUID      `json:"destination_id"`
	VisitorName   string          `json:"visitor_name"`
	VisitorMobile *string         `json:"visitor_mobile"`
	PassType      string          `json:"pass_type"`
	Purpose       *string         `json:"purpose"`
	VehicleNumber *string         `json:"vehicle_number"`
	TTLMinutes    int             `json:"ttl_minutes"`
	MaxUses       *int            `json:"max_uses"`
	Metadata      json.RawMessage `json:"metadata"`
}

type PublicRedeemCodeRequest struct {
	Token   string `json:"token"`
	Code    string `json:"code"`
	GatePIN string `json:"gate_pin"`
}

type VerifyCodeRequest struct {
	SiteID  uuid.UUID  `json:"site_id"`
	GateID  *uuid.UUID `json:"gate_id"`
	Code    string     `json:"code"`
	CheckIn *bool      `json:"check_in"`
	Notes   *string    `json:"notes"`
}

type StaffSchedule struct {
	Days  []int  `json:"days"`  // 0=Sun..6=Sat (7 also accepted as Sun)
	Start string `json:"start"` // "HH:MM"
	End   string `json:"end"`   // "HH:MM"
}

type FrequentStaffRequest struct {
	SiteID        uuid.UUID       `json:"site_id"`
	UnitID        *uuid.UUID      `json:"unit_id"`
	UnitIDs       []uuid.UUID     `json:"unit_ids"`
	VisitorName   string          `json:"visitor_name"`
	VisitorMobile *string         `json:"visitor_mobile"`
	PassType      string          `json:"pass_type"`
	Purpose       *string         `json:"purpose"`
	VehicleNumber *string         `json:"vehicle_number"`
	ValidFrom     *time.Time      `json:"valid_from"`
	ValidUntil    *time.Time      `json:"valid_until"`
	Schedule      json.RawMessage `json:"schedule"`
	NotifyOnEntry *bool           `json:"notify_on_entry"`
	Metadata      json.RawMessage `json:"metadata"`
}

type UpdatePassUnitsRequest struct {
	UnitIDs       []uuid.UUID `json:"unit_ids"`
	NotifyOnEntry *bool       `json:"notify_on_entry"`
}

type CheckedInPassWithSiteTZ struct {
	Pass
	SiteTimezone string `json:"site_timezone"`
}

type DataExportRequest struct {
	RequestID         uuid.UUID  `json:"request_id"`
	TenantID          uuid.UUID  `json:"tenant_id"`
	TenantName        string     `json:"tenant_name,omitempty"`
	TenantTimezone    string     `json:"tenant_timezone,omitempty"`
	RequestedByUserID uuid.UUID  `json:"requested_by_user_id"`
	RequestedByName   string     `json:"requested_by_name,omitempty"`
	FromDate          string     `json:"from_date"`
	ToDate            string     `json:"to_date"`
	UnitID            *uuid.UUID `json:"unit_id,omitempty"`
	UnitCode          string     `json:"unit_code,omitempty"`
	Reason            string     `json:"reason"`
	Status            string     `json:"status"`
	ReviewedByUserID  *uuid.UUID `json:"reviewed_by_user_id,omitempty"`
	ReviewedAt        *time.Time `json:"reviewed_at,omitempty"`
	ReviewNotes       *string    `json:"review_notes,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type CreateDataExportRequest struct {
	FromDate string     `json:"from_date"`
	ToDate   string     `json:"to_date"`
	UnitID   *uuid.UUID `json:"unit_id"`
	Reason   string     `json:"reason"`
}

type DecideDataExportRequest struct {
	Decision string  `json:"decision"` // approve | reject
	Notes    *string `json:"notes"`
}

type ExportPassRow struct {
	Pass
	UnitCode string `json:"unit_code"`
	SiteName string `json:"site_name"`
}

type PublicLocationPingRequest struct {
	PollToken string  `json:"poll_token"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	AccuracyM float64 `json:"accuracy_m"`
}

type PublicLocationPingResponse struct {
	PassID                 uuid.UUID `json:"pass_id"`
	Status                 string    `json:"status"`
	AutoCheckedOut         bool      `json:"auto_checked_out"`
	Ignored                bool      `json:"ignored,omitempty"`
	IgnoreReason           string    `json:"ignore_reason,omitempty"`
	DistanceM              float64   `json:"distance_m,omitempty"`
	GeofenceRadiusM        int       `json:"geofence_radius_m,omitempty"`
	OutsideGeofenceStrikes int       `json:"outside_geofence_strikes"`
}

type PublicVisitorPhotoUploadResponse struct {
	PhotoPath string `json:"photo_path"`
}

type SitePassSummaryItem struct {
	Pass
	UnitCode string `json:"unit_code"`
}

type SiteSummaryResponse struct {
	SiteID                uuid.UUID             `json:"site_id"`
	SiteName              string                `json:"site_name"`
	SiteTimezone          string                `json:"site_timezone"`
	CurrentlyInsideCount  int                   `json:"currently_inside_count"`
	PendingApprovalsCount int                   `json:"pending_approvals_count"`
	TodayCheckinsCount    int                   `json:"today_checkins_count"`
	TodayCheckoutsCount   int                   `json:"today_checkouts_count"`
	AutoCheckoutsToday    int                   `json:"auto_checkouts_today"`
	CurrentlyInside       []SitePassSummaryItem `json:"currently_inside"`
}
