package gate

import (
	"context"
	"crypto/hmac"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"projectx/backend/internal/core"
	"projectx/backend/internal/httpx"
)

const (
	approvalTimeout    = 60 * time.Second
	rateLimitMaxFails  = 5
	rateLimitWindow    = time.Minute
	rateLimitBurstMax  = 30
)

// GenerateGateQRToken produces both the current 60s HMAC-signed dynamic QR token and the static poster token.
func (s *Service) GenerateGateQRToken(ctx context.Context, tenantID, gateID uuid.UUID) (GateQRTokenResponse, error) {
	g, err := s.repo.GetGate(ctx, tenantID, gateID)
	if err != nil {
		return GateQRTokenResponse{}, err
	}
	if !g.IsActive {
		return GateQRTokenResponse{}, httpx.NewError(http.StatusConflict, "gate_inactive", "gate is inactive")
	}

	now := s.nowFn().UTC()
	bucket := now.Unix() / dynamicBucketSeconds
	expiresAt := time.Unix((bucket+1)*dynamicBucketSeconds, 0).UTC()
	ttl := int(expiresAt.Sub(now).Seconds())
	if ttl < 1 {
		ttl = 1
	}

	resp := GateQRTokenResponse{
		GateID:            g.GateID,
		SiteID:            g.SiteID,
		GateName:          g.Name,
		QRMode:            g.QRMode,
		ExpiresAt:         expiresAt,
		TTLSeconds:        ttl,
		StaticRequiresPIN: g.StaticRequiresPIN,
	}
	if g.QRMode == "dynamic" || g.QRMode == "both" {
		dynToken := SignDynamicGateToken(g.GateID, g.QRSecret, bucket)
		resp.DynamicToken = dynToken
		resp.DynamicQRPath = "/gate/scan?token=" + dynToken
	}
	if g.QRMode == "static" || g.QRMode == "both" {
		resp.StaticQRToken = g.StaticQRToken
		if g.StaticQRToken != "" {
			resp.StaticQRPath = "/gate/scan?token=" + g.StaticQRToken
		}
		if g.StaticRequiresPIN {
			resp.RotatingPIN = ComputeRotatingGatePIN(g.QRSecret, bucket)
		}
	}
	return resp, nil
}

// VerifyGateToken validates either a dynamic HMAC token (current or previous 60s bucket) or a static poster token.
func (s *Service) VerifyGateToken(ctx context.Context, token string) (PublicGateInfo, string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return PublicGateInfo{}, "", httpx.NewError(http.StatusBadRequest, "missing_token", "gate QR token is required")
	}

	if strings.HasPrefix(token, "dyn.") {
		gateID, bucket, gotSig, err := parseDynamicGateToken(token)
		if err != nil {
			return PublicGateInfo{}, "", err
		}
		g, err := s.repo.GetGateByIDPublic(ctx, gateID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return PublicGateInfo{}, "", httpx.NewError(http.StatusUnauthorized, "invalid_qr_token", "gate QR token is invalid or inactive")
			}
			return PublicGateInfo{}, "", err
		}
		if g.QRMode == "static" {
			return PublicGateInfo{}, "", httpx.NewError(http.StatusForbidden, "qr_mode_disabled", "dynamic QR is disabled for this gate")
		}
		curBucket := s.nowFn().UTC().Unix() / dynamicBucketSeconds
		if bucket != curBucket && bucket != curBucket-1 {
			return PublicGateInfo{}, "", httpx.NewError(http.StatusUnauthorized, "expired_qr_token", "dynamic gate QR has expired; please re-scan the gate screen")
		}
		expectedSig := signDynamicMAC(g.GateID, g.QRSecret, bucket)
		if !hmac.Equal(gotSig, expectedSig) {
			return PublicGateInfo{}, "", httpx.NewError(http.StatusUnauthorized, "invalid_qr_token", "dynamic gate QR signature is invalid")
		}
		return g, "dynamic", nil
	}

	g, err := s.repo.GetGateByStaticTokenPublic(ctx, token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return PublicGateInfo{}, "", httpx.NewError(http.StatusUnauthorized, "invalid_qr_token", "static gate QR token is invalid")
		}
		return PublicGateInfo{}, "", err
	}
	if g.QRMode == "dynamic" {
		return PublicGateInfo{}, "", httpx.NewError(http.StatusForbidden, "qr_mode_disabled", "static QR is disabled for this gate; scan the live dynamic screen")
	}
	return g, "static", nil
}

// PublicScanGate validates a gate QR token and returns gate metadata without exposing the unit directory.
func (s *Service) PublicScanGate(ctx context.Context, token string) (PublicScanResponse, error) {
	g, mode, err := s.VerifyGateToken(ctx, token)
	if err != nil {
		return PublicScanResponse{}, err
	}
	radius := g.GeofenceRadiusM
	if radius <= 0 {
		radius = 200
	}
	return PublicScanResponse{
		GateID:            g.GateID,
		SiteID:            g.SiteID,
		TenantName:        g.TenantName,
		SiteName:          g.SiteName,
		GateName:          g.GateName,
		GateMode:          mode,
		QRMode:            g.QRMode,
		StaticRequiresPIN: mode == "static" && g.StaticRequiresPIN,
		GeofenceRequired:  !s.bypassGeofence,
		GeofenceRadiusM:   radius,
	}, nil
}

