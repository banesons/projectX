package server_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"projectx/backend/internal/core"
	"projectx/backend/internal/middleware"
	"projectx/backend/internal/modules/gate"
	"projectx/backend/internal/modules/pos"
	"projectx/backend/internal/server"
)

func TestRBACAndPrivacySecurityMatrix(t *testing.T) {
	coreRepo := newMemCore()
	gateRepo := newMemGate()
	posRepo := newMemPOS()
	coreRepo.gateRef = gateRepo
	coreRepo.posRef = posRepo

	coreSvc := core.NewService(coreRepo)
	gateSvc := gate.NewService(gateRepo, coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)
	gateSvc.SetAuditLogger(coreSvc)
	posSvc := pos.NewService(posRepo, coreSvc)

	verifier := &stubVerifier{
		users: map[string]middleware.AuthClaims{
			"super-tok":        {AuthUserID: uuid.New(), Email: "super@projectx.local", Name: "Super Admin", Verified: true},
			"owner-tok":        {AuthUserID: uuid.New(), Email: "owner@projectx.local", Name: "Tenant Owner", Verified: true},
			"admin-tok":        {AuthUserID: uuid.New(), Email: "admin@projectx.local", Name: "Society Admin", Verified: true},
			"guard-tok":        {AuthUserID: uuid.New(), Email: "guard@projectx.local", Name: "Gate Guard", Verified: true},
			"cashier-tok":      {AuthUserID: uuid.New(), Email: "cashier@projectx.local", Name: "POS Cashier", Verified: true},
			"kitchen-tok":      {AuthUserID: uuid.New(), Email: "kitchen@projectx.local", Name: "POS Kitchen", Verified: true},
			"viewer-tok":       {AuthUserID: uuid.New(), Email: "viewer@projectx.local", Name: "Plain Viewer", Verified: true},
			"member-admin-tok": {AuthUserID: uuid.New(), Email: "member.admin@projectx.local", Name: "Owner Occupant", Verified: true},
			"tenant-admin-tok": {AuthUserID: uuid.New(), Email: "tenant.admin@projectx.local", Name: "Tenant Occupant", Verified: true},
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

	// Provision users in core.users
	resolveUser := func(tok string) core.User {
		r := doReq(t, router, "GET", "/api/v1/core/me", tok, "", "", nil)
		if r.Code != http.StatusOK {
			t.Fatalf("resolve user %s failed (%d): %s", tok, r.Code, r.Body.String())
		}
		var u core.User
		_ = json.Unmarshal(r.Body.Bytes(), &u)
		return u
	}

	superUser := resolveUser("super-tok")
	coreRepo.admins[superUser.UserID] = core.PlatformAdmin{UserID: superUser.UserID, IsActive: true}

	resolveUser("owner-tok")
	adminUser := resolveUser("admin-tok")
	guardUser := resolveUser("guard-tok")
	cashierUser := resolveUser("cashier-tok")
	kitchenUser := resolveUser("kitchen-tok")
	viewerUser := resolveUser("viewer-tok")
	memberAdminUser := resolveUser("member-admin-tok")
	tenantAdminUser := resolveUser("tenant-admin-tok")

	// Owner creates a multi-vertical workspace (gate + pos) with GPS coordinates
	lat := 19.077444
	lng := 72.848778
	createTenantRes := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name":              "RBAC Matrix CHS & Bistro",
		"state_code":        "27",
		"latitude":          lat,
		"longitude":         lng,
		"geofence_radius_m": 250,
		"modules":           []string{"gate", "pos"},
	})
	if createTenantRes.Code != http.StatusCreated {
		t.Fatalf("create tenant failed (%d): %s", createTenantRes.Code, createTenantRes.Body.String())
	}
	var tenant core.Tenant
	_ = json.Unmarshal(createTenantRes.Body.Bytes(), &tenant)
	tid := tenant.TenantID.String()

	// Assign tenant roles
	assignTenantRole := func(u core.User, role string) {
		r := doReq(t, router, "PUT", "/api/v1/core/memberships", "owner-tok", tid, "", map[string]any{
			"user_id":   u.UserID,
			"user_name": u.UserName,
			"role":      role,
			"is_active": true,
		})
		if r.Code != http.StatusOK {
			t.Fatalf("assign role %s to %s failed (%d): %s", role, u.UserName, r.Code, r.Body.String())
		}
	}
	assignTenantRole(adminUser, "admin")
	assignTenantRole(guardUser, "guard")
	assignTenantRole(cashierUser, "cashier")
	assignTenantRole(kitchenUser, "kitchen")
	assignTenantRole(viewerUser, "viewer")
	assignTenantRole(memberAdminUser, "viewer")
	assignTenantRole(tenantAdminUser, "viewer")

	// Create 2 spatial units:
	// A-101 (owner mode -> memberAdminUser is member_admin)
	// B-202 (tenant mode -> memberAdminUser is owner member_admin, tenantAdminUser is tenant_admin)
	bulkUnitsRes := doReq(t, router, "POST", "/api/v1/core/units/bulk", "owner-tok", tid, "", map[string]any{
		"dryRun": false,
		"units": []map[string]any{
			{"block_tower": "A", "floor": "1", "unit_code": "A-101", "name": "Flat A-101", "unit_type": "flat", "occupancy_mode": "owner"},
			{"block_tower": "B", "floor": "2", "unit_code": "B-202", "name": "Flat B-202", "unit_type": "flat", "occupancy_mode": "tenant"},
		},
	})
	if bulkUnitsRes.Code != http.StatusOK {
		t.Fatalf("bulk create units failed (%d): %s", bulkUnitsRes.Code, bulkUnitsRes.Body.String())
	}
	var bulkOut core.BulkUnitsResponse
	_ = json.Unmarshal(bulkUnitsRes.Body.Bytes(), &bulkOut)
	if len(bulkOut.Units) != 2 {
		t.Fatalf("expected 2 units, got %d", len(bulkOut.Units))
	}
	unitOwnerID := bulkOut.Units[0].UnitID.String()
	unitTenantID := bulkOut.Units[1].UnitID.String()
	if bulkOut.Units[0].UnitCode != "A-101" {
		unitOwnerID = bulkOut.Units[1].UnitID.String()
		unitTenantID = bulkOut.Units[0].UnitID.String()
	}

	assignUnitMember := func(unitID string, u core.User, role string) {
		r := doReq(t, router, "PUT", "/api/v1/core/units/"+unitID+"/memberships", "owner-tok", tid, "", map[string]any{
			"user_id":        u.UserID,
			"user_name":      u.UserName,
			"role":           role,
			"can_approve":    true,
			"notify_enabled": true,
			"is_active":      true,
		})
		if r.Code != http.StatusOK {
			t.Fatalf("assign unit member %s failed (%d): %s", role, r.Code, r.Body.String())
		}
	}
	assignUnitMember(unitOwnerID, memberAdminUser, "member_admin")
	assignUnitMember(unitTenantID, memberAdminUser, "member_admin")
	assignUnitMember(unitTenantID, tenantAdminUser, "tenant_admin")

	// Setup Gate Site + Gate
	siteRes := doReq(t, router, "POST", "/api/v1/gate/sites", "owner-tok", tid, "", map[string]any{
		"name": "Matrix Gate Site", "code": "MGS",
	})
	if siteRes.Code != http.StatusCreated {
		t.Fatalf("create site failed (%d): %s", siteRes.Code, siteRes.Body.String())
	}
	var site gate.Site
	_ = json.Unmarshal(siteRes.Body.Bytes(), &site)

	gateRes := doReq(t, router, "POST", "/api/v1/gate/gates", "owner-tok", tid, "", map[string]any{
		"site_id": site.SiteID, "name": "North Gate", "code": "NG-1", "qr_mode": "both",
	})
	if gateRes.Code != http.StatusCreated {
		t.Fatalf("create gate failed (%d): %s", gateRes.Code, gateRes.Body.String())
	}
	var createdGate gate.Gate
	_ = json.Unmarshal(gateRes.Body.Bytes(), &createdGate)
	staticToken := createdGate.StaticQRToken

	// Setup POS Outlet + Category + MenuItem + Table + Order + KOT + Invoice so dashboard/RBAC routes have live entities
	outletRes := doReq(t, router, "POST", "/api/v1/pos/outlets", "owner-tok", tid, "", map[string]any{
		"name": "Matrix Bistro", "code": "MB1", "state_code": "27", "invoice_prefix": "MB",
	})
	if outletRes.Code != http.StatusCreated {
		t.Fatalf("create outlet failed (%d): %s", outletRes.Code, outletRes.Body.String())
	}
	var outlet pos.Outlet
	_ = json.Unmarshal(outletRes.Body.Bytes(), &outlet)

	catRes := doReq(t, router, "POST", "/api/v1/pos/categories", "owner-tok", tid, "", map[string]any{
		"outlet_id": outlet.OutletID, "name": "Mains", "sort_order": 1,
	})
	var cat pos.MenuCategory
	_ = json.Unmarshal(catRes.Body.Bytes(), &cat)

	itemRes := doReq(t, router, "POST", "/api/v1/pos/menu-items", "owner-tok", tid, "", map[string]any{
		"outlet_id": outlet.OutletID, "category_id": cat.CategoryID,
		"sku": "DISH-1", "name": "Dal Tadka", "price_paise": 24000, "tax_rate_bps": 500, "is_veg": true,
	})
	var item pos.MenuItem
	_ = json.Unmarshal(itemRes.Body.Bytes(), &item)

	tblRes := doReq(t, router, "POST", "/api/v1/pos/tables", "owner-tok", tid, "", map[string]any{
		"outlet_id": outlet.OutletID, "floor_section": "Main Hall", "table_code": "T1", "capacity": 4,
	})
	var tbl pos.Table
	_ = json.Unmarshal(tblRes.Body.Bytes(), &tbl)

	ordRes := doReq(t, router, "POST", "/api/v1/pos/orders", "cashier-tok", tid, uuid.NewString(), map[string]any{
		"outlet_id": outlet.OutletID, "order_type": "dine_in", "table_id": tbl.TableID,
		"items": []map[string]any{{"menu_item_id": item.ItemID, "quantity": 1}},
	})
	if ordRes.Code != http.StatusCreated {
		t.Fatalf("create order failed (%d): %s", ordRes.Code, ordRes.Body.String())
	}
	var ord pos.Order
	_ = json.Unmarshal(ordRes.Body.Bytes(), &ord)
	kotID := ord.KOTs[0].KOTID.String()

	// Helper to submit a public visitor pass via OTP + GPS so we test public zero-leak + occupant-only decide
	scanRes := doReq(t, router, "GET", "/api/v1/public/gate/scan?token="+staticToken, "", "", "", nil)
	if scanRes.Code != http.StatusOK {
		t.Fatalf("public scan failed (%d): %s", scanRes.Code, scanRes.Body.String())
	}
	if strings.Contains(scanRes.Body.String(), `"units"`) || strings.Contains(scanRes.Body.String(), "A-101") {
		t.Fatalf("public /gate/scan MUST NOT leak units before OTP + geofence verification: %s", scanRes.Body.String())
	}

	// Missing location on OTP request MUST be blocked with 403
	otpNoGPS := doReq(t, router, "POST", "/api/v1/public/gate/otp/request", "", "", "", map[string]any{
		"token": staticToken, "mobile": "+919820012345",
	})
	if otpNoGPS.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when GPS missing on OTP request, got %d: %s", otpNoGPS.Code, otpNoGPS.Body.String())
	}

	otpReq := doReq(t, router, "POST", "/api/v1/public/gate/otp/request", "", "", "", map[string]any{
		"token": staticToken, "mobile": "+919820012345",
		"latitude": lat, "longitude": lng, "accuracy_m": 12.0,
	})
	if otpReq.Code != http.StatusOK {
		t.Fatalf("otp request failed (%d): %s", otpReq.Code, otpReq.Body.String())
	}
	otpVerify := doReq(t, router, "POST", "/api/v1/public/gate/otp/verify", "", "", "", map[string]any{
		"token": staticToken, "mobile": "+919820012345", "otp": "121212",
		"latitude": lat, "longitude": lng, "accuracy_m": 12.0,
	})
	if otpVerify.Code != http.StatusOK {
		t.Fatalf("otp verify failed (%d): %s", otpVerify.Code, otpVerify.Body.String())
	}
	var verifiedResp gate.PublicOTPVerifyResponse
	_ = json.Unmarshal(otpVerify.Body.Bytes(), &verifiedResp)
	if verifiedResp.VisitorSessionToken == "" || len(verifiedResp.Units) != 2 {
		t.Fatalf("expected session token and 2 units after OTP verify, got %+v", verifiedResp)
	}

	createVisitorPass := func(unitID, visitorName string) string {
		r := doReq(t, router, "POST", "/api/v1/public/gate/requests", "", "", "", map[string]any{
			"token":                 staticToken,
			"visitor_session_token": verifiedResp.VisitorSessionToken,
			"unit_id":               unitID,
			"visitor_name":          visitorName,
			"visitor_mobile":        "+919820012345",
			"pass_type":             "visitor",
			"latitude":              lat,
			"longitude":             lng,
			"accuracy_m":            12.0,
		})
		if r.Code != http.StatusCreated {
			t.Fatalf("create visitor pass failed (%d): %s", r.Code, r.Body.String())
		}
		var resp gate.PublicGateRequestResponse
		_ = json.Unmarshal(r.Body.Bytes(), &resp)
		return resp.PassID.String()
	}

	// Create fresh pending passes for approve/reject checks
	ownerUnitPassForUnauthorized := createVisitorPass(unitOwnerID, "Visitor Owner Unit 1")
	ownerUnitPassForApprove := createVisitorPass(unitOwnerID, "Visitor Owner Unit 2")
	tenantUnitPass := createVisitorPass(unitTenantID, "Visitor Tenant Unit")

	roles := map[string]string{
		"unauthenticated": "",
		"super_admin":     "super-tok",
		"owner":           "owner-tok",
		"admin":           "admin-tok",
		"guard":           "guard-tok",
		"cashier":         "cashier-tok",
		"kitchen":         "kitchen-tok",
		"viewer":          "viewer-tok",
		"member_admin":    "member-admin-tok",
		"tenant_admin":    "tenant-admin-tok",
	}

	type matrixCase struct {
		name     string
		method   string
		path     string
		body     any
		withIdem bool
		expected map[string]int
	}

	cases := []matrixCase{
		{
			name:   "Core Dashboard (all authenticated tenant roles + super_admin allowed)",
			method: "GET",
			path:   "/api/v1/core/dashboard",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusOK,
				"admin":           http.StatusOK,
				"guard":           http.StatusOK,
				"cashier":         http.StatusOK,
				"kitchen":         http.StatusOK,
				"viewer":          http.StatusOK,
				"member_admin":    http.StatusOK,
				"tenant_admin":    http.StatusOK,
			},
		},
		{
			name:   "Decide Owner-Unit Pass (non-occupants incl. super_admin/owner/admin/tenant_admin blocked)",
			method: "POST",
			path:   "/api/v1/gate/passes/" + ownerUnitPassForUnauthorized + "/decide",
			body:   map[string]any{"decision": "approve"},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusForbidden,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Decide Owner-Unit Pass (active member_admin occupant allowed)",
			method: "POST",
			path:   "/api/v1/gate/passes/" + ownerUnitPassForApprove + "/decide",
			body:   map[string]any{"decision": "approve"},
			expected: map[string]int{
				"member_admin": http.StatusOK,
			},
		},
		{
			name:   "Decide Tenant-Unit Pass (owner member_admin blocked, tenant_admin allowed)",
			method: "POST",
			path:   "/api/v1/gate/passes/" + tenantUnitPass + "/decide",
			body:   map[string]any{"decision": "approve"},
			expected: map[string]int{
				"super_admin":  http.StatusForbidden,
				"owner":        http.StatusForbidden,
				"admin":        http.StatusForbidden,
				"member_admin": http.StatusForbidden,
				"tenant_admin": http.StatusOK,
			},
		},
		{
			name:   "Direct Gate Pass Listing (owner & society admin blocked; guard/occupants/super_admin allowed)",
			method: "GET",
			path:   "/api/v1/gate/passes",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusOK,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusOK,
				"member_admin":    http.StatusOK,
				"tenant_admin":    http.StatusOK,
			},
		},
		{
			name:   "Direct Gate Events Listing (owner & society admin blocked)",
			method: "GET",
			path:   "/api/v1/gate/events",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusOK,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusOK,
				"member_admin":    http.StatusOK,
				"tenant_admin":    http.StatusOK,
			},
		},
		{
			name:   "Guard Shift Summary (only guard and super_admin allowed)",
			method: "GET",
			path:   "/api/v1/gate/sites/" + site.SiteID.String() + "/summary",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusOK,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Submit Visitor Export Request (owner/admin/super_admin allowed)",
			method: "POST",
			path:   "/api/v1/gate/export-requests",
			body: map[string]any{
				"from_date": time.Now().UTC().Format("2006-01-02"),
				"to_date":   time.Now().UTC().Format("2006-01-02"),
				"reason":    "Annual society statutory audit",
			},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusCreated,
				"owner":           http.StatusCreated,
				"admin":           http.StatusCreated,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Platform Super Admin Tenants (/v1/admin/tenants)",
			method: "GET",
			path:   "/v1/admin/tenants",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Platform Super Admin Gate Export Requests (/v1/admin/gate-export-requests)",
			method: "GET",
			path:   "/v1/admin/gate-export-requests",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusForbidden,
				"admin":           http.StatusForbidden,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Update Tenant Settings (guard/cashier/kitchen/viewer blocked)",
			method: "PATCH",
			path:   "/api/v1/core/tenants/current",
			body:   map[string]any{"name": "RBAC Matrix CHS & Bistro"},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusOK,
				"admin":           http.StatusOK,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:   "Bulk Units Import JSON (guard/cashier/kitchen/viewer blocked)",
			method: "POST",
			path:   "/api/v1/core/units/bulk",
			body:   map[string]any{"dryRun": true, "units": []map[string]any{{"block_tower": "A", "floor": "1", "unit_code": "A-101", "name": "Flat A-101"}}},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusOK,
				"admin":           http.StatusOK,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
				"member_admin":    http.StatusForbidden,
				"tenant_admin":    http.StatusForbidden,
			},
		},
		{
			name:     "Create POS Order (cashier/owner/admin/super_admin allowed; guard/kitchen/viewer blocked)",
			method:   "POST",
			path:     "/api/v1/pos/orders",
			withIdem: true,
			body: map[string]any{
				"outlet_id":  outlet.OutletID,
				"order_type": "takeaway",
				"items":      []map[string]any{{"menu_item_id": item.ItemID, "quantity": 1}},
			},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusCreated,
				"owner":           http.StatusCreated,
				"admin":           http.StatusCreated,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusCreated,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusForbidden,
			},
		},
		{
			name:   "Update POS KOT Status (kitchen/cashier/owner/admin allowed; guard/viewer blocked)",
			method: "PATCH",
			path:   "/api/v1/pos/kots/" + kotID + "/status",
			body:   map[string]any{"status": "preparing"},
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusOK,
				"admin":           http.StatusOK,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusOK,
				"kitchen":         http.StatusOK,
				"viewer":          http.StatusForbidden,
			},
		},
		{
			name:   "Download GSTR-1 Export (owner/admin/viewer allowed; guard/cashier/kitchen blocked)",
			method: "GET",
			path:   "/api/v1/pos/outlets/" + outlet.OutletID.String() + "/gstr1-export",
			expected: map[string]int{
				"unauthenticated": http.StatusUnauthorized,
				"super_admin":     http.StatusOK,
				"owner":           http.StatusOK,
				"admin":           http.StatusOK,
				"guard":           http.StatusForbidden,
				"cashier":         http.StatusForbidden,
				"kitchen":         http.StatusForbidden,
				"viewer":          http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			for roleName, wantCode := range tc.expected {
				tok, exists := roles[roleName]
				if !exists {
					t.Fatalf("unknown role %s in matrix", roleName)
				}
				idem := ""
				if tc.withIdem {
					idem = uuid.NewString()
				}
				tenantHeader := tid
				if roleName == "unauthenticated" {
					tenantHeader = ""
				}
				resp := doReq(t, router, tc.method, tc.path, tok, tenantHeader, idem, tc.body)
				if resp.Code != wantCode {
					t.Errorf("role=%s %s %s: expected status %d, got %d (body=%s)", roleName, tc.method, tc.path, wantCode, resp.Code, resp.Body.String())
				}

				if tc.path == "/api/v1/core/dashboard" && resp.Code == http.StatusOK {
					var dash core.WorkspaceDashboardResponse
					if err := json.Unmarshal(resp.Body.Bytes(), &dash); err != nil {
						t.Fatalf("decode dashboard response: %v", err)
					}
					if dash.Core.TotalUnits != 2 || dash.Core.OwnerUnits != 1 || dash.Core.TenantUnits != 1 {
						t.Fatalf("unexpected core dashboard unit counts: %+v", dash.Core)
					}
					if dash.Gate == nil || dash.Gate.PendingApprovalsCount < 1 {
						t.Fatalf("expected non-nil gate dashboard counts with pending pass, got %+v", dash.Gate)
					}
					if dash.POS == nil || dash.POS.TotalTablesCount != 1 || dash.POS.OccupiedTablesCount != 1 || dash.POS.ActiveKotsCount < 1 {
						t.Fatalf("unexpected pos dashboard counts: %+v", dash.POS)
					}
					raw := resp.Body.String()
					if strings.Contains(raw, "Visitor Owner Unit") || strings.Contains(raw, "+919820012345") {
						t.Fatalf("dashboard leaked visitor PII: %s", raw)
					}
				}
			}
		})
	}

	// Verify module scoping: a tenant with only "core" (no "gate" or "pos" enabled) omits gate & pos sections from /api/v1/core/dashboard
	coreOnlyRes := doReq(t, router, "POST", "/api/v1/core/tenants", "owner-tok", "", "", map[string]any{
		"name": "Core Only Org", "state_code": "27", "modules": []string{},
	})
	if coreOnlyRes.Code != http.StatusCreated {
		t.Fatalf("create core-only tenant failed (%d): %s", coreOnlyRes.Code, coreOnlyRes.Body.String())
	}
	var coreOnlyTenant core.Tenant
	_ = json.Unmarshal(coreOnlyRes.Body.Bytes(), &coreOnlyTenant)
	dashCoreOnly := doReq(t, router, "GET", "/api/v1/core/dashboard", "owner-tok", coreOnlyTenant.TenantID.String(), "", nil)
	if dashCoreOnly.Code != http.StatusOK {
		t.Fatalf("dashboard on core-only tenant failed (%d): %s", dashCoreOnly.Code, dashCoreOnly.Body.String())
	}
	var dashOnly core.WorkspaceDashboardResponse
	_ = json.Unmarshal(dashCoreOnly.Body.Bytes(), &dashOnly)
	if dashOnly.Gate != nil || dashOnly.POS != nil {
		t.Fatalf("expected nil gate & pos sections when modules are disabled, got gate=%+v pos=%+v", dashOnly.Gate, dashOnly.POS)
	}
}
