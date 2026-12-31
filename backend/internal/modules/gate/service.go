package gate

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
	"projectx/backend/internal/storage"
)

var (
	validGateTypes = map[string]bool{"entry": true, "exit": true, "mixed": true, "vehicle": true, "pedestrian": true}
	validPassTypes = map[string]bool{"visitor": true, "delivery": true, "cab": true, "contractor": true, "staff": true, "vip": true}
	validQRModes   = map[string]bool{"static": true, "dynamic": true, "both": true}
)

// UnitCoordinator provides unit lookup, occupancy-aware recipient resolution, and user lookup without tight coupling.
type UnitCoordinator interface {
	GetUnit(ctx context.Context, tenantID, unitID uuid.UUID) (core.Unit, error)
	ListPublicActiveUnits(ctx context.Context, tenantID uuid.UUID) ([]core.PublicUnit, error)
	ListUserUnitMemberships(ctx context.Context, tenantID, userID uuid.UUID) ([]core.UnitMembership, error)
	ResolveUnitApprovalRecipients(ctx context.Context, tenantID, unitID uuid.UUID) ([]core.UnitRecipient, error)
	IsUserUnitApprover(ctx context.Context, tenantID, unitID, userID uuid.UUID) (bool, error)
	GetUserByID(ctx context.Context, userID uuid.UUID) (core.User, error)
}

// TenantProvider supplies workspace address and default GPS coordinates for site inheritance.
type TenantProvider interface {
	GetTenant(ctx context.Context, tenantID uuid.UUID) (core.Tenant, error)
}

// Service implements Gate Management business rules, snapshots, and state transitions.
type Service struct {
	repo           Repository
	guests         core.GuestResolver
	tenants        TenantProvider
	units          UnitCoordinator
	audit          AuditLogger
	notifier       core.Notifier
	sseHub         *core.SSEHub
	limiter        *RateLimiter
	otp            OTPProvider
	storage        storage.ObjectStorage
	bypassGeofence bool
	nowFn          func() time.Time
}

// NewService constructs a gate Service.
func NewService(repo Repository, guests core.GuestResolver) *Service {
	nowFn := time.Now
	var tp TenantProvider
	if p, ok := guests.(TenantProvider); ok {
		tp = p
	}
	return &Service{
		repo:    repo,
		guests:  guests,
		tenants: tp,
		limiter: NewRateLimiter(nowFn),
		otp:     StaticOTPProvider{},
		nowFn:   nowFn,
	}
}

// SetTenantProvider overrides the workspace lookup used to auto-inherit address and GPS on new sites.
func (s *Service) SetTenantProvider(tp TenantProvider) {
	s.tenants = tp
}

// SetOTPProvider configures the visitor mobile OTP verification backend.
func (s *Service) SetOTPProvider(p OTPProvider) {
	if p != nil {
		s.otp = p
	}
}

// SetStorage configures the object storage backend used for private visitor photos and signed URLs.
func (s *Service) SetStorage(st storage.ObjectStorage) {
	s.storage = st
}

// SetBypassGeofence allows bypassing gate GPS checks strictly for off-site dev testing.
func (s *Service) SetBypassGeofence(bypass bool) {
	s.bypassGeofence = bypass
}

// SetUnitCoordinator wires reusable core.units support into the gate service.
func (s *Service) SetUnitCoordinator(units UnitCoordinator) {
	s.units = units
}

// SetAuditLogger wires audit logging for gate compliance workflows.
func (s *Service) SetAuditLogger(audit AuditLogger) {
	s.audit = audit
}

// SetNotifier wires the pluggable Notifier and optional SSEHub into the gate service.
func (s *Service) SetNotifier(notifier core.Notifier, hub *core.SSEHub) {
	s.notifier = notifier
	s.sseHub = hub
}

// SetNowFunc overrides clock (for deterministic unit/integration tests).
func (s *Service) SetNowFunc(fn func() time.Time) {
	s.nowFn = fn
	s.limiter = NewRateLimiter(fn)
}