func (s *Service) validatePublicLocation(g PublicGateInfo, lat, lng, acc *float64) error {
	if s.bypassGeofence {
		return nil
	}
	if lat == nil || lng == nil || math.IsNaN(*lat) || math.IsNaN(*lng) {
		return httpx.NewError(http.StatusForbidden, "location_required", "Location access is required at the gate to verify entry.")
	}
	if *lat < -90 || *lat > 90 || *lng < -180 || *lng > 180 {
		return httpx.NewError(http.StatusBadRequest, "invalid_coordinates", "latitude and longitude must be valid WGS84 coordinates")
	}
	if acc != nil && (math.IsNaN(*acc) || *acc < 0) {
		return httpx.NewError(http.StatusBadRequest, "invalid_accuracy", "accuracy_m must be non-negative")
	}
	if g.SiteLatitude == nil || g.SiteLongitude == nil {
		return nil
	}
	radius := g.GeofenceRadiusM
	if radius <= 0 {
		radius = 200
	}
	distM := HaversineDistanceMeters(*g.SiteLatitude, *g.SiteLongitude, *lat, *lng)
	if distM > float64(radius) {
		return httpx.NewError(
			http.StatusForbidden,
			"outside_gate_geofence",
			fmt.Sprintf("You are %.0fm away from %s (must be within %dm of the gate).", distM, g.SiteName, radius),
		)
	}
	return nil
}

// RequestGateOTP validates the scanned QR, location/geofence, and dispatches Step-1 mobile OTP.
func (s *Service) RequestGateOTP(ctx context.Context, clientIP string, req PublicOTPRequestInput) (PublicOTPRequestResponse, error) {
	failKey := "pub_otp_req_fail:" + clientIP
	burstKey := "pub_otp_req_burst:" + clientIP
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return PublicOTPRequestResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed gate attempts; please wait a minute")
	}
	if !s.limiter.Allow(burstKey, rateLimitBurstMax, rateLimitWindow) {
		return PublicOTPRequestResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many OTP requests; please wait a moment")
	}

	g, _, err := s.VerifyGateToken(ctx, req.Token)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicOTPRequestResponse{}, err
	}
	mobile := strings.TrimSpace(req.Mobile)
	if len(mobile) < 6 {
		return PublicOTPRequestResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_mobile", "a valid visitor mobile number is required")
	}
	if err := s.validatePublicLocation(g, req.Latitude, req.Longitude, req.AccuracyM); err != nil {
		return PublicOTPRequestResponse{}, err
	}
	if err := s.otp.SendOTP(ctx, g, mobile); err != nil {
		return PublicOTPRequestResponse{}, err
	}
	s.limiter.Record(burstKey, rateLimitWindow)

	return PublicOTPRequestResponse{
		Sent:             true,
		Mode:             s.otp.Mode(),
		Mobile:           mobile,
		ExpiresInSeconds: otpExpiresInSeconds,
	}, nil
}

// VerifyGateOTP checks Step-1 OTP + geofence, issues a short-lived visitor_session_token, and returns active non-vacant units.
func (s *Service) VerifyGateOTP(ctx context.Context, clientIP string, req PublicOTPVerifyInput) (PublicOTPVerifyResponse, error) {
	failKey := "pub_otp_verify_fail:" + clientIP
	burstKey := "pub_otp_verify_burst:" + clientIP
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return PublicOTPVerifyResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed OTP attempts; please wait a minute")
	}
	if !s.limiter.Allow(burstKey, rateLimitBurstMax, rateLimitWindow) {
		return PublicOTPVerifyResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many OTP attempts; please wait a moment")
	}

	g, _, err := s.VerifyGateToken(ctx, req.Token)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicOTPVerifyResponse{}, err
	}
	mobile := strings.TrimSpace(req.Mobile)
	if len(mobile) < 6 {
		return PublicOTPVerifyResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_mobile", "a valid visitor mobile number is required")
	}
	otp := strings.TrimSpace(req.OTP)
	if otp == "" {
		return PublicOTPVerifyResponse{}, httpx.NewError(http.StatusBadRequest, "missing_otp", "OTP code is required")
	}
	if err := s.validatePublicLocation(g, req.Latitude, req.Longitude, req.AccuracyM); err != nil {
		return PublicOTPVerifyResponse{}, err
	}

	ok, err := s.otp.VerifyOTP(ctx, g, mobile, otp)
	if err != nil {
		return PublicOTPVerifyResponse{}, err
	}
	if !ok {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicOTPVerifyResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_otp", "Invalid OTP code. Please verify and try again.")
	}
	s.limiter.Record(burstKey, rateLimitWindow)

	existingName := ""
	isReturning := false
	if existing, err := s.guests.LookupUser(ctx, mobile, ""); err == nil {
		isReturning = true
		existingName = existing.UserName
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return PublicOTPVerifyResponse{}, err
	}

	nonVacantUnits := []core.PublicUnit{}
	if s.units != nil {
		allUnits, err := s.units.ListPublicActiveUnits(ctx, g.TenantID)
		if err != nil {
			return PublicOTPVerifyResponse{}, err
		}
		for _, u := range allUnits {
			if u.OccupancyMode != "vacant" {
				nonVacantUnits = append(nonVacantUnits, u)
			}
		}
	}

	now := s.nowFn().UTC()
	sessionTok := SignVisitorSessionToken(g.GateID, g.QRSecret, mobile, now.Add(visitorSessionTTL))

	return PublicOTPVerifyResponse{
		VisitorSessionToken: sessionTok,
		Mobile:              mobile,
		ExistingName:        existingName,
		IsReturningVisitor:  isReturning,
		Units:               nonVacantUnits,
	}, nil
}

