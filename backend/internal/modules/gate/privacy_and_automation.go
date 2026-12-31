package gate

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
)

// AuditLogger records security/compliance audit events in core.audit_logs.
type AuditLogger interface {
	RecordAuditLog(ctx context.Context, tenantID, actorUserID *uuid.UUID, moduleKey, action, entityType string, entityID *uuid.UUID, payload json.RawMessage, ipAddress *string) error
}

const (
	earthRadiusM         = 6371000.0
	maxGeofenceAccuracyM = 100.0
	geofenceStrikeLimit  = 2
)

// HaversineDistanceMeters returns the great-circle distance in meters between two WGS84 coordinates.
func HaversineDistanceMeters(lat1, lon1, lat2, lon2 float64) float64 {
	toRad := func(deg float64) float64 { return deg * math.Pi / 180.0 }
	dLat := toRad(lat2 - lat1)
	dLon := toRad(lon2 - lon1)
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(toRad(lat1))*math.Cos(toRad(lat2))*math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
	return earthRadiusM * c
}

func validateSiteCoordinates(lat, lon *float64, radius int) (int, error) {
	if (lat == nil) != (lon == nil) {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "both latitude and longitude must be provided together")
	}
	if lat != nil && (*lat < -90 || *lat > 90) {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_latitude", "latitude must be between -90 and 90")
	}
	if lon != nil && (*lon < -180 || *lon > 180) {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_longitude", "longitude must be between -180 and 180")
	}
	if radius == 0 {
		radius = 200
	}
	if radius < 50 || radius > 5000 {
		return 0, httpx.NewError(http.StatusBadRequest, "invalid_geofence_radius", "geofence_radius_m must be between 50 and 5000 meters")
	}
	return radius, nil
}

// UpdateSite updates a site's metadata and optional geofence coordinates (owner/admin/manager).
func (s *Service) UpdateSite(ctx context.Context, tenantID, actorID, siteID uuid.UUID, req UpdateSiteRequest) (Site, error) {
	req.Name = strings.TrimSpace(req.Name)
	req.Timezone = strings.TrimSpace(req.Timezone)
	if !req.ClearLocation {
		if (req.Latitude == nil) != (req.Longitude == nil) {
			return Site{}, httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "both latitude and longitude must be provided together")
		}
		if req.Latitude != nil && (*req.Latitude < -90 || *req.Latitude > 90) {
			return Site{}, httpx.NewError(http.StatusBadRequest, "invalid_latitude", "latitude must be between -90 and 90")
		}
		if req.Longitude != nil && (*req.Longitude < -180 || *req.Longitude > 180) {
			return Site{}, httpx.NewError(http.StatusBadRequest, "invalid_longitude", "longitude must be between -180 and 180")
		}
	}
	if req.GeofenceRadiusM != nil && (*req.GeofenceRadiusM < 50 || *req.GeofenceRadiusM > 5000) {
		return Site{}, httpx.NewError(http.StatusBadRequest, "invalid_geofence_radius", "geofence_radius_m must be between 50 and 5000 meters")
	}
	return s.repo.UpdateSite(ctx, tenantID, actorID, siteID, req)
}

func isUnitRoleActiveForOccupancy(occupancyMode, role string) bool {
	switch occupancyMode {
	case "tenant":
		return role == "tenant_admin" || role == "tenant"
	case "owner":
		return role == "member_admin" || role == "member"
	default:
		return false
	}
}

// canUserDecidePass enforces strict approval isolation:
// Only the active eligible occupant of the pass's unit (matching occupancy_mode, with can_approve=true)
// OR the pass's explicit host_user_id (invitee) may approve or reject.
// Super Admins and Society/Workspace Admins (owner/admin/manager) have NO override privilege here.
func (s *Service) canUserDecidePass(ctx context.Context, tenantID, actorID uuid.UUID, p Pass) (bool, error) {
	if p.HostUserID != nil && *p.HostUserID == actorID {
		return true, nil
	}
	if p.UnitID != nil && s.units != nil {
		return s.units.IsUserUnitApprover(ctx, tenantID, *p.UnitID, actorID)
	}
	return false, nil
}