func validateJSONObject(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	if len(raw) > 16*1024 {
		return nil, httpx.NewError(http.StatusBadRequest, "metadata_too_large", "metadata must be 16KB or smaller")
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_metadata", "metadata must be a valid JSON object")
	}
	return raw, nil
}

func generatePassCode() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "GP-" + strings.ToUpper(hex.EncodeToString(b[:]))
}

func (s *Service) CreateSite(ctx context.Context, tenantID, actorID uuid.UUID, req CreateSiteRequest) (Site, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.Name == "" || req.Code == "" {
		return Site{}, httpx.NewError(http.StatusBadRequest, "invalid_site", "name and code are required")
	}

	needsAddress := req.Address == nil || strings.TrimSpace(*req.Address) == ""
	needsCoords := req.Latitude == nil && req.Longitude == nil
	needsRadius := req.GeofenceRadiusM == 0
	if s.tenants != nil && (needsAddress || needsCoords || needsRadius) {
		if t, err := s.tenants.GetTenant(ctx, tenantID); err == nil {
			if needsAddress {
				req.Address = t.FormattedAddress()
			}
			if needsCoords && t.Latitude != nil && t.Longitude != nil {
				lat := *t.Latitude
				lng := *t.Longitude
				req.Latitude = &lat
				req.Longitude = &lng
			}
			if needsRadius && t.GeofenceRadiusM > 0 {
				req.GeofenceRadiusM = t.GeofenceRadiusM
			}
		}
	}

	radius, err := validateSiteCoordinates(req.Latitude, req.Longitude, req.GeofenceRadiusM)
	if err != nil {
		return Site{}, err
	}
	req.GeofenceRadiusM = radius
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Site{}, err
	}
	req.Metadata = meta
	return s.repo.CreateSite(ctx, tenantID, actorID, req)
}

func (s *Service) ListSites(ctx context.Context, tenantID, actorID uuid.UUID) ([]Site, error) {
	return s.repo.ListSites(ctx, tenantID, actorID)
}

func (s *Service) CreateGate(ctx context.Context, tenantID, actorID uuid.UUID, req CreateGateRequest) (Gate, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.GateType == "" {
		req.GateType = "mixed"
	}
	if req.QRMode == "" {
		req.QRMode = "both"
	}
	if req.Name == "" || req.Code == "" || req.SiteID == uuid.Nil {
		return Gate{}, httpx.NewError(http.StatusBadRequest, "invalid_gate", "site_id, name, and code are required")
	}
	if !validGateTypes[req.GateType] {
		return Gate{}, httpx.NewError(http.StatusBadRequest, "invalid_gate_type", "unsupported gate_type")
	}
	if !validQRModes[req.QRMode] {
		return Gate{}, httpx.NewError(http.StatusBadRequest, "invalid_qr_mode", "unsupported qr_mode")
	}
	if _, err := s.repo.GetSite(ctx, tenantID, req.SiteID); err != nil {
		return Gate{}, err
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Gate{}, err
	}
	req.Metadata = meta
	staticToken := randomHex(16)
	qrSecret := randomHex(32)
	return s.repo.CreateGate(ctx, tenantID, actorID, req, staticToken, qrSecret)
}

func (s *Service) ListGatesBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Gate, error) {
	return s.repo.ListGatesBySite(ctx, tenantID, actorID, siteID)
}

func (s *Service) CreateDestination(ctx context.Context, tenantID, actorID uuid.UUID, req CreateDestinationRequest) (Destination, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Code = strings.ToUpper(strings.TrimSpace(req.Code))
	if req.DestinationType == "" {
		req.DestinationType = "unit"
	}
	if req.Name == "" || req.Code == "" || req.SiteID == uuid.Nil {
		return Destination{}, httpx.NewError(http.StatusBadRequest, "invalid_destination", "site_id, name, and code are required")
	}
	if _, err := s.repo.GetSite(ctx, tenantID, req.SiteID); err != nil {
		return Destination{}, err
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Destination{}, err
	}
	req.Metadata = meta
	return s.repo.CreateDestination(ctx, tenantID, actorID, req)
}