// SubmitPublicGateRequest handles verified Step-3 visitor QR check-in requests (no login required, rate-limited).
func (s *Service) SubmitPublicGateRequest(ctx context.Context, clientIP string, req PublicGateRequestInput) (PublicGateRequestResponse, error) {
	failKey := "pub_req_fail:" + clientIP
	burstKey := "pub_req_burst:" + clientIP
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed gate attempts; please wait a minute")
	}
	if !s.limiter.Allow(burstKey, rateLimitBurstMax, rateLimitWindow) {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many gate requests; please wait a moment")
	}

	sessionTok := strings.TrimSpace(req.VisitorSessionToken)
	if sessionTok == "" {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusUnauthorized, "visitor_session_required", "Step 1 mobile OTP and location verification are required")
	}
	sessionGateID, _, _, _, _, err := parseVisitorSessionToken(sessionTok)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicGateRequestResponse{}, err
	}
	g, err := s.repo.GetGateByIDPublic(ctx, sessionGateID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.limiter.Record(failKey, rateLimitWindow)
			return PublicGateRequestResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "gate session is invalid or inactive")
		}
		return PublicGateRequestResponse{}, err
	}
	verifiedMobile, err := VerifyVisitorSessionToken(g.QRSecret, sessionTok, g.GateID, s.nowFn().UTC())
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicGateRequestResponse{}, err
	}

	mode := g.QRMode
	if rawTok := strings.TrimSpace(req.Token); rawTok != "" {
		if strings.HasPrefix(rawTok, "dyn.") {
			parsedGateID, bucket, gotSig, parseErr := parseDynamicGateToken(rawTok)
			if parseErr != nil || parsedGateID != g.GateID || !hmac.Equal(gotSig, signDynamicMAC(g.GateID, g.QRSecret, bucket)) {
				s.limiter.Record(failKey, rateLimitWindow)
				return PublicGateRequestResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_qr_token", "gate QR token does not match this session")
			}
			if g.QRMode == "static" {
				return PublicGateRequestResponse{}, httpx.NewError(http.StatusForbidden, "qr_mode_disabled", "dynamic QR is disabled for this gate")
			}
			mode = "dynamic"
		} else {
			if g.QRMode == "dynamic" {
				return PublicGateRequestResponse{}, httpx.NewError(http.StatusForbidden, "qr_mode_disabled", "static QR is disabled for this gate")
			}
			if rawTok != g.StaticQRToken {
				s.limiter.Record(failKey, rateLimitWindow)
				return PublicGateRequestResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_qr_token", "static gate QR token does not match this session")
			}
			mode = "static"
		}
	}
	if mode == "static" && g.StaticRequiresPIN {
		if !VerifyRotatingGatePIN(g.QRSecret, req.GatePIN, s.nowFn().UTC()) {
			s.limiter.Record(failKey, rateLimitWindow)
			return PublicGateRequestResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_gate_pin", "invalid 4-digit Gate PIN; check the guard desk display")
		}
	}

	if err := s.validatePublicLocation(g, req.Latitude, req.Longitude, req.AccuracyM); err != nil {
		return PublicGateRequestResponse{}, err
	}

	req.VisitorName = strings.TrimSpace(req.VisitorName)
	req.VisitorMobile = strings.TrimSpace(req.VisitorMobile)
	if req.VisitorMobile == "" {
		req.VisitorMobile = verifiedMobile
	} else if req.VisitorMobile != verifiedMobile {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusForbidden, "mobile_mismatch", "visitor_mobile does not match verified OTP session")
	}
	if req.VisitorName == "" {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_visitor", "visitor_name is required")
	}
	if req.UnitID == uuid.Nil {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusBadRequest, "missing_unit_id", "unit_id is required")
	}
	if s.units == nil {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusInternalServerError, "units_not_configured", "unit coordinator not configured")
	}

	unit, err := s.units.GetUnit(ctx, g.TenantID, req.UnitID)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}
	if !unit.IsActive {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusConflict, "unit_inactive", "selected unit is inactive")
	}
	if unit.OccupancyMode == "vacant" {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusConflict, "unit_vacant", "selected unit is currently vacant and cannot receive visitor requests")
	}

	recipients, err := s.units.ResolveUnitApprovalRecipients(ctx, g.TenantID, unit.UnitID)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}

	passType := strings.ToLower(strings.TrimSpace(req.PassType))
	if passType == "" {
		passType = "visitor"
	}
	if !validPassTypes[passType] {
		return PublicGateRequestResponse{}, httpx.NewError(http.StatusBadRequest, "invalid_pass_type", "unsupported pass_type")
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}
	photoPath, err := validatePublicVisitorPhotoPath(g.TenantID, req.VisitorPhotoPath)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}

	// Never set core.users.is_verified = true from gate QR requests!
	visitor, err := s.guests.ResolveOrCreateGuest(ctx, req.VisitorName, &req.VisitorMobile, nil)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}

	s.limiter.Record(burstKey, rateLimitWindow)

	now := s.nowFn().UTC()
	expiresAt := now.Add(approvalTimeout)
	pollToken := randomHex(16)
	maxUses := 1

	pass := Pass{
		TenantID:          g.TenantID,
		SiteID:            g.SiteID,
		UnitID:            &unit.UnitID,
		GateID:            &g.GateID,
		PollToken:         &pollToken,
		VisitorUserID:     visitor.UserID,
		VisitorName:       visitor.UserName,
		VisitorMobile:     visitor.UserMobile,
		PassCode:          generatePassCode(),
		PassType:          passType,
		EntryMode:         "gate_qr_request",
		Status:            "pending",
		Purpose:           req.Purpose,
		VehicleNumber:     req.VehicleNumber,
		ValidFrom:         now,
		ValidUntil:        now.Add(12 * time.Hour),
		MaxUses:           &maxUses,
		UsedCount:         0,
		ApprovalExpiresAt: &expiresAt,
		VisitorPhotoPath:  photoPath,
		Schedule:          json.RawMessage(`{}`),
		Metadata:          meta,
	}

	created, err := s.repo.CreatePassWithEvent(ctx, g.TenantID, uuid.Nil, pass, "pass_created", req.Purpose)
	if err != nil {
		return PublicGateRequestResponse{}, err
	}
	createdSlice := []Pass{created}
	s.hydratePassPhotos(ctx, createdSlice)
	created = createdSlice[0]

	s.dispatchNotification(ctx, core.NotificationEvent{
		TenantID:      g.TenantID,
		Type:          "visitor_request",
		Title:         fmt.Sprintf("Visitor for %s", unit.UnitCode),
		Body:          fmt.Sprintf("%s (%s) is waiting at %s", created.VisitorName, created.PassType, g.GateName),
		PassID:        &created.PassID,
		UnitID:        &unit.UnitID,
		SiteID:        &g.SiteID,
		TargetUserIDs: recipientUserIDs(recipients),
		BroadcastDesk: true,
		Payload: map[string]any{
			"unit_code":           unit.UnitCode,
			"gate_name":           g.GateName,
			"visitor_name":        created.VisitorName,
			"visitor_mobile":      created.VisitorMobile,
			"visitor_photo_url":   created.VisitorPhotoURL,
			"pass_type":           created.PassType,
			"purpose":             created.Purpose,
			"approval_expires_at": expiresAt,
		},
	})

	return PublicGateRequestResponse{
		PassID:            created.PassID,
		Status:            created.Status,
		ApprovalExpiresAt: expiresAt,
		PollToken:         pollToken,
		UnitCode:          unit.UnitCode,
		GateName:          g.GateName,
		VisitorName:       created.VisitorName,
	}, nil
}

