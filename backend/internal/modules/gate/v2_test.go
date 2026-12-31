package gate

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/core"
)

func TestDynamicQRAndRotatingPIN(t *testing.T) {
	gateID := uuid.New()
	secret := "super-secret-hex-key"
	now := time.Unix(1766700000, 0).UTC()
	bucket := now.Unix() / dynamicBucketSeconds

	tok := SignDynamicGateToken(gateID, secret, bucket)
	parsedID, parsedBucket, sig, err := parseDynamicGateToken(tok)
	if err != nil {
		t.Fatalf("parseDynamicGateToken: %v", err)
	}
	if parsedID != gateID || parsedBucket != bucket || len(sig) != 16 {
		t.Fatalf("unexpected parsed token fields")
	}

	pin := ComputeRotatingGatePIN(secret, bucket)
	if len(pin) != 4 {
		t.Fatalf("expected 4-digit pin, got %q", pin)
	}
	if !VerifyRotatingGatePIN(secret, pin, now) {
		t.Fatalf("expected pin to verify in current bucket")
	}
	if !VerifyRotatingGatePIN(secret, pin, now.Add(60*time.Second)) {
		t.Fatalf("expected pin to verify in 60s grace bucket")
	}
	if VerifyRotatingGatePIN(secret, pin, now.Add(130*time.Second)) {
		t.Fatalf("expected pin to expire after 2 buckets")
	}
}

func TestStaffScheduleValidation(t *testing.T) {
	// Friday 2026-12-25 10:30 IST (UTC+05:30 => 05:00 UTC)
	loc, _ := time.LoadLocation("Asia/Kolkata")
	fridayMorning := time.Date(2026, 12, 25, 10, 30, 0, 0, loc).UTC()

	allowed := json.RawMessage(`{"days":[1,2,3,4,5,6],"start":"07:00","end":"20:00"}`)
	if err := validateStaffSchedule(allowed, "Asia/Kolkata", fridayMorning); err != nil {
		t.Fatalf("expected schedule to allow Friday 10:30 IST, got %v", err)
	}

	lateNight := time.Date(2026, 12, 25, 22, 0, 0, 0, loc).UTC()
	if err := validateStaffSchedule(allowed, "Asia/Kolkata", lateNight); err == nil {
		t.Fatalf("expected schedule to reject 22:00 IST")
	}

	sundayMorning := time.Date(2026, 12, 27, 10, 0, 0, 0, loc).UTC()
	if err := validateStaffSchedule(allowed, "Asia/Kolkata", sundayMorning); err == nil {
		t.Fatalf("expected schedule to reject Sunday")
	}
}

type stubMidnightRepo struct {
	Repository
	checkedIn  []CheckedInPassWithSiteTZ
	checkedOut []uuid.UUID
}

func (s *stubMidnightRepo) ListCheckedInPassesWithSiteTZ(_ context.Context) ([]CheckedInPassWithSiteTZ, error) {
	return s.checkedIn, nil
}

func (s *stubMidnightRepo) AutoCheckOutPassMidnightWithEvent(_ context.Context, tenantID, passID uuid.UUID, _ *string, _ json.RawMessage, now time.Time) (Pass, GateEvent, error) {
	s.checkedOut = append(s.checkedOut, passID)
	reason := "auto_midnight"
	return Pass{PassID: passID, TenantID: tenantID, Status: "checked_out", CheckedOutAt: &now, CheckoutReason: &reason}, GateEvent{}, nil
}

func TestHaversineAndMidnightAutoCheckout(t *testing.T) {
	// Distance between (19.0822, 72.8417) and ~1.1km north (19.0922, 72.8417)
	dist := HaversineDistanceMeters(19.0822, 72.8417, 19.0922, 72.8417)
	if dist < 1000 || dist > 1200 {
		t.Fatalf("expected ~1112m Haversine distance, got %.2fm", dist)
	}
	if d0 := HaversineDistanceMeters(19.0822, 72.8417, 19.0822, 72.8417); d0 != 0 {
		t.Fatalf("expected 0m for identical points, got %.2f", d0)
	}

	loc, _ := time.LoadLocation("Asia/Kolkata")
	// Current time: 2026-12-26 00:10 IST
	now := time.Date(2026, 12, 26, 0, 10, 0, 0, loc).UTC()
	yesterdayCheckIn := time.Date(2026, 12, 25, 23, 50, 0, 0, loc).UTC()
	todayCheckIn := time.Date(2026, 12, 26, 0, 2, 0, 0, loc).UTC()

	pYesterday := uuid.New()
	pToday := uuid.New()
	repo := &stubMidnightRepo{
		checkedIn: []CheckedInPassWithSiteTZ{
			{Pass: Pass{PassID: pYesterday, TenantID: uuid.New(), SiteID: uuid.New(), Status: "checked_in", CheckedInAt: &yesterdayCheckIn}, SiteTimezone: "Asia/Kolkata"},
			{Pass: Pass{PassID: pToday, TenantID: uuid.New(), SiteID: uuid.New(), Status: "checked_in", CheckedInAt: &todayCheckIn}, SiteTimezone: "Asia/Kolkata"},
		},
	}
	svc := NewService(repo, nil)
	count, err := svc.RunMidnightAutoCheckout(context.Background(), now)
	if err != nil {
		t.Fatalf("RunMidnightAutoCheckout: %v", err)
	}
	if count != 1 || len(repo.checkedOut) != 1 || repo.checkedOut[0] != pYesterday {
		t.Fatalf("expected ONLY yesterday's pass %s to auto checkout, got count=%d checkedOut=%v", pYesterday, count, repo.checkedOut)
	}
}