func (s *Service) ListDestinationsBySite(ctx context.Context, tenantID, actorID, siteID uuid.UUID) ([]Destination, error) {
	return s.repo.ListDestinationsBySite(ctx, tenantID, actorID, siteID)
}

// CreatePass resolves/creates the visitor in core.users, snapshots name & mobile, and creates the pass + initial gate event.
func (s *Service) CreatePass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, req CreatePassRequest) (Pass, error) {
	if req.SiteID == uuid.Nil {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_site", "site_id is required")
	}
	if _, err := s.repo.GetSite(ctx, tenantID, req.SiteID); err != nil {
		return Pass{}, err
	}

	hostUserID := req.HostUserID
	unitID := req.UnitID
	if req.DestinationID != nil {
		dest, err := s.repo.GetDestination(ctx, tenantID, *req.DestinationID)
		if err != nil {
			return Pass{}, err
		}
		if dest.SiteID != req.SiteID {
			return Pass{}, httpx.NewError(http.StatusBadRequest, "destination_site_mismatch", "destination does not belong to site")
		}
		if hostUserID == nil && dest.HostUserID != nil {
			hostUserID = dest.HostUserID
		}
		if unitID == nil && dest.UnitID != nil {
			unitID = dest.UnitID
		}
	}

	var targetUnit *core.Unit
	if unitID != nil && s.units != nil {
		u, err := s.units.GetUnit(ctx, tenantID, *unitID)
		if err != nil {
			return Pass{}, err
		}
		if !u.IsActive {
			return Pass{}, httpx.NewError(http.StatusConflict, "unit_inactive", "selected unit is inactive")
		}
		if u.OccupancyMode == "vacant" && !req.PreApprove {
			return Pass{}, httpx.NewError(http.StatusConflict, "unit_vacant", "selected unit is vacant and cannot receive visitor requests")
		}
		targetUnit = &u
	}

	if req.PassType == "" {
		req.PassType = "visitor"
	}
	if !validPassTypes[req.PassType] {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_pass_type", "unsupported pass_type")
	}

	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, err
	}

	visitor, err := s.guests.ResolveOrCreateGuest(ctx, req.VisitorName, req.VisitorMobile, req.VisitorEmail)
	if err != nil {
		return Pass{}, err
	}

	now := s.nowFn().UTC()
	validFrom := now
	if req.ValidFrom != nil {
		validFrom = req.ValidFrom.UTC()
	}
	validUntil := validFrom.Add(12 * time.Hour)
	if req.ValidUntil != nil {
		validUntil = req.ValidUntil.UTC()
	}
	if !validUntil.After(validFrom) {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_validity_window", "valid_until must be after valid_from")
	}

	status := "pending"
	eventType := "pass_created"
	var approvedBy *uuid.UUID
	var approvedAt *time.Time
	if req.PreApprove && (actorRole == "owner" || actorRole == "admin" || actorRole == "manager" || actorRole == "host") {
		status = "approved"
		eventType = "approved"
		approvedBy = &actorID
		approvedAt = &now
	}

	maxUses := 1
	pass := Pass{
		TenantID:      tenantID,
		SiteID:        req.SiteID,
		DestinationID: req.DestinationID,
		UnitID:        unitID,
		VisitorUserID: visitor.UserID,
		HostUserID:    hostUserID,
		VisitorName:   visitor.UserName,
		VisitorMobile: visitor.UserMobile,
		PassCode:      generatePassCode(),
		PassType:      req.PassType,
		EntryMode:     "gate_qr_request",
		Status:        status,
		Purpose:       req.Purpose,
		VehicleNumber: req.VehicleNumber,
		ValidFrom:     validFrom,
		ValidUntil:    validUntil,
		MaxUses:       &maxUses,
		Schedule:      json.RawMessage(`{}`),
		ApprovedBy:    approvedBy,
		ApprovedAt:    approvedAt,
		Metadata:      meta,
		CreatedBy:     &actorID,
	}

	created, err := s.repo.CreatePassWithEvent(ctx, tenantID, actorID, pass, eventType, req.Purpose)
	if err != nil {
		return Pass{}, err
	}
	if created.Status == "pending" && targetUnit != nil && s.units != nil {
		if recips, rErr := s.units.ResolveUnitApprovalRecipients(ctx, tenantID, targetUnit.UnitID); rErr == nil {
			s.dispatchNotification(ctx, core.NotificationEvent{
				TenantID:      tenantID,
				Type:          "visitor_request",
				Title:         fmt.Sprintf("Visitor for %s", targetUnit.UnitCode),
				Body:          fmt.Sprintf("%s (%s) requires gate approval", created.VisitorName, created.PassType),
				PassID:        &created.PassID,
				UnitID:        &targetUnit.UnitID,
				SiteID:        &created.SiteID,
				TargetUserIDs: recipientUserIDs(recips),
				BroadcastDesk: true,
				Payload: map[string]any{
					"unit_code":    targetUnit.UnitCode,
					"visitor_name": created.VisitorName,
					"pass_type":    created.PassType,
					"purpose":      created.Purpose,
				},
			})
		}
	}
	return created, nil
}

