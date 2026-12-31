package gate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"projectx/backend/internal/httpx"
)

const (
	visitorPhotoMaxBytes   = 500 * 1024 // 500 KB (matches Supabase bucket 524288 limit)
	visitorPhotoURLTTLSecs = 15 * 60    // 15-minute signed URL TTL
)

func detectVisitorPhotoMime(data []byte) (contentType string, ext string, err error) {
	if len(data) == 0 {
		return "", "", httpx.NewError(http.StatusBadRequest, "empty_photo", "visitor photo file is empty")
	}
	if len(data) > visitorPhotoMaxBytes {
		return "", "", httpx.NewError(http.StatusBadRequest, "photo_too_large", "visitor photo must be 500 KB or smaller")
	}
	detected := http.DetectContentType(data)
	switch detected {
	case "image/jpeg":
		return "image/jpeg", "jpg", nil
	case "image/webp":
		return "image/webp", "webp", nil
	default:
		// Explicit magic-byte fallback in case of unusual headers
		if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
			return "image/jpeg", "jpg", nil
		}
		if len(data) >= 12 && bytes.Equal(data[0:4], []byte("RIFF")) && bytes.Equal(data[8:12], []byte("WEBP")) {
			return "image/webp", "webp", nil
		}
		return "", "", httpx.NewError(http.StatusBadRequest, "invalid_photo_type", "visitor photo must be image/jpeg or image/webp")
	}
}

func validatePublicVisitorPhotoPath(tenantID uuid.UUID, raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	p := strings.TrimSpace(*raw)
	if p == "" {
		return nil, nil
	}
	if strings.Contains(p, "..") || strings.Contains(p, "\\") || strings.HasPrefix(p, "/") {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_photo_path", "invalid visitor_photo_path")
	}
	prefix := tenantID.String() + "/"
	if !strings.HasPrefix(p, prefix) {
		return nil, httpx.NewError(http.StatusForbidden, "photo_tenant_mismatch", "visitor_photo_path must belong to the gate workspace")
	}
	lower := strings.ToLower(p)
	if !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") && !strings.HasSuffix(lower, ".webp") {
		return nil, httpx.NewError(http.StatusBadRequest, "invalid_photo_path", "visitor_photo_path must end in .jpg or .webp")
	}
	return &p, nil
}

func (s *Service) hydratePassPhotos(ctx context.Context, passes []Pass) {
	if s.storage == nil || !s.storage.Configured() || len(passes) == 0 {
		return
	}
	cache := make(map[string]string)
	for i := range passes {
		if passes[i].VisitorPhotoPath == nil {
			continue
		}
		path := strings.TrimSpace(*passes[i].VisitorPhotoPath)
		if path == "" {
			continue
		}
		if cached, ok := cache[path]; ok {
			u := cached
			passes[i].VisitorPhotoURL = &u
			continue
		}
		signed, err := s.storage.CreateSignedURL(ctx, path, visitorPhotoURLTTLSecs)
		if err != nil || signed == "" {
			continue
		}
		cache[path] = signed
		u := signed
		passes[i].VisitorPhotoURL = &u
	}
}

func (s *Service) hydrateSummaryPhotos(ctx context.Context, items []SitePassSummaryItem) {
	if s.storage == nil || !s.storage.Configured() || len(items) == 0 {
		return
	}
	cache := make(map[string]string)
	for i := range items {
		if items[i].VisitorPhotoPath == nil {
			continue
		}
		path := strings.TrimSpace(*items[i].VisitorPhotoPath)
		if path == "" {
			continue
		}
		if cached, ok := cache[path]; ok {
			u := cached
			items[i].VisitorPhotoURL = &u
			continue
		}
		signed, err := s.storage.CreateSignedURL(ctx, path, visitorPhotoURLTTLSecs)
		if err != nil || signed == "" {
			continue
		}
		cache[path] = signed
		u := signed
		items[i].VisitorPhotoURL = &u
	}
}