func (s *Service) annotateCanDecide(ctx context.Context, tenantID, actorID uuid.UUID, passes []Pass) {
	if len(passes) == 0 {
		return
	}
	unitCache := make(map[uuid.UUID]bool)
	for i := range passes {
		p := &passes[i]
		p.CanDecide = false
		if p.Status != "pending" && p.Status != "timed_out" {
			continue
		}
		if p.HostUserID != nil && *p.HostUserID == actorID {
			p.CanDecide = true
			continue
		}
		if p.UnitID != nil && s.units != nil {
			ok, cached := unitCache[*p.UnitID]
			if !cached {
				ok, _ = s.units.IsUserUnitApprover(ctx, tenantID, *p.UnitID, actorID)
				unitCache[*p.UnitID] = ok
			}
			p.CanDecide = ok
		}
	}
}

func (s *Service) occupantAccessibleUnitSet(ctx context.Context, tenantID, actorID uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool)
	if s.units == nil {
		return out, nil
	}
	memberships, err := s.units.ListUserUnitMemberships(ctx, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	for _, m := range memberships {
		if m.Unit != nil && !isUnitRoleActiveForOccupancy(m.Unit.OccupancyMode, m.Role) {
			continue
		}
		out[m.UnitID] = true
	}
	return out, nil
}

func (s *Service) isPassInGuardOperationalScope(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, siteLocs map[uuid.UUID]*time.Location) bool {
	if p.EntryMode == "frequent_staff" || p.Status == "pending" || p.Status == "approved" || p.Status == "timed_out" || p.Status == "checked_in" {
		return true
	}
	loc := s.loadSiteLocation(ctx, tenantID, p.SiteID, siteLocs)
	nowLocal := s.nowFn().In(loc)
	y, m, d := nowLocal.Date()
	startOfDay := time.Date(y, m, d, 0, 0, 0, 0, loc)
	if !p.CreatedAt.In(loc).Before(startOfDay) {
		return true
	}
	if p.CheckedInAt != nil && !p.CheckedInAt.In(loc).Before(startOfDay) {
		return true
	}
	if p.CheckedOutAt != nil && !p.CheckedOutAt.In(loc).Before(startOfDay) {
		return true
	}
	_ = actorID
	return false
}

func (s *Service) loadSiteLocation(ctx context.Context, tenantID, siteID uuid.UUID, cache map[uuid.UUID]*time.Location) *time.Location {
	if cache != nil {
		if loc, ok := cache[siteID]; ok {
			return loc
		}
	}
	tzName := "Asia/Kolkata"
	if site, err := s.repo.GetSite(ctx, tenantID, siteID); err == nil && strings.TrimSpace(site.Timezone) != "" {
		tzName = site.Timezone
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}
	if cache != nil {
		cache[siteID] = loc
	}
	return loc
}

func (s *Service) canOccupantViewPass(ctx context.Context, tenantID, actorID uuid.UUID, p Pass, unitSet map[uuid.UUID]bool) bool {
	if p.HostUserID != nil && *p.HostUserID == actorID {
		return true
	}
	if p.UnitID != nil && unitSet[*p.UnitID] {
		return true
	}
	if p.EntryMode == "frequent_staff" && len(unitSet) > 0 {
		if links, err := s.repo.ListPassUnits(ctx, tenantID, p.PassID); err == nil {
			for _, l := range links {
				if unitSet[l.UnitID] {
					return true
				}
			}
		}
	}
	return false
}