func (s *Service) GetPass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID) (Pass, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, err
	}
	if !isSuperAdmin {
		switch actorRole {
		case "owner", "admin", "manager":
			return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; submit an audited export request to Platform Admin if needed")
		case "guard":
			if !s.isPassInGuardOperationalScope(ctx, tenantID, actorID, p, nil) {
				return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_to_active_gate_queue", "guards can only view active operational passes and today's gate queue")
			}
		default:
			unitSet, uErr := s.occupantAccessibleUnitSet(ctx, tenantID, actorID)
			if uErr != nil {
				return Pass{}, uErr
			}
			if !s.canOccupantViewPass(ctx, tenantID, actorID, p, unitSet) {
				return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_to_unit", "you may only view visitor passes for your own unit")
			}
		}
	}
	one := []Pass{p}
	s.annotateCanDecide(ctx, tenantID, actorID, one)
	s.hydratePassPhotos(ctx, one)
	return one[0], nil
}

func (s *Service) GetPassByCode(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passCode string) (Pass, error) {
	passCode = strings.ToUpper(strings.TrimSpace(passCode))
	if passCode == "" {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_pass_code", "pass_code is required")
	}
	p, err := s.repo.GetPassByCode(ctx, tenantID, passCode)
	if err != nil {
		return Pass{}, err
	}
	if !isSuperAdmin {
		switch actorRole {
		case "owner", "admin", "manager":
			return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; submit an audited export request to Platform Admin if needed")
		case "guard":
			if !s.isPassInGuardOperationalScope(ctx, tenantID, actorID, p, nil) {
				return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_to_active_gate_queue", "guards can only view active operational passes and today's gate queue")
			}
		default:
			unitSet, uErr := s.occupantAccessibleUnitSet(ctx, tenantID, actorID)
			if uErr != nil {
				return Pass{}, uErr
			}
			if !s.canOccupantViewPass(ctx, tenantID, actorID, p, unitSet) {
				return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_to_unit", "you may only view visitor passes for your own unit")
			}
		}
	}
	one := []Pass{p}
	s.annotateCanDecide(ctx, tenantID, actorID, one)
	s.hydratePassPhotos(ctx, one)
	return one[0], nil
}

func (s *Service) GetPublicPass(ctx context.Context, passID uuid.UUID) (PublicPass, error) {
	return s.repo.GetPublicPassByID(ctx, passID)
}