func (s *Service) hydrateEventPhotos(ctx context.Context, events []GateEvent) {
	if s.storage == nil || !s.storage.Configured() || len(events) == 0 {
		return
	}
	cache := make(map[string]string)
	for i := range events {
		if events[i].VisitorPhotoPath == nil {
			continue
		}
		path := strings.TrimSpace(*events[i].VisitorPhotoPath)
		if path == "" {
			continue
		}
		if cached, ok := cache[path]; ok {
			u := cached
			events[i].VisitorPhotoURL = &u
			continue
		}
		signed, err := s.storage.CreateSignedURL(ctx, path, visitorPhotoURLTTLSecs)
		if err != nil || signed == "" {
			continue
		}
		cache[path] = signed
		u := signed
		events[i].VisitorPhotoURL = &u
	}
}

// UploadPublicVisitorPhoto validates Step-1 visitor session + JPEG/WEBP bytes (<=500KB) and stores to private visitor-photos bucket.
func (s *Service) UploadPublicVisitorPhoto(ctx context.Context, clientIP, visitorSessionToken string, data []byte) (PublicVisitorPhotoUploadResponse, error) {
	failKey := "pub_photo_fail:" + clientIP
	burstKey := "pub_photo_burst:" + clientIP
	if !s.limiter.Allow(failKey, rateLimitMaxFails, rateLimitWindow) {
		return PublicVisitorPhotoUploadResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many failed photo uploads; please wait a minute")
	}
	if !s.limiter.Allow(burstKey, rateLimitBurstMax, rateLimitWindow) {
		return PublicVisitorPhotoUploadResponse{}, httpx.NewError(http.StatusTooManyRequests, "rate_limited", "too many photo uploads; please wait a moment")
	}

	sessionTok := strings.TrimSpace(visitorSessionToken)
	if sessionTok == "" {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicVisitorPhotoUploadResponse{}, httpx.NewError(http.StatusUnauthorized, "visitor_session_required", "Step 1 mobile OTP and location verification are required")
	}
	sessionGateID, _, _, _, _, err := parseVisitorSessionToken(sessionTok)
	if err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicVisitorPhotoUploadResponse{}, err
	}
	g, err := s.repo.GetGateByIDPublic(ctx, sessionGateID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.limiter.Record(failKey, rateLimitWindow)
			return PublicVisitorPhotoUploadResponse{}, httpx.NewError(http.StatusUnauthorized, "invalid_visitor_session", "gate session is invalid or inactive")
		}
		return PublicVisitorPhotoUploadResponse{}, err
	}
	if _, err := VerifyVisitorSessionToken(g.QRSecret, sessionTok, g.GateID, s.nowFn().UTC()); err != nil {
		s.limiter.Record(failKey, rateLimitWindow)
		return PublicVisitorPhotoUploadResponse{}, err
	}

	contentType, ext, err := detectVisitorPhotoMime(data)
	if err != nil {
		return PublicVisitorPhotoUploadResponse{}, err
	}
	if s.storage == nil || !s.storage.Configured() {
		return PublicVisitorPhotoUploadResponse{}, httpx.NewError(http.StatusServiceUnavailable, "photo_storage_not_configured", "visitor photo storage is not configured")
	}

	objectPath := fmt.Sprintf("%s/%s/%s.%s", g.TenantID.String(), s.nowFn().UTC().Format("2006-01"), uuid.NewString(), ext)
	if err := s.storage.Upload(ctx, objectPath, contentType, data); err != nil {
		return PublicVisitorPhotoUploadResponse{}, fmt.Errorf("upload visitor photo: %w", err)
	}
	return PublicVisitorPhotoUploadResponse{PhotoPath: objectPath}, nil
}