// SubmitDataExportRequest lets a Society/Workspace Admin request an audited visitor log export from Platform Admin.
func (s *Service) SubmitDataExportRequest(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, req CreateDataExportRequest) (DataExportRequest, error) {
	if !isSuperAdmin && actorRole != "owner" && actorRole != "admin" && actorRole != "manager" {
		return DataExportRequest{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only society/workspace admins can submit visitor data export requests")
	}
	fromTime, err := time.Parse("2006-01-02", strings.TrimSpace(req.FromDate))
	if err != nil {
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "invalid_from_date", "from_date must be YYYY-MM-DD")
	}
	toTime, err := time.Parse("2006-01-02", strings.TrimSpace(req.ToDate))
	if err != nil {
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "invalid_to_date", "to_date must be YYYY-MM-DD")
	}
	if toTime.Before(fromTime) {
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "invalid_date_range", "to_date must be on or after from_date")
	}
	if toTime.Sub(fromTime) > 366*24*time.Hour {
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "date_range_too_large", "export range cannot exceed 366 days")
	}
	reason := strings.TrimSpace(req.Reason)
	if len(reason) < 3 {
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "missing_reason", "a clear reason is required for visitor data export requests")
	}
	if req.UnitID != nil && s.units != nil {
		if _, err := s.units.GetUnit(ctx, tenantID, *req.UnitID); err != nil {
			return DataExportRequest{}, err
		}
	}
	created, err := s.repo.CreateDataExportRequest(ctx, tenantID, actorID, fromTime, toTime, req.UnitID, reason)
	if err != nil {
		return DataExportRequest{}, err
	}
	if s.audit != nil {
		payload, _ := json.Marshal(map[string]any{
			"from_date": created.FromDate,
			"to_date":   created.ToDate,
			"unit_id":   created.UnitID,
			"reason":    created.Reason,
		})
		_ = s.audit.RecordAuditLog(ctx, &tenantID, &actorID, "gate", "visitor_data_export.requested", "data_export_request", &created.RequestID, payload, nil)
	}
	return created, nil
}

// ListTenantDataExportRequests returns export requests belonging to the current tenant.
func (s *Service) ListTenantDataExportRequests(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, limit, offset int32) ([]DataExportRequest, error) {
	if !isSuperAdmin && actorRole != "owner" && actorRole != "admin" && actorRole != "manager" {
		return nil, httpx.NewError(http.StatusForbidden, "insufficient_role", "only society/workspace admins can view export requests")
	}
	return s.repo.ListDataExportRequestsByTenant(ctx, tenantID, actorID, limit, offset)
}

// AdminListDataExportRequests lists export requests across all tenants (Super Admin only).
func (s *Service) AdminListDataExportRequests(ctx context.Context, superUserID uuid.UUID, status *string, limit, offset int32) ([]DataExportRequest, error) {
	var cleanStatus *string
	if status != nil && strings.TrimSpace(*status) != "" {
		st := strings.TrimSpace(*status)
		cleanStatus = &st
	}
	return s.repo.ListAllDataExportRequests(ctx, superUserID, cleanStatus, limit, offset)
}

// AdminDecideDataExportRequest approves or rejects a pending export request (Super Admin only).
func (s *Service) AdminDecideDataExportRequest(ctx context.Context, superUserID, requestID uuid.UUID, req DecideDataExportRequest) (DataExportRequest, error) {
	dec := strings.ToLower(strings.TrimSpace(req.Decision))
	var targetStatus string
	switch dec {
	case "approve", "approved":
		targetStatus = "approved"
	case "reject", "rejected":
		targetStatus = "rejected"
	default:
		return DataExportRequest{}, httpx.NewError(http.StatusBadRequest, "invalid_decision", "decision must be approve or reject")
	}
	now := s.nowFn().UTC()
	updated, err := s.repo.DecideDataExportRequest(ctx, superUserID, requestID, targetStatus, req.Notes, now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return DataExportRequest{}, httpx.NewError(http.StatusConflict, "export_request_already_decided", "export request not found or already decided")
		}
		return DataExportRequest{}, err
	}
	if s.audit != nil {
		payload, _ := json.Marshal(map[string]any{"status": updated.Status, "notes": req.Notes})
		_ = s.audit.RecordAuditLog(ctx, &updated.TenantID, &superUserID, "gate", "visitor_data_export."+updated.Status, "data_export_request", &updated.RequestID, payload, nil)
	}
	return updated, nil
}