// GetPublicRequestStatus polls visitor approval status and transitions expired 60s requests to timed_out.
func (s *Service) GetPublicRequestStatus(ctx context.Context, passID uuid.UUID, pollToken string) (PublicRequestStatusResponse, error) {
	pollToken = strings.TrimSpace(pollToken)
	if pollToken == "" {
		return PublicRequestStatusResponse{}, httpx.NewError(http.StatusUnauthorized, "missing_poll_token", "poll_token is required")
	}
	p, err := s.repo.GetPassByIDPublic(ctx, passID)
	if err != nil {
		return PublicRequestStatusResponse{}, err
	}
	if p.PollToken == nil || subtle.ConstantTimeCompare([]byte(pollToken), []byte(*p.PollToken)) != 1 {
		return PublicRequestStatusResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_poll_token", "invalid poll_token")
	}

	now := s.nowFn().UTC()
	if p.Status == "pending" && p.ApprovalExpiresAt != nil && now.After(*p.ApprovalExpiresAt) {
		updated, err := s.repo.MarkPassTimedOutWithEvent(ctx, p.TenantID, p.PassID, now)
		if err == nil {
			p = updated
		} else if errors.Is(err, pgx.ErrNoRows) {
			if reloaded, reloadErr := s.repo.GetPassByIDPublic(ctx, passID); reloadErr == nil {
				p = reloaded
			}
		} else {
			return PublicRequestStatusResponse{}, err
		}
	}

	resp := PublicRequestStatusResponse{
		PassID:            p.PassID,
		Status:            p.Status,
		ApprovalExpiresAt: p.ApprovalExpiresAt,
		VisitorName:       p.VisitorName,
		CheckedInAt:       p.CheckedInAt,
	}
	if p.Status == "approved" || p.Status == "checked_in" {
		resp.PassCode = p.PassCode
	}
	if p.Status == "timed_out" {
		resp.FallbackAction = "call_member_for_manual_allow"
	}
	return resp, nil
}

// DecidePass performs an atomic first-responder approval/rejection (works on both pending AND timed_out passes).
func (s *Service) DecidePass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, req DecidePassRequest) (Pass, error) {
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	var targetStatus, eventType string
	switch decision {
	case "approve", "approved":
		targetStatus = "approved"
		eventType = "approved"
	case "reject", "rejected":
		targetStatus = "rejected"
		eventType = "rejected"
	default:
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_decision", "decision must be 'approve' or 'reject'")
	}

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

	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, err
	}

	now := s.nowFn().UTC()
	updated, err := s.repo.AtomicDecidePassWithEvent(ctx, tenantID, actorID, passID, targetStatus, eventType, req.Notes, meta, now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			latest, getErr := s.repo.GetPassByID(ctx, tenantID, passID)
			if getErr == nil {
				var deciderName string
				if latest.ApprovedBy != nil && s.units != nil {
					if u, uErr := s.units.GetUserByID(ctx, *latest.ApprovedBy); uErr == nil {
						deciderName = u.UserName
					}
				}
				msg := fmt.Sprintf("pass was already %s", latest.Status)
				if deciderName != "" {
					msg = fmt.Sprintf("pass was already %s by %s", latest.Status, deciderName)
				}
				return Pass{}, httpx.NewError(http.StatusConflict, "already_decided", msg, map[string]any{
					"status":           latest.Status,
					"approved_by":      latest.ApprovedBy,
					"approved_by_name": deciderName,
					"approved_at":      latest.ApprovedAt,
				})
			}
		}
		return Pass{}, err
	}

	var targetUsers []uuid.UUID
	if updated.UnitID != nil && s.units != nil {
		if recips, rErr := s.units.ResolveUnitApprovalRecipients(ctx, tenantID, *updated.UnitID); rErr == nil {
			targetUsers = recipientUserIDs(recips)
		}
	}
	s.dispatchNotification(ctx, core.NotificationEvent{
		TenantID:      tenantID,
		Type:          "pass_decided",
		Title:         fmt.Sprintf("Pass %s", updated.Status),
		Body:          fmt.Sprintf("%s was %s", updated.VisitorName, updated.Status),
		PassID:        &updated.PassID,
		UnitID:        updated.UnitID,
		SiteID:        &updated.SiteID,
		TargetUserIDs: targetUsers,
		BroadcastDesk: true,
		Payload: map[string]any{
			"status":      updated.Status,
			"approved_by": actorID,
		},
	})

	one := []Pass{updated}
	s.hydratePassPhotos(ctx, one)
	return one[0], nil
}