func TestVisitorSessionTokenAndStaticOTP(t *testing.T) {
	gateID := uuid.New()
	secret := "visitor-session-secret"
	now := time.Unix(1766700000, 0).UTC()
	mobile := "+919876543210"

	if (StaticOTPProvider{}).Mode() != "static" {
		t.Fatalf("expected static OTP mode")
	}
	ok, err := (StaticOTPProvider{}).VerifyOTP(context.Background(), PublicGateInfo{}, mobile, "121212")
	if err != nil || !ok {
		t.Fatalf("expected 121212 static OTP to verify, ok=%v err=%v", ok, err)
	}
	bad, _ := (StaticOTPProvider{}).VerifyOTP(context.Background(), PublicGateInfo{}, mobile, "111111")
	if bad {
		t.Fatalf("expected wrong static OTP to fail")
	}

	tok := SignVisitorSessionToken(gateID, secret, mobile, now.Add(15*time.Minute))
	gotMob, err := VerifyVisitorSessionToken(secret, tok, gateID, now.Add(10*time.Minute))
	if err != nil || gotMob != mobile {
		t.Fatalf("expected valid visitor session token with mobile %s, got %q err=%v", mobile, gotMob, err)
	}
	if _, err := VerifyVisitorSessionToken(secret, tok, uuid.New(), now); err == nil {
		t.Fatalf("expected mismatched gate_id to fail")
	}
	if _, err := VerifyVisitorSessionToken(secret, tok, gateID, now.Add(16*time.Minute)); err == nil {
		t.Fatalf("expected expired visitor session token to fail")
	}
}

type stubTenantProvider struct {
	tenant core.Tenant
}

func (s stubTenantProvider) GetTenant(_ context.Context, _ uuid.UUID) (core.Tenant, error) {
	return s.tenant, nil
}

type stubSiteCreateRepo struct {
	Repository
	created []Site
}

func (r *stubSiteCreateRepo) CreateSite(_ context.Context, tenantID, _ uuid.UUID, req CreateSiteRequest) (Site, error) {
	s := Site{
		SiteID:          uuid.New(),
		TenantID:        tenantID,
		Name:            req.Name,
		Code:            req.Code,
		Address:         req.Address,
		Latitude:        req.Latitude,
		Longitude:       req.Longitude,
		GeofenceRadiusM: req.GeofenceRadiusM,
	}
	r.created = append(r.created, s)
	return s, nil
}

func TestCreateSiteTenantLocationInheritance(t *testing.T) {
	lat, lng := 19.077444, 72.848778
	line1, city, pin := "Pratap CHS, Vakola", "Mumbai", "400055"
	repo := &stubSiteCreateRepo{}
	svc := NewService(repo, nil)
	svc.SetTenantProvider(stubTenantProvider{
		tenant: core.Tenant{
			TenantID:        uuid.New(),
			AddressLine1:    &line1,
			City:            &city,
			Pincode:         &pin,
			Latitude:        &lat,
			Longitude:       &lng,
			GeofenceRadiusM: 350,
		},
	})

	// Omitted address, lat/lng, and radius -> inherit from tenant
	inherited, err := svc.CreateSite(context.Background(), uuid.New(), uuid.New(), CreateSiteRequest{
		Name: "Main Campus",
		Code: "MAIN",
	})
	if err != nil {
		t.Fatalf("CreateSite inherited: %v", err)
	}
	if inherited.Address == nil || *inherited.Address != "Pratap CHS, Vakola, Mumbai, 400055" {
		t.Fatalf("expected inherited formatted address, got %v", inherited.Address)
	}
	if inherited.Latitude == nil || *inherited.Latitude != lat || inherited.Longitude == nil || *inherited.Longitude != lng {
		t.Fatalf("expected inherited coords (%.6f, %.6f), got (%v, %v)", lat, lng, inherited.Latitude, inherited.Longitude)
	}
	if inherited.GeofenceRadiusM != 350 {
		t.Fatalf("expected inherited geofence_radius_m=350, got %d", inherited.GeofenceRadiusM)
	}

	// Explicit override -> preserve site-specific values
	oLat, oLng := 19.1200, 72.8500
	oAddr := "Annex Campus, Andheri"
	overridden, err := svc.CreateSite(context.Background(), uuid.New(), uuid.New(), CreateSiteRequest{
		Name:            "Annex Campus",
		Code:            "ANNEX",
		Address:         &oAddr,
		Latitude:        &oLat,
		Longitude:       &oLng,
		GeofenceRadiusM: 500,
	})
	if err != nil {
		t.Fatalf("CreateSite override: %v", err)
	}
	if overridden.Address == nil || *overridden.Address != oAddr || *overridden.Latitude != oLat || overridden.GeofenceRadiusM != 500 {
		t.Fatalf("expected site override preserved, got %+v", overridden)
	}
}