// AdminDownloadDataExportCSV generates a CSV for an export request, marks it fulfilled, and records an audit log.
func (s *Service) AdminDownloadDataExportCSV(ctx context.Context, superUserID, requestID uuid.UUID) ([]byte, string, error) {
	expReq, err := s.repo.GetDataExportRequestByID(ctx, superUserID, requestID)
	if err != nil {
		return nil, "", err
	}
	if expReq.Status == "rejected" {
		return nil, "", httpx.NewError(http.StatusConflict, "export_request_rejected", "cannot fulfill a rejected export request")
	}

	tzName := expReq.TenantTimezone
	if strings.TrimSpace(tzName) == "" {
		tzName = "Asia/Kolkata"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
	}
	fromDay, err := time.ParseInLocation("2006-01-02", expReq.FromDate, loc)
	if err != nil {
		return nil, "", err
	}
	toDay, err := time.ParseInLocation("2006-01-02", expReq.ToDate, loc)
	if err != nil {
		return nil, "", err
	}
	startUTC := fromDay.UTC()
	endUTC := toDay.AddDate(0, 0, 1).UTC()

	rows, err := s.repo.ListPassesForExport(ctx, superUserID, expReq.TenantID, startUTC, endUTC, expReq.UnitID)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{
		"pass_id", "pass_code", "site_name", "unit_code", "visitor_name", "visitor_mobile",
		"pass_type", "entry_mode", "status", "checkout_reason", "purpose", "vehicle_number",
		"valid_from", "valid_until", "approved_at", "checked_in_at", "checked_out_at", "created_at",
	})
	fmtTime := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.In(loc).Format(time.RFC3339)
	}
	strVal := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	for _, r := range rows {
		_ = cw.Write([]string{
			r.PassID.String(),
			r.PassCode,
			r.SiteName,
			r.UnitCode,
			r.VisitorName,
			strVal(r.VisitorMobile),
			r.PassType,
			r.EntryMode,
			r.Status,
			strVal(r.CheckoutReason),
			strVal(r.Purpose),
			strVal(r.VehicleNumber),
			r.ValidFrom.In(loc).Format(time.RFC3339),
			r.ValidUntil.In(loc).Format(time.RFC3339),
			fmtTime(r.ApprovedAt),
			fmtTime(r.CheckedInAt),
			fmtTime(r.CheckedOutAt),
			r.CreatedAt.In(loc).Format(time.RFC3339),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		return nil, "", err
	}

	now := s.nowFn().UTC()
	if _, err := s.repo.MarkDataExportRequestFulfilled(ctx, superUserID, requestID, now); err != nil {
		return nil, "", err
	}
	if s.audit != nil {
		payload, _ := json.Marshal(map[string]any{
			"from_date": expReq.FromDate,
			"to_date":   expReq.ToDate,
			"unit_id":   expReq.UnitID,
			"row_count": len(rows),
		})
		_ = s.audit.RecordAuditLog(ctx, &expReq.TenantID, &superUserID, "gate", "visitor_data_export.fulfilled", "data_export_request", &requestID, payload, nil)
	}
	filename := fmt.Sprintf("gate-visitor-export-%s-to-%s.csv", expReq.FromDate, expReq.ToDate)
	return buf.Bytes(), filename, nil
}

// RunMidnightAutoCheckout checks out all checked_in passes whose checked_in_at occurred before
// 00:00:00 of the current local date in the site's timezone.
func (s *Service) RunMidnightAutoCheckout(ctx context.Context, now time.Time) (int, error) {
	rows, err := s.repo.ListCheckedInPassesWithSiteTZ(ctx)
	if err != nil {
		return 0, err
	}
	checkedOutCount := 0
	for _, row := range rows {
		tzName := strings.TrimSpace(row.SiteTimezone)
		if tzName == "" {
			tzName = "Asia/Kolkata"
		}
		loc, err := time.LoadLocation(tzName)
		if err != nil {
			loc = time.UTC
		}
		localNow := now.In(loc)
		localMidnight := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, loc)
		if row.CheckedInAt == nil || !row.CheckedInAt.In(loc).Before(localMidnight) {
			continue
		}
		note := fmt.Sprintf("Automatic midnight checkout (%s)", tzName)
		meta, _ := json.Marshal(map[string]any{
			"checkout_source": "auto_midnight",
			"site_timezone":   tzName,
		})
		updated, _, err := s.repo.AutoCheckOutPassMidnightWithEvent(ctx, row.TenantID, row.PassID, &note, meta, localMidnight.UTC())
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return checkedOutCount, err
		}
		checkedOutCount++
		s.dispatchNotification(ctx, core.NotificationEvent{
			TenantID:      updated.TenantID,
			Type:          "pass_checked_out",
			Title:         "Midnight Auto-Checkout",
			Body:          fmt.Sprintf("%s automatically checked out at local midnight", updated.VisitorName),
			PassID:        &updated.PassID,
			UnitID:        updated.UnitID,
			SiteID:        &updated.SiteID,
			BroadcastDesk: true,
			Payload: map[string]any{
				"checkout_reason": "auto_midnight",
				"status":          "checked_out",
			},
		})
	}
	return checkedOutCount, nil
}