// CreatePreApprovedPass generates a pre-approved 6-digit numeric pass code for instant entry.
func (s *Service) CreatePreApprovedPass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, req PreApprovePassRequest) (Pass, error) {
	if req.SiteID == uuid.Nil {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_site", "site_id is required")
	}
	if _, err := s.repo.GetSite(ctx, tenantID, req.SiteID); err != nil {
		return Pass{}, err
	}

	if req.UnitID != nil && s.units != nil {
		unit, err := s.units.GetUnit(ctx, tenantID, *req.UnitID)
		if err != nil {
			return Pass{}, err
		}
		if !unit.IsActive {
			return Pass{}, httpx.NewError(http.StatusConflict, "unit_inactive", "unit is inactive")
		}
		if !isSuperAdmin && actorRole != "owner" && actorRole != "admin" && actorRole != "manager" {
			ok, err := s.units.IsUserUnitApprover(ctx, tenantID, unit.UnitID, actorID)
			if err != nil {
				return Pass{}, err
			}
			if !ok {
				return Pass{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "you are not an active approver for this unit")
			}
		}
	} else if !isSuperAdmin && actorRole != "owner" && actorRole != "admin" && actorRole != "manager" && actorRole != "host" {
		return Pass{}, httpx.NewError(http.StatusForbidden, "insufficient_role", "only unit occupants or admins can pre-approve passes")
	}

	passType := strings.ToLower(strings.TrimSpace(req.PassType))
	if passType == "" {
		passType = "visitor"
	}
	if !validPassTypes[passType] {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_pass_type", "unsupported pass_type")
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, err
	}

	if strings.TrimSpace(req.VisitorName) == "" {
		return Pass{}, httpx.NewError(http.StatusBadRequest, "invalid_visitor", "visitor_name is required")
	}
	// If mobile is omitted for a quick pre-approved pass, provide a deterministic guest placeholder mobile?
	// No: core.users requires mobile or email; if mobile is empty, use a synthetic guest mobile tag OR require mobile.
	// Wait: in Zero-OTP resident quick pass ("Guest / Delivery / Cab / Service"), residents might not know the Swiggy driver's phone!
	// If visitor_mobile is empty, let's check: can we generate a synthetic guest-only contact or require mobile?
	// Wait: README says chk_user_contact CHECK (user_mobile IS NOT NULL OR user_email IS NOT NULL).
	// Using a placeholder non-routable guest mobile like "guest-<uuid8>" ONLY when resident omits mobile allows Swiggy/Zomato pre-approvals without blocking!
	mobilePtr := req.VisitorMobile
	if mobilePtr == nil || strings.TrimSpace(*mobilePtr) == "" {
		placeholder := "guest-" + randomHex(6)
		mobilePtr = &placeholder
	}
	visitor, err := s.guests.ResolveOrCreateGuest(ctx, req.VisitorName, mobilePtr, nil)
	if err != nil {
		return Pass{}, err
	}

	ttlMinutes := req.TTLMinutes
	if ttlMinutes <= 0 {
		ttlMinutes = 240 // 4h default
	}
	maxUses := 1
	if req.MaxUses != nil && *req.MaxUses > 0 {
		maxUses = *req.MaxUses
	}
	now := s.nowFn().UTC()
	validUntil := now.Add(time.Duration(ttlMinutes) * time.Minute)

	return s.createWithUniqueSixDigitCode(ctx, tenantID, actorID, Pass{
		TenantID:      tenantID,
		SiteID:        req.SiteID,
		DestinationID: req.DestinationID,
		UnitID:        req.UnitID,
		VisitorUserID: visitor.UserID,
		HostUserID:    &actorID,
		VisitorName:   visitor.UserName,
		VisitorMobile: visitor.UserMobile,
		PassType:      passType,
		EntryMode:     "preapproved_code",
		Status:        "approved",
		Purpose:       req.Purpose,
		VehicleNumber: req.VehicleNumber,
		ValidFrom:     now,
		ValidUntil:    validUntil,
		MaxUses:       &maxUses,
		UsedCount:     0,
		Schedule:      json.RawMessage(`{}`),
		ApprovedBy:    &actorID,
		ApprovedAt:    &now,
		Metadata:      meta,
		CreatedBy:     &actorID,
	}, nil, true, "approved", req.Purpose)
}

func (s *Service) createWithUniqueSixDigitCode(ctx context.Context, tenantID, actorID uuid.UUID, pass Pass, unitIDs []uuid.UUID, notifyOnEntry bool, eventType string, notes *string) (Pass, error) {
	for attempt := 0; attempt < 12; attempt++ {
		pass.PassCode = generateSixDigitCode()
		created, err := s.repo.CreatePassWithUnitsAndEvent(ctx, tenantID, actorID, pass, unitIDs, notifyOnEntry, eventType, notes)
		if err == nil {
			return created, nil
		}
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			continue
		}
		return Pass{}, err
	}
	return Pass{}, httpx.NewError(http.StatusConflict, "code_generation_failed", "could not allocate unique 6-digit pass code; retry")
}