func (s *Service) ListPasses(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, siteID *uuid.UUID, status, entryMode *string, unitID *uuid.UUID, limit, offset int32) ([]Pass, error) {
	if !isSuperAdmin && (actorRole == "owner" || actorRole == "admin" || actorRole == "manager") {
		return nil, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; submit an audited export request to Platform Admin if needed")
	}
	if isSuperAdmin {
		passes, err := s.repo.ListPasses(ctx, tenantID, actorID, siteID, status, entryMode, unitID, limit, offset)
		if err != nil {
			return nil, err
		}
		s.annotateCanDecide(ctx, tenantID, actorID, passes)
		s.hydratePassPhotos(ctx, passes)
		return passes, nil
	}

	rawPasses, err := s.repo.ListPasses(ctx, tenantID, actorID, siteID, status, entryMode, unitID, 200, 0)
	if err != nil {
		return nil, err
	}
	var filtered []Pass
	if actorRole == "guard" {
		siteLocs := make(map[uuid.UUID]*time.Location)
		for _, p := range rawPasses {
			if s.isPassInGuardOperationalScope(ctx, tenantID, actorID, p, siteLocs) {
				filtered = append(filtered, p)
			}
		}
	} else {
		unitSet, err := s.occupantAccessibleUnitSet(ctx, tenantID, actorID)
		if err != nil {
			return nil, err
		}
		for _, p := range rawPasses {
			if s.canOccupantViewPass(ctx, tenantID, actorID, p, unitSet) {
				filtered = append(filtered, p)
			}
		}
	}
	start := int(offset)
	if start >= len(filtered) {
		return []Pass{}, nil
	}
	end := len(filtered)
	if limit > 0 && start+int(limit) < end {
		end = start + int(limit)
	}
	page := filtered[start:end]
	s.annotateCanDecide(ctx, tenantID, actorID, page)
	s.hydratePassPhotos(ctx, page)
	return page, nil
}

func (s *Service) ApprovePass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, req PassDecisionRequest) (Pass, error) {
	return s.decidePass(ctx, tenantID, actorID, actorRole, isSuperAdmin, passID, "approved", "approved", req)
}

func (s *Service) RejectPass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, req PassDecisionRequest) (Pass, error) {
	return s.decidePass(ctx, tenantID, actorID, actorRole, isSuperAdmin, passID, "rejected", "rejected", req)
}

func (s *Service) CancelPass(ctx context.Context, tenantID, actorID uuid.UUID, passID uuid.UUID, req PassDecisionRequest) (Pass, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, err
	}
	if p.Status != "pending" && p.Status != "approved" {
		return Pass{}, httpx.NewError(http.StatusConflict, "invalid_pass_transition", "only pending or approved passes can be cancelled")
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, err
	}
	return s.repo.UpdatePassDecisionWithEvent(ctx, tenantID, actorID, passID, "cancelled", "cancelled", req.Notes, meta, s.nowFn().UTC())
}

func (s *Service) decidePass(ctx context.Context, tenantID, actorID uuid.UUID, _ string, _ bool, passID uuid.UUID, targetStatus, eventType string, req PassDecisionRequest) (Pass, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, err
	}
	allowed, err := s.canUserDecidePass(ctx, tenantID, actorID, p)
	if err != nil {
		return Pass{}, err
	}
	if !allowed {
		return Pass{}, httpx.NewError(http.StatusForbidden, "approval_restricted_to_occupants", "visitor approvals are restricted to active unit occupants or the pass host")
	}
	if p.Status != "pending" && p.Status != "timed_out" {
		return Pass{}, httpx.NewError(http.StatusConflict, "invalid_pass_transition", "pass is not in pending or timed_out status")
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, err
	}
	return s.repo.UpdatePassDecisionWithEvent(ctx, tenantID, actorID, passID, targetStatus, eventType, req.Notes, meta, s.nowFn().UTC())
}

func (s *Service) CheckIn(ctx context.Context, tenantID, actorID, passID uuid.UUID, req GateScanRequest) (Pass, GateEvent, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	now := s.nowFn().UTC()
	if now.Before(p.ValidFrom) || now.After(p.ValidUntil) {
		return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_outside_validity_window", "pass is not valid at the current time")
	}

	if p.EntryMode == "frequent_staff" {
		if p.Status != "approved" && p.Status != "checked_out" && p.Status != "checked_in" {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_not_approved", "frequent staff pass is not active")
		}
		site, err := s.repo.GetSite(ctx, tenantID, p.SiteID)
		if err != nil {
			return Pass{}, GateEvent{}, err
		}
		if err := validateStaffSchedule(p.Schedule, site.Timezone, now); err != nil {
			return Pass{}, GateEvent{}, err
		}
	} else {
		if p.Status != "approved" {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_not_approved", "pass must be approved before check-in")
		}
		if p.MaxUses != nil && p.UsedCount >= *p.MaxUses {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_uses_exhausted", "pass has already reached maximum uses")
		}
	}

	if req.GateID != nil {
		g, err := s.repo.GetGate(ctx, tenantID, *req.GateID)
		if err != nil {
			return Pass{}, GateEvent{}, err
		}
		if g.SiteID != p.SiteID {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusBadRequest, "gate_site_mismatch", "gate does not belong to pass site")
		}
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	updated, ev, err := s.repo.UpdatePassCheckInWithEvent(ctx, tenantID, actorID, passID, req.GateID, req.Notes, meta, now)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	if updated.EntryMode == "frequent_staff" {
		s.notifyFrequentStaffEntry(ctx, updated)
	}
	passes := []Pass{updated}
	s.hydratePassPhotos(ctx, passes)
	events := []GateEvent{ev}
	s.hydrateEventPhotos(ctx, events)
	return passes[0], events[0], nil
}