// UploadGuardPassPhoto attaches a visitor photo from the Guard Desk to an operational pass.
func (s *Service) UploadGuardPassPhoto(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, passID uuid.UUID, data []byte) (Pass, error) {
	if !isSuperAdmin && actorRole != "guard" {
		if actorRole == "owner" || actorRole == "admin" || actorRole == "manager" {
			return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; guards manage gate check-in photos")
		}
		return Pass{}, httpx.NewError(http.StatusForbidden, "guard_role_required", "only gate guards may capture visitor photos on passes")
	}

	p, err := s.repo.GetPassByID(ctx, tenantID, passID)
	if err != nil {
		return Pass{}, err
	}
	if !isSuperAdmin && !s.isPassInGuardOperationalScope(ctx, tenantID, actorID, p, nil) {
		return Pass{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_to_active_gate_queue", "guards can only update active operational passes")
	}

	contentType, ext, err := detectVisitorPhotoMime(data)
	if err != nil {
		return Pass{}, err
	}
	if s.storage == nil || !s.storage.Configured() {
		return Pass{}, httpx.NewError(http.StatusServiceUnavailable, "photo_storage_not_configured", "visitor photo storage is not configured")
	}

	objectPath := fmt.Sprintf("%s/%s/%s.%s", tenantID.String(), s.nowFn().UTC().Format("2006-01"), uuid.NewString(), ext)
	if err := s.storage.Upload(ctx, objectPath, contentType, data); err != nil {
		return Pass{}, fmt.Errorf("upload guard pass photo: %w", err)
	}

	updated, err := s.repo.UpdatePassVisitorPhoto(ctx, tenantID, actorID, passID, objectPath)
	if err != nil {
		return Pass{}, err
	}
	one := []Pass{updated}
	s.annotateCanDecide(ctx, tenantID, actorID, one)
	s.hydratePassPhotos(ctx, one)
	return one[0], nil
}

// GetSiteSummary returns live premises and today's shift-handover metrics for Guards and Super Admin.
func (s *Service) GetSiteSummary(ctx context.Context, tenantID, actorID uuid.UUID, actorRole string, isSuperAdmin bool, siteID uuid.UUID) (SiteSummaryResponse, error) {
	if !isSuperAdmin && actorRole != "guard" {
		if actorRole == "owner" || actorRole == "admin" || actorRole == "manager" {
			return SiteSummaryResponse{}, httpx.NewError(http.StatusForbidden, "visitor_logs_restricted_request_export", "visitor logs are private to residents; submit an audited export request to Platform Admin if needed")
		}
		return SiteSummaryResponse{}, httpx.NewError(http.StatusForbidden, "guard_role_required", "guard or super admin access required for site summary")
	}

	site, err := s.repo.GetSite(ctx, tenantID, siteID)
	if err != nil {
		return SiteSummaryResponse{}, err
	}
	tzName := strings.TrimSpace(site.Timezone)
	if tzName == "" {
		tzName = "UTC"
	}
	loc, err := time.LoadLocation(tzName)
	if err != nil {
		loc = time.UTC
		tzName = "UTC"
	}

	nowLocal := s.nowFn().In(loc)
	y, m, d := nowLocal.Date()
	startOfDayLocal := time.Date(y, m, d, 0, 0, 0, 0, loc)
	sinceUTC := startOfDayLocal.UTC()

	passes, err := s.repo.ListPassesBySiteWithUnitCode(ctx, tenantID, actorID, siteID)
	if err != nil {
		return SiteSummaryResponse{}, err
	}
	inside := make([]SitePassSummaryItem, 0)
	pendingCount := 0
	for _, p := range passes {
		switch p.Status {
		case "checked_in":
			inside = append(inside, p)
		case "pending":
			pendingCount++
		}
	}
	s.hydrateSummaryPhotos(ctx, inside)

	events, err := s.repo.ListGateEventsBySiteSince(ctx, tenantID, actorID, siteID, sinceUTC)
	if err != nil {
		return SiteSummaryResponse{}, err
	}

	checkinsToday := 0
	checkoutsToday := 0
	autoCheckoutsToday := 0
	for _, ev := range events {
		switch ev.EventType {
		case "checked_in":
			checkinsToday++
		case "checked_out":
			checkoutsToday++
			if len(ev.Metadata) > 0 {
				var meta map[string]any
				if json.Unmarshal(ev.Metadata, &meta) == nil {
					if src, _ := meta["checkout_source"].(string); src == "auto_midnight" || src == "auto_geofence" {
						autoCheckoutsToday++
					}
				}
			}
		}
	}

	return SiteSummaryResponse{
		SiteID:                site.SiteID,
		SiteName:              site.Name,
		SiteTimezone:          tzName,
		CurrentlyInsideCount:  len(inside),
		PendingApprovalsCount: pendingCount,
		TodayCheckinsCount:    checkinsToday,
		TodayCheckoutsCount:   checkoutsToday,
		AutoCheckoutsToday:    autoCheckoutsToday,
		CurrentlyInside:       inside,
	}, nil
}