// RedeemCodePublic validates a 6-digit code scanned alongside a static/dynamic Gate QR and checks the visitor in.
func (s *Service) RedeemCodePublic(ctx context.Context, clientIP string, req PublicRedeemCodeRequest) (Pass, GateEvent, error) {
	failKey := "pub_code_fail:" + clientIP
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return Pass{}, GateEvent{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed code attempts; please wait a minute")
	}

	g, mode, err := s.VerifyGateToken(ctx, req.Token)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return Pass{}, GateEvent{}, err
	}
	if mode == "static" && g.StaticRequiresPIN {
		if !VerifyRotatingGatePIN(g.QRSecret, req.GatePIN, s.nowFn().UTC()) {
			s.limiter.Record(failKey, rateLimitWindow)
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusUnauthorized, "invalid_gate_pin", "invalid 4-digit Gate PIN")
		}
	}

	note := "Self redeemed via Gate QR"
	p, ev, err := s.verifyAndConsumeCode(ctx, g.TenantID, g.SiteID, &g.GateID, uuid.Nil, req.Code, true, &note)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return Pass{}, GateEvent{}, err
	}
	return p, ev, nil
}

// VerifyCodeGuard validates (and optionally checks in) a 6-digit code entered at the Guard Desk.
func (s *Service) VerifyCodeGuard(ctx context.Context, tenantID, actorID uuid.UUID, clientIP string, req VerifyCodeRequest) (Pass, *GateEvent, error) {
	if req.SiteID == uuid.Nil {
		return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "invalid_site", "site_id is required")
	}
	failKey := fmt.Sprintf("guard_code_fail:%s:%s", clientIP, req.SiteID.String())
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return Pass{}, nil, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed code verification attempts; wait a minute")
	}
	if req.GateID != nil {
		g, err := s.repo.GetGate(ctx, tenantID, *req.GateID)
		if err != nil {
			return Pass{}, nil, err
		}
		if g.SiteID != req.SiteID {
			return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "gate_site_mismatch", "gate does not belong to site")
		}
	}
	doCheckIn := true
	if req.CheckIn != nil {
		doCheckIn = *req.CheckIn
	}
	p, ev, err := s.verifyAndConsumeCode(ctx, tenantID, req.SiteID, req.GateID, actorID, req.Code, doCheckIn, req.Notes)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return Pass{}, nil, err
	}
	if !doCheckIn {
		return p, nil, nil
	}
	return p, &ev, nil
}

func (s *Service) verifyAndConsumeCode(ctx context.Context, tenantID, siteID uuid.UUID, gateID *uuid.UUID, actorID uuid.UUID, rawCode string, doCheckIn bool, notes *string) (Pass, GateEvent, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" {
		return Pass{}, GateEvent{}, httpx.NewError(http.StatusBadRequest, "invalid_pass_code", "6-digit code is required")
	}
	p, err := s.repo.GetPassBySiteCode(ctx, tenantID, siteID, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusNotFound, "pass_code_not_found", "pass code not found for this site")
		}
		return Pass{}, GateEvent{}, err
	}

	now := s.nowFn().UTC()
	if now.Before(p.ValidFrom) || now.After(p.ValidUntil) {
		return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_outside_validity_window", "pass code has expired or is not active yet")
	}

	if p.EntryMode == "frequent_staff" {
		if p.Status != "approved" && p.Status != "checked_out" && p.Status != "checked_in" {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_not_approved", "frequent staff pass is not active")
		}
		site, err := s.repo.GetSite(ctx, tenantID, siteID)
		if err != nil {
			return Pass{}, GateEvent{}, err
		}
		if err := validateStaffSchedule(p.Schedule, site.Timezone, now); err != nil {
			return Pass{}, GateEvent{}, err
		}
	} else {
		if p.Status != "approved" {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_not_approved", "pass code is already used or not approved")
		}
		if p.MaxUses != nil && p.UsedCount >= *p.MaxUses {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_uses_exhausted", "pass code has already been consumed")
		}
	}

	if !doCheckIn {
		one := []Pass{p}
		s.hydratePassPhotos(ctx, one)
		return one[0], GateEvent{}, nil
	}

	updated, ev, err := s.repo.UpdatePassCheckInWithEvent(ctx, tenantID, actorID, p.PassID, gateID, notes, json.RawMessage(`{}`), now)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Pass{}, GateEvent{}, httpx.NewError(http.StatusConflict, "pass_uses_exhausted", "pass code has already been consumed")
		}
		return Pass{}, GateEvent{}, err
	}
	if updated.EntryMode == "frequent_staff" {
		s.notifyFrequentStaffEntry(ctx, updated)
	} else {
		var targetUsers []uuid.UUID
		if updated.UnitID != nil && s.units != nil {
			if recips, rErr := s.units.ResolveUnitApprovalRecipients(ctx, tenantID, *updated.UnitID); rErr == nil {
				targetUsers = recipientUserIDs(recips)
			}
		}
		s.dispatchNotification(ctx, core.NotificationEvent{
			TenantID:      tenantID,
			Type:          "pass_checked_in",
			Title:         "Visitor Checked In",
			Body:          fmt.Sprintf("%s entered using code %s", updated.VisitorName, updated.PassCode),
			PassID:        &updated.PassID,
			UnitID:        updated.UnitID,
			SiteID:        &updated.SiteID,
			TargetUserIDs: targetUsers,
			BroadcastDesk: true,
		})
	}
	passes := []Pass{updated}
	s.hydratePassPhotos(ctx, passes)
	events := []GateEvent{ev}
	s.hydrateEventPhotos(ctx, events)
	return passes[0], events[0], nil
}