func (s *Service) CheckOut(ctx context.Context, tenantID, actorID, passID uuid.UUID, req GateScanRequest) (Pass, GateEvent, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	if p.Status != "checked_in" {
		return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_not_checked_in", "pass must be checked_in before check-out")
	}
	if req.GateID != nil {
		g, err := s.repo.GetGate(ctx, tenantID, *req.GateID)
		if err != nil {
			return Pass{}, GateEvent{}, err
		}
		if g.SiteID != p.SiteID {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusBadRequest, "gate_site_mismatch", "gate does not belong to pass site")
		}
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	updated, ev, err := s.repo.UpdatePassCheckOutWithEvent(ctx, tenantID, actorID, passID, req.GateID, req.Notes, meta, s.nowFn().UTC())
	if err != nil {
		return Pass{}, GateEvent{}, err
	}
	passes := []Pass{updated}
	s.hydratePassPhotos(ctx, passes)
	events := []GateEvent{ev}
	s.hydrateEventPhotos(ctx, events)
	return passes[0], events[0], nil
}

func (s *Service) ListEvents(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, siteID, passID *uuid.UUID, limit, offset int32) ([]GateEvent, error) {
	if !isSuperAdmin && (actorRole == "owner" || actorRole == "admin" || actorRole == "manager") {
		return nil, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; submit an audited export request to Platform Admin if needed")
	}
	if isSuperAdmin {
		events, err := s.repo.ListGateEvents(ctx, tenantID, actorID, siteID, passID, limit, offset)
		if err != nil {
			return nil, err
		}
		s.hydrateEventPhotos(ctx, events)
		return events, nil
	}

	events, err := s.repo.ListGateEvents(ctx, tenantID, actorID, siteID, passID, 200, 0)
	if err != nil {
		return nil, err
	}
	var filtered []GateEvent
	if actorRole == "guard" {
		siteLocs := make(map[uuid.UUID]*time.Location)
		for _, ev := range events {
			loc := s.loadSiteLocation(ctx, tenantID, ev.SiteID, siteLocs)
			nowLocal := s.nowFn().In(loc)
			y, m, d := nowLocal.Date()
			startOfDay := time.Date(y, m, d, 0, 0, 0, 0, loc)
			if !ev.OccurredAt.In(loc).Before(startOfDay) {
				filtered = append(filtered, ev)
			}
		}
	} else {
		accessiblePasses, err := s.ListPasses(ctx, tenantID, actorID, actorRole, false, siteID, nil, nil, nil, 200, 0)
		if err != nil {
			return nil, err
		}
		allowedPassIDs := make(map[uuid.UUID]bool, len(accessiblePasses))
		for _, p := range accessiblePasses {
			allowedPassIDs[p.PassID] = true
		}
		for _, ev := range events {
			if ev.PassID != nil && allowedPassIDs[*ev.PassID] {
				filtered = append(filtered, ev)
			}
		}
	}
	start := int(offset)
	if start >= len(filtered) {
		return []GateEvent{}, nil
	}
	end := len(filtered)
	if limit > 0 && start+int(limit) < end {
		end = start + int(limit)
	}
	page := filtered[start:end]
	s.hydrateEventPhotos(ctx, page)
	return page, nil
}