// StartMidnightAutoCheckoutWorker runs RunMidnightAutoCheckout periodically until ctx is cancelled.
func (s *Service) StartMidnightAutoCheckoutWorker(ctx context.Context, interval time.Duration, logger *slog.Logger) {
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	runOnce := func() {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		n, err := s.RunMidnightAutoCheckout(runCtx, s.nowFn().UTC())
		if err != nil {
			if logger != nil {
				logger.Warn("midnight auto-checkout sweep failed", "error", err)
			}
		} else if n > 0 && logger != nil {
			logger.Info("midnight auto-checkout completed", "checked_out_count", n)
		}
	}

	go func() {
		runOnce()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				runOnce()
			}
		}
	}()
}

// ReportPublicVisitorLocation handles opportunistic visitor GPS pings authenticated by poll_token
// and triggers automatic geofence checkout after 2 consecutive accurate readings outside site radius.
func (s *Service) ReportPublicVisitorLocation(ctx context.Context, clientIP string, passID uuid.UUID, req PublicLocationPingRequest) (PublicLocationPingResponse, error) {
	req.PollToken = strings.TrimSpace(req.PollToken)
	if req.PollToken == "" {
		return PublicLocationPingResponse{}, httpx.NewError(http.StatusUnauthorized, "missing_poll_token", "poll_token is required")
	}
	if req.Latitude < -90 || req.Latitude > 90 || req.Longitude < -180 || req.Longitude > 180 {
		return PublicLocationPingResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "valid latitude and longitude are required")
	}
	if req.AccuracyM < 0 {
		return PublicLocationPingResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_accuracy", "accuracy_m must be non-negative")
	}
	burstKey := "pub_loc:" + clientIP + ":" + passID.String()
	if !s.limiter.Allow(burstKey, rateLimitBurstMax, rateLimitWindow) {
		return PublicLocationPingResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "location updates are too frequent")
	}
	s.limiter.Record(burstKey, rateLimitWindow)

	p, err := s.repo.GetPassByIDPublic(ctx, passID)
	if err != nil {
		return PublicLocationPingResponse{}, err
	}
	if p.PollToken == nil || subtle.ConstantTimeCompare([]byte(req.PollToken), []byte(*p.PollToken)) != 1 {
		return PublicLocationPingResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_poll_token", "invalid poll_token")
	}

	if p.Status != "checked_in" {
		return PublicLocationPingResponse{
			PassID:                 p.PassID,
			Status:                 p.Status,
			AutoCheckedOut:         false,
			Ignored:                true,
			IgnoreReason:           "pass_not_checked_in",
			OutsideGeofenceStrikes: p.OutsideGeofenceStrikes,
		}, nil
	}

	if req.AccuracyM > maxGeofenceAccuracyM {
		return PublicLocationPingResponse{
			PassID:                 p.PassID,
			Status:                 p.Status,
			AutoCheckedOut:         false,
			Ignored:                true,
			IgnoreReason:           "low_gps_accuracy",
			OutsideGeofenceStrikes: p.OutsideGeofenceStrikes,
		}, nil
	}

	site, err := s.repo.GetSite(ctx, p.TenantID, p.SiteID)
	if err != nil {
		return PublicLocationPingResponse{}, err
	}
	if site.Latitude == nil || site.Longitude == nil {
		return PublicLocationPingResponse{
			PassID:                 p.PassID,
			Status:                 p.Status,
			AutoCheckedOut:         false,
			Ignored:                true,
			IgnoreReason:           "site_geofence_unconfigured",
			OutsideGeofenceStrikes: p.OutsideGeofenceStrikes,
		}, nil
	}

	radius := site.GeofenceRadiusM
	if radius <= 0 {
		radius = 200
	}
	distM := HaversineDistanceMeters(*site.Latitude, *site.Longitude, req.Latitude, req.Longitude)
	now := s.nowFn().UTC()

	if distM <= float64(radius) {
		updated, err := s.repo.UpdatePassGeofencePing(ctx, p.PassID, 0, now)
		if err != nil {
			return PublicLocationPingResponse{}, err
		}
		return PublicLocationPingResponse{
			PassID:                 updated.PassID,
			Status:                 updated.Status,
			AutoCheckedOut:         false,
			DistanceM:              math.Round(distM*10) / 10,
			GeofenceRadiusM:        radius,
			OutsideGeofenceStrikes: updated.OutsideGeofenceStrikes,
		}, nil
	}

	nextStrikes := p.OutsideGeofenceStrikes + 1
	if nextStrikes < geofenceStrikeLimit {
		updated, err := s.repo.UpdatePassGeofencePing(ctx, p.PassID, nextStrikes, now)
		if err != nil {
			return PublicLocationPingResponse{}, err
		}
		return PublicLocationPingResponse{
			PassID:                 updated.PassID,
			Status:                 updated.Status,
			AutoCheckedOut:         false,
			DistanceM:              math.Round(distM*10) / 10,
			GeofenceRadiusM:        radius,
			OutsideGeofenceStrikes: updated.OutsideGeofenceStrikes,
		}, nil
	}

	roundedDist := math.Round(distM*10) / 10
	note := fmt.Sprintf("Automatic geofence checkout (%.0fm outside %dm radius)", roundedDist, radius)
	meta, _ := json.Marshal(map[string]any{
		"checkout_source":   "auto_geofence",
		"distance_m":        roundedDist,
		"geofence_radius_m": radius,
	})
	updated, _, err := s.repo.AutoCheckOutPassGeofenceWithEvent(ctx, p.PassID, nextStrikes, &note, meta, now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicLocationPingResponse{
				PassID:                 p.PassID,
				Status:                 "checked_out",
				AutoCheckedOut:         false,
				Ignored:                true,
				IgnoreReason:           "already_checked_out",
				DistanceM:              roundedDist,
				GeofenceRadiusM:        radius,
				OutsideGeofenceStrikes: nextStrikes,
			}, nil
		}
		return PublicLocationPingResponse{}, err
	}

	s.dispatchNotification(ctx, core.NotificationEvent{
		TenantID:      updated.TenantID,
		Type:          "pass_checked_out",
		Title:         "Geofence Auto-Checkout",
		Body:          fmt.Sprintf("%s left campus geofence (%.0fm away) and was auto checked out", updated.VisitorName, roundedDist),
		PassID:        &updated.PassID,
		UnitID:        updated.UnitID,
		SiteID:        &updated.SiteID,
		BroadcastDesk: true,
		Payload: map[string]any{
			"checkout_reason": "auto_geofence",
			"distance_m":      roundedDist,
			"status":          "checked_out",
		},
	})

	return PublicLocationPingResponse{
		PassID:                 updated.PassID,
		Status:                 updated.Status,
		AutoCheckedOut:         true,
		DistanceM:              roundedDist,
		GeofenceRadiusM:        radius,
		OutsideGeofenceStrikes: updated.OutsideGeofenceStrikes,
	}, nil
}