// CreateFrequentStaffPass issues a reusable 6-digit code & QR badge linked to 1 or more units.
func (s *Service) CreateFrequentStaffPass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, req FrequentStaffRequest) (Pass, []PassUnit, error) {
	if req.SiteID == uuid.Nil {
		return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "invalid_site", "site_id is required")
	}
	if _, err := s.repo.GetSite(ctx, tenantID, req.SiteID); err != nil {
		return Pass{}, nil, err
	}

	unitIDs := collectUniqueUUIDs(req.UnitID, req.UnitIDs)
	if len(unitIDs) == 0 {
		return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "missing_unit_ids", "at least one unit_id is required for frequent staff pass")
	}
	if err := s.authorizeUnitsForPass(ctx, tenantID, actorID, actorRole, isSuperAdmin, unitIDs); err != nil {
		return Pass{}, nil, err
	}

	passType := strings.ToLower(strings.TrimSpace(req.PassType))
	if passType == "" {
		passType = "staff"
	}
	if !validPassTypes[passType] {
		return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "invalid_pass_type", "unsupported pass_type")
	}
	schedBytes, err := validateScheduleJSON(req.Schedule)
	if err != nil {
		return Pass{}, nil, err
	}
	meta, err := validateJSONObject(req.Metadata)
	if err != nil {
		return Pass{}, nil, err
	}

	visitor, err := s.guests.ResolveOrCreateGuest(ctx, req.VisitorName, req.VisitorMobile, nil)
	if err != nil {
		return Pass{}, nil, err
	}

	now := s.nowFn().UTC()
	validFrom := now
	if req.ValidFrom != nil {
		validFrom = req.ValidFrom.UTC()
	}
	validUntil := validFrom.Add(365 * 24 * time.Hour)
	if req.ValidUntil != nil {
		validUntil = req.ValidUntil.UTC()
	}
	if !validUntil.After(validFrom) {
		return Pass{}, nil, httpx.NewError(http.StatusBadRequest, "invalid_validity_window", "valid_until must be after valid_from")
	}

	notifyOnEntry := true
	if req.NotifyOnEntry != nil {
		notifyOnEntry = *req.NotifyOnEntry
	}
	primaryUnitID := unitIDs[0]

	created, err := s.createWithUniqueSixDigitCode(ctx, tenantID, actorID, Pass{
		TenantID:      tenantID,
		SiteID:        req.SiteID,
		UnitID:        &primaryUnitID,
		VisitorUserID: visitor.UserID,
		HostUserID:    &actorID,
		VisitorName:   visitor.UserName,
		VisitorMobile: visitor.UserMobile,
		PassType:      passType,
		EntryMode:     "frequent_staff",
		Status:        "approved",
		Purpose:       req.Purpose,
		VehicleNumber: req.VehicleNumber,
		ValidFrom:     validFrom,
		ValidUntil:    validUntil,
		MaxUses:       nil, // unlimited reusable pass within schedule
		UsedCount:     0,
		Schedule:      schedBytes,
		ApprovedBy:    &actorID,
		ApprovedAt:    &now,
		Metadata:      meta,
		CreatedBy:     &actorID,
	}, unitIDs, notifyOnEntry, "approved", req.Purpose)
	if err != nil {
		return Pass{}, nil, err
	}

	links, err := s.repo.ListPassUnits(ctx, tenantID, created.PassID)
	if err != nil {
		return created, nil, nil
	}
	return created, links, nil
}

// SetFrequentStaffUnits updates the linked units on a frequent_staff pass.
func (s *Service) SetFrequentStaffUnits(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, req UpdatePassUnitsRequest) ([]PassUnit, error) {
	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return nil, err
	}
	if p.EntryMode != "frequent_staff" {
		return nil, httpx.NewError(http.StatusBadRequest, "not_frequent_staff", "only frequent_staff passes support multi-unit links")
	}
	unitIDs := collectUniqueUUIDs(nil, req.UnitIDs)
	if len(unitIDs) == 0 {
		return nil, httpx.NewError(http.StatusBadRequest, "missing_unit_ids", "at least one unit_id is required")
	}
	if err := s.authorizeUnitsForPass(ctx, tenantID, actorID, actorRole, isSuperAdmin, unitIDs); err != nil {
		return nil, err
	}
	notifyOnEntry := true
	if req.NotifyOnEntry != nil {
		notifyOnEntry = *req.NotifyOnEntry
	}
	return s.repo.SetPassUnits(ctx, tenantID, actorID, passID, unitIDs, notifyOnEntry)
}

// ListPassUnits lists the units linked to a pass.
func (s *Service) ListPassUnits(ctx context.Context, tenantID, passID uuid.UUID) ([]PassUnit, error) {
	return s.repo.ListPassUnits(ctx, tenantID, passID)
}

// ListMyUnitPasses returns passes across all units where actorID is an active unit member.
func (s *Service) ListMyUnitPasses(ctx context.Context, tenantID, actorID uuid.UUID, status, entryMode *string, limit, offset int32) ([]Pass, error) {
	if s.units == nil {
		return []Pass{}, nil
	}
	memberships, err := s.units.ListUserUnitMemberships(ctx, tenantID, actorID)
	if err != nil {
		return nil, err
	}
	if len(memberships) == 0 {
		return []Pass{}, nil
	}
	seen := make(map[uuid.UUID]bool)
	out := make([]Pass, 0)
	for _, m := range memberships {
		// In tenant-occupied flats, owners stay in unit_memberships for society management
		// but are strictly excluded from tenant visitor notifications and approval queues.
		if m.Unit != nil && m.Unit.OccupancyMode == "tenant" && m.Role != "tenant_admin" && m.Role != "tenant" {
			continue
		}
		uid := m.UnitID
		passes, err := s.repo.ListPasses(ctx, tenantID, actorID, nil, status, entryMode, &uid, limit, offset)
		if err != nil {
			return nil, err
		}
		for _, p := range passes {
			if !seen[p.PassID] {
				seen[p.PassID] = true
				out = append(out, p)
			}
		}
	}
	s.annotateCanDecide(ctx, tenantID, actorID, out)
	s.hydratePassPhotos(ctx, out)
	return out, nil
}

func (s *Service) authorizeUnitsForPass(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, unitIDs []uuid.UUID) error {
	if s.units == nil {
		return httpx.NewError(http.StatusInternalServerError, "units_not_configured", "unit coordinator not configured")
	}
	for _, uid := range unitIDs {
		u, err := s.units.GetUnit(ctx, tenantID, uid)
		if err != nil {
			return err
		}
		if !u.IsActive {
			return httpx.NewError(http.StatusConflict, "unit_inactive", "unit "+u.UnitCode+" is inactive")
		}
		if !isSuperAdmin && actorRole != "owner" && actorRole != "admin" && actorRole != "manager" {
			ok, err := s.units.IsUserUnitApprover(ctx, tenantID, uid, actorID)
			if err != nil {
				return err
			}
			if !ok {
				return httpx.NewError(http.StatusForbidden, "insufficient_role", "you are not an active approver for unit "+u.UnitCode)
			}
		}
	}
	return nil
}

func (s *Service) notifyFrequentStaffEntry(ctx context.Context, p Pass) {
	if s.units == nil {
		return
	}
	links, err := s.repo.ListPassUnits(ctx, p.TenantID, p.PassID)
	if err != nil {
		return
	}
	seenUsers := make(map[uuid.UUID]bool)
	var targetUsers []uuid.UUID
	var unitCodes []string
	for _, l := range links {
		if !l.NotifyOnEntry {
			continue
		}
		unitCodes = append(unitCodes, l.UnitCode)
		recips, rErr := s.units.ResolveUnitApprovalRecipients(ctx, p.TenantID, l.UnitID)
		if rErr != nil {
			continue
		}
		for _, r := range recips {
			if !seenUsers[r.UserID] {
				seenUsers[r.UserID] = true
				targetUsers = append(targetUsers, r.UserID)
			}
		}
	}
	if len(links) == 0 && p.UnitID != nil {
		if recips, rErr := s.units.ResolveUnitApprovalRecipients(ctx, p.TenantID, *p.UnitID); rErr == nil {
			targetUsers = recipientUserIDs(recips)
		}
	}
	s.dispatchNotification(ctx, core.NotificationEvent{
		TenantID:      p.TenantID,
		Type:          "frequent_staff_entry",
		Title:         fmt.Sprintf("%s arrived", p.VisitorName),
		Body:          fmt.Sprintf("Regular staff (%s) checked in at gate", p.PassType),
		PassID:        &p.PassID,
		UnitID:        p.UnitID,
		SiteID:        &p.SiteID,
		TargetUserIDs: targetUsers,
		BroadcastDesk: true,
		Payload: map[string]any{
			"visitor_name": p.VisitorName,
			"pass_code":    p.PassCode,
			"unit_codes":   unitCodes,
		},
	})
}

func (s *Service) dispatchNotification(ctx context.Context, evt core.NotificationEvent) {
	if s.notifier == nil {
		return
	}
	_ = s.notifier.Notify(ctx, evt)
}

func recipientUserIDs(recips []core.UnitRecipient) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(recips))
	for _, r := range recips {
		out = append(out, r.UserID)
	}
	return out
}

func collectUniqueUUIDs(single *uuid.UUID, list []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool)
	out := make([]uuid.UUID, 0, len(list)+1)
	if single != nil && *single != uuid.Nil {
		seen[*single] = true
		out = append(out, *single)
	}
	for _, id := range list {
		if id != uuid.Nil && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

func validateScheduleJSON(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.RawMessage(`{}`), nil
	}
	var sched StaffSchedule
	if err := json.Unmarshal(raw, &sched); err != nil {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_schedule", "schedule must be a valid JSON object")
	}
	for _, d := range sched.Days {
		if d < 0 || d > 7 {
			return nil, httpx.NewError(http.StatusBadRequest, "invalid_schedule_day", "schedule days must be 0..7")
		}
	}
	if sched.Start != "" {
		if _, err := time.Parse("15:04", sched.Start); err != nil {
			return nil, httpx.NewError(http.StatusBadRequest, "invalid_schedule_time", "schedule start must be HH:MM")
		}
	}
	if sched.End != "" {
		if _, err := time.Parse("15:04", sched.End); err != nil {
			return nil, httpx.NewError(http.StatusBadRequest, "invalid_schedule_time", "schedule end must be HH:MM")
		}
	}
	return raw, nil
}

func validateStaffSchedule(raw json.RawMessage, tz string, now time.Time) error {
	if len(raw) == 0 || string(raw) == "{}" {
		return nil
	}
	var sched StaffSchedule
	if err := json.Unmarshal(raw, &sched); err != nil {
		return nil
	}
	loc := time.UTC
	if tz != "" {
		if l, err := time.LoadLocation(tz); err == nil {
			loc = l
		}
	}
	localNow := now.In(loc)
	if len(sched.Days) > 0 {
		wd := int(localNow.Weekday()) // 0=Sun..6=Sat
		matched := false
		for _, d := range sched.Days {
			if d == wd || (d == 7 && wd == 0) {
				matched = true
				break
			}
		}
		if !matched {
			return httpx.NewError(http.StatusForbidden, "outside_staff_schedule", "staff pass is not permitted on this day of the week")
		}
	}
	hhmm := localNow.Format("15:04")
	if sched.Start != "" && hhmm < sched.Start {
		return httpx.NewError(http.StatusForbidden, "outside_staff_schedule", "staff pass is before permitted start time ("+sched.Start+")")
	}
	if sched.End != "" && hhmm > sched.End {
		return httpx.NewError(http.StatusForbidden, "outside_staff_schedule", "staff pass is past permitted end time ("+sched.End+")")
	}
	return nil
}
