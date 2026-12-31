//go:build integration

package integration_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/xuri/excelize/v2"

	"projectx/backend/internal/config"
	"projectx/backend/internal/core"
	"projectx/backend/internal/db"
	"projectx/backend/internal/db/sqlc"
	"projectx/backend/internal/httpx"
	"projectx/backend/internal/middleware"
	"projectx/backend/internal/modules/gate"
	"projectx/backend/internal/modules/pos"
)

func openPoolStore(t *testing.T) *db.Store {
	t.Helper()
	_, _ = config.Load()
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" || strings.Contains(dsn, "<db-password>") {
		t.Skip("DATABASE_URL not configured for live Postgres integration tests")
	}
	store, err := db.NewStore(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect test store: %v", err)
	}
	t.Cleanup(store.Close)
	return store
}

// openRolledBackTxStore runs an entire test inside a single Postgres transaction
// backed by savepoints, rolling back everything at test end so zero itest-* rows remain.
func openRolledBackTxStore(t *testing.T) (*db.Store, pgx.Tx) {
	t.Helper()
	poolStore := openPoolStore(t)
	ctx := context.Background()
	tx, err := poolStore.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin outer test tx: %v", err)
	}
	t.Cleanup(func() {
		_ = tx.Rollback(context.Background())
	})
	return db.NewStoreFromTx(tx), tx
}

func seedTestUser(t *testing.T, store *db.Store, tx pgx.Tx, label string) core.User {
	t.Helper()
	ctx := context.Background()
	authID := uuid.New()
	email := fmt.Sprintf("itest-%s-%s@projectx.local", label, authID.String()[:8])

	exec := func(query string, args ...any) error {
		if tx != nil {
			_, err := tx.Exec(ctx, query, args...)
			return err
		}
		_, err := store.Pool.Exec(ctx, query, args...)
		return err
	}

	if err := exec(
		`INSERT INTO auth.users (id, email, aud, role) VALUES ($1, $2, 'authenticated', 'authenticated')`,
		authID, email,
	); err != nil {
		t.Fatalf("insert auth.users: %v", err)
	}

	coreSvc := core.NewService(core.NewPostgresRepository(store))
	p, err := coreSvc.ResolveOrProvisionUser(ctx, middleware.AuthClaims{
		AuthUserID: authID,
		Email:      email,
		Name:       "Test " + label,
		Verified:   true,
	})
	if err != nil {
		t.Fatalf("provision core.user: %v", err)
	}

	if tx == nil {
		t.Cleanup(func() {
			_, _ = store.Pool.Exec(context.Background(), `DELETE FROM core.users WHERE user_id = $1`, p.UserID)
			_, _ = store.Pool.Exec(context.Background(), `DELETE FROM auth.users WHERE id = $1`, authID)
		})
	}

	u, err := coreSvc.GetMe(ctx, p.UserID)
	if err != nil {
		t.Fatalf("get provisioned user: %v", err)
	}
	return u
}

func seedTestTenant(t *testing.T, store *db.Store, tx pgx.Tx, ownerID uuid.UUID, modules ...string) core.Tenant {
	t.Helper()
	ctx := context.Background()
	coreSvc := core.NewService(core.NewPostgresRepository(store))
	slug := "itest-" + strings.ToLower(uuid.NewString()[:8])
	tenant, err := coreSvc.CreateTenant(ctx, ownerID, core.CreateTenantRequest{
		Slug:      slug,
		Name:      "Tenant " + slug,
		StateCode: strPtr("27"),
		Modules:   modules,
	})
	if err != nil {
		t.Fatalf("create test tenant: %v", err)
	}
	if tx == nil {
		t.Cleanup(func() {
			_, _ = store.Pool.Exec(context.Background(), `DELETE FROM core.tenants WHERE tenant_id = $1`, tenant.TenantID)
		})
	}
	return tenant
}

func strPtr(s string) *string { return &s }

func TestRLSTenantIsolationAndSuperAdminBypass(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()
	owner := seedTestUser(t, store, tx, "rls")
	tenantA := seedTestTenant(t, store, tx, owner.UserID, "gate", "pos")
	tenantB := seedTestTenant(t, store, tx, owner.UserID, "gate", "pos")

	gateRepo := gate.NewPostgresRepository(store)
	siteA, err := gateRepo.CreateSite(ctx, tenantA.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "Site A", Code: "SA"})
	if err != nil {
		t.Fatalf("create site A: %v", err)
	}
	siteB, err := gateRepo.CreateSite(ctx, tenantB.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "Site B", Code: "SB"})
	if err != nil {
		t.Fatalf("create site B: %v", err)
	}

	posRepo := pos.NewPostgresRepository(store)
	outletB, err := posRepo.CreateOutlet(ctx, tenantB.TenantID, owner.UserID, pos.CreateOutletRequest{Name: "Outlet B", Code: "OB"})
	if err != nil {
		t.Fatalf("create outlet B: %v", err)
	}

	// Probe RLS inside a savepoint as non-bypass role 'authenticated'
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("begin savepoint: %v", err)
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA core, gate, pos TO authenticated`,
		`GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA core, gate, pos TO authenticated`,
	} {
		if _, err := sp.Exec(ctx, stmt); err != nil {
			t.Fatalf("grant authenticated (%s): %v", stmt, err)
		}
	}
	if _, err := sp.Exec(ctx,
		`SELECT set_config('app.current_tenant_id', $1, true), set_config('app.current_user_id', $2, true)`,
		tenantA.TenantID.String(), owner.UserID.String(),
	); err != nil {
		t.Fatalf("set rls tenant context: %v", err)
	}
	if _, err := sp.Exec(ctx, `SET LOCAL ROLE authenticated`); err != nil {
		t.Fatalf("set local role: %v", err)
	}

	var countA, countB int
	if err := sp.QueryRow(ctx, `SELECT count(*) FROM gate.sites WHERE site_id = $1`, siteA.SiteID).Scan(&countA); err != nil {
		t.Fatalf("query site A: %v", err)
	}
	if err := sp.QueryRow(ctx, `SELECT count(*) FROM gate.sites WHERE site_id = $1`, siteB.SiteID).Scan(&countB); err != nil {
		t.Fatalf("query site B: %v", err)
	}
	if countA != 1 || countB != 0 {
		t.Fatalf("expected RLS to expose siteA (1) and hide siteB (0), got A=%d B=%d", countA, countB)
	}

	var outletCount int
	if err := sp.QueryRow(ctx, `SELECT count(*) FROM pos.outlets WHERE outlet_id = $1`, outletB.OutletID).Scan(&outletCount); err != nil {
		t.Fatalf("query outlet B: %v", err)
	}
	if outletCount != 0 {
		t.Fatalf("expected RLS to hide tenant B pos.outlets, got %d", outletCount)
	}

	_, err = sp.Exec(ctx, `INSERT INTO pos.outlets (tenant_id, name, code) VALUES ($1, 'Rogue', 'ROG')`, tenantB.TenantID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("expected RLS 42501 violation on cross-tenant insert, got %v", err)
	}
	_ = sp.Rollback(ctx)

	// Verify an active seeded super admin passes core.is_super_admin() across tenants
	var superUserID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT user_id FROM core.platform_admins WHERE is_active = true LIMIT 1`).Scan(&superUserID); err != nil {
		t.Fatalf("expected at least one active seeded super admin: %v", err)
	}
	sp2, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("begin savepoint 2: %v", err)
	}
	for _, stmt := range []string{
		`GRANT USAGE ON SCHEMA core, gate, pos TO authenticated`,
		`GRANT SELECT ON ALL TABLES IN SCHEMA core, gate, pos TO authenticated`,
	} {
		if _, err := sp2.Exec(ctx, stmt); err != nil {
			t.Fatalf("grant authenticated 2: %v", err)
		}
	}
	if _, err := sp2.Exec(ctx,
		`SELECT set_config('app.current_tenant_id', $1, true), set_config('app.current_user_id', $2, true)`,
		tenantA.TenantID.String(), superUserID.String(),
	); err != nil {
		t.Fatalf("set super admin context: %v", err)
	}
	if _, err := sp2.Exec(ctx, `SET LOCAL ROLE authenticated`); err != nil {
		t.Fatalf("set local role 2: %v", err)
	}
	var superVisibleB int
	if err := sp2.QueryRow(ctx, `SELECT count(*) FROM pos.outlets WHERE outlet_id = $1`, outletB.OutletID).Scan(&superVisibleB); err != nil {
		t.Fatalf("query outlet B as super admin: %v", err)
	}
	if superVisibleB != 1 {
		t.Fatalf("expected core.is_super_admin() RLS policy to allow cross-tenant read, got %d", superVisibleB)
	}
	_ = sp2.Rollback(ctx)
}

func TestConcurrentNextInvoiceSeq(t *testing.T) {
	store := openPoolStore(t)
	ctx := context.Background()
	owner := seedTestUser(t, store, nil, "seq")
	tenant := seedTestTenant(t, store, nil, owner.UserID, "pos")

	const workers = 10
	seqs := make([]int64, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			errs[idx] = store.WithTenantTx(ctx, tenant.TenantID, owner.UserID, func(q *sqlc.Queries, _ pgx.Tx) error {
				seq, err := q.NextInvoiceSeq(ctx, sqlc.NextInvoiceSeqParams{
					PTenantID: tenant.TenantID,
					PFyCode:   "2026-27",
				})
				if err != nil {
					return err
				}
				seqs[idx] = seq
				return nil
			})
		}(i)
	}
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("worker %d failed: %v", i, err)
		}
	}

	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	for i := 0; i < workers; i++ {
		if seqs[i] != int64(i+1) {
			t.Fatalf("expected gap-free sequence 1..%d, got %v", workers, seqs)
		}
	}
}

func TestFinalizedInvoiceImmutabilityTrigger(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()
	owner := seedTestUser(t, store, tx, "immut")
	tenant := seedTestTenant(t, store, tx, owner.UserID, "pos")

	coreSvc := core.NewService(core.NewPostgresRepository(store))
	posSvc := pos.NewService(pos.NewPostgresRepository(store), coreSvc)

	outlet, err := posSvc.CreateOutlet(ctx, tenant.TenantID, owner.UserID, pos.CreateOutletRequest{
		Name: "Bistro", Code: "BST", StateCode: "27", InvoicePrefix: "BST",
	})
	if err != nil {
		t.Fatalf("create outlet: %v", err)
	}
	item, err := posSvc.CreateMenuItem(ctx, tenant.TenantID, owner.UserID, pos.CreateMenuItemRequest{
		OutletID: outlet.OutletID, SKU: "TEA-1", Name: "Masala Chai", PricePaise: 10000, TaxRateBps: 500,
	})
	if err != nil {
		t.Fatalf("create menu item: %v", err)
	}
	inv, err := posSvc.CreateInvoice(ctx, tenant.TenantID, owner.UserID, pos.CreateInvoiceRequest{
		OutletID:     outlet.OutletID,
		CustomerName: "Walk-in",
		Items:        []pos.OrderItemInput{{MenuItemID: item.ItemID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create finalized invoice: %v", err)
	}

	for _, stmt := range []string{
		`UPDATE pos.invoices SET total_paise = 1 WHERE invoice_id = $1`,
		`DELETE FROM pos.invoices WHERE invoice_id = $1`,
		`UPDATE pos.invoice_items SET unit_price_paise = 1 WHERE invoice_id = $1`,
	} {
		sp, err := tx.Begin(ctx)
		if err != nil {
			t.Fatalf("begin savepoint: %v", err)
		}
		_, err = sp.Exec(ctx, stmt, inv.InvoiceID)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "P0001" {
			_ = sp.Rollback(ctx)
			t.Fatalf("expected P0001 immutability trigger on %q, got %v", stmt, err)
		}
		_ = sp.Rollback(ctx)
	}
}

func TestGuestToUserUpgradeAndHistoricalSnapshots(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()
	owner := seedTestUser(t, store, tx, "snap")
	tenant := seedTestTenant(t, store, tx, owner.UserID, "gate", "pos")

	coreSvc := core.NewService(core.NewPostgresRepository(store))
	gateSvc := gate.NewService(gate.NewPostgresRepository(store), coreSvc)
	posSvc := pos.NewService(pos.NewPostgresRepository(store), coreSvc)

	guestMobile := "+9198" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return '5'
	}, uuid.NewString()[:8])

	site, err := gateSvc.CreateSite(ctx, tenant.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "Campus", Code: "CMP"})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	pass, err := gateSvc.CreatePass(ctx, tenant.TenantID, owner.UserID, "owner", gate.CreatePassRequest{
		SiteID:        site.SiteID,
		VisitorName:   "Original Guest Name",
		VisitorMobile: &guestMobile,
		PreApprove:    true,
	})
	if err != nil {
		t.Fatalf("create pass: %v", err)
	}

	outlet, err := posSvc.CreateOutlet(ctx, tenant.TenantID, owner.UserID, pos.CreateOutletRequest{
		Name: "Deli", Code: "DELI", StateCode: "27", InvoicePrefix: "DL",
	})
	if err != nil {
		t.Fatalf("create outlet: %v", err)
	}
	item, err := posSvc.CreateMenuItem(ctx, tenant.TenantID, owner.UserID, pos.CreateMenuItemRequest{
		OutletID: outlet.OutletID, SKU: "COF-1", Name: "Coffee", PricePaise: 15000, TaxRateBps: 500,
	})
	if err != nil {
		t.Fatalf("create menu item: %v", err)
	}
	inv, err := posSvc.CreateInvoice(ctx, tenant.TenantID, owner.UserID, pos.CreateInvoiceRequest{
		OutletID:       outlet.OutletID,
		CustomerName:   "Original Guest Name",
		CustomerMobile: &guestMobile,
		Items:          []pos.OrderItemInput{{MenuItemID: item.ItemID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("create invoice: %v", err)
	}

	guestAuthID := uuid.New()
	if _, err := tx.Exec(ctx,
		`INSERT INTO auth.users (id, phone, aud, role) VALUES ($1, $2, 'authenticated', 'authenticated')`,
		guestAuthID, guestMobile,
	); err != nil {
		t.Fatalf("insert guest auth.users: %v", err)
	}

	principal, err := coreSvc.ResolveOrProvisionUser(ctx, middleware.AuthClaims{
		AuthUserID: guestAuthID,
		Phone:      guestMobile,
		Name:       "Original Guest Name",
		Verified:   true,
	})
	if err != nil {
		t.Fatalf("upgrade guest user: %v", err)
	}
	if principal.UserID != pass.VisitorUserID || principal.AuthUserID == nil || !principal.IsVerified || !principal.IsActive {
		t.Fatalf("expected upgraded single core.users row %s, got %+v", pass.VisitorUserID, principal)
	}
	upgradedUser, err := coreSvc.GetMe(ctx, principal.UserID)
	if err != nil {
		t.Fatalf("reload upgraded user: %v", err)
	}
	if upgradedUser.AccountType != "registered" || !upgradedUser.IsVerified {
		t.Fatalf("expected accountType=registered and isVerified=true, got %+v", upgradedUser)
	}

	newMobile := "+9197" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return '7'
	}, uuid.NewString()[:8])
	if _, err := coreSvc.UpdateProfile(ctx, principal.UserID, core.UpdateProfileRequest{
		UserName:   "Renamed Registered User",
		UserMobile: &newMobile,
	}); err != nil {
		t.Fatalf("update profile: %v", err)
	}

	storedPass, err := gateSvc.GetPass(ctx, tenant.TenantID, owner.UserID, "guard", false, pass.PassID)
	if err != nil {
		t.Fatalf("reload pass: %v", err)
	}
	if storedPass.VisitorName != "Original Guest Name" || storedPass.VisitorMobile == nil || *storedPass.VisitorMobile != guestMobile {
		t.Fatalf("gate pass snapshot mutated: %+v", storedPass)
	}

	storedInv, err := posSvc.GetInvoice(ctx, tenant.TenantID, inv.InvoiceID)
	if err != nil {
		t.Fatalf("reload invoice: %v", err)
	}
	if storedInv.CustomerName != "Original Guest Name" || storedInv.CustomerMobile == nil || *storedInv.CustomerMobile != guestMobile {
		t.Fatalf("pos invoice snapshot mutated: %+v", storedInv)
	}
}

func TestCoreUnitsAndGateV2PostgresIntegration(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()

	owner := seedTestUser(t, store, tx, "uowner")
	memberAdmin := seedTestUser(t, store, tx, "madmin")
	memberUser := seedTestUser(t, store, tx, "member")
	tenantAdmin := seedTestUser(t, store, tx, "tadmin")
	tenantUser := seedTestUser(t, store, tx, "tenant")
	tenant := seedTestTenant(t, store, tx, owner.UserID, "gate")

	coreRepo := core.NewPostgresRepository(store)
	coreSvc := core.NewService(coreRepo)
	sseHub := core.NewSSEHub()
	gateSvc := gate.NewService(gate.NewPostgresRepository(store), coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)
	gateSvc.SetNotifier(sseHub, sseHub)

	now := time.Now().UTC()
	gateSvc.SetNowFunc(func() time.Time { return now })

	// 1. Bulk unit creation via JSON + .xlsx import
	bulkRes, err := coreSvc.BulkUpsertUnits(ctx, tenant.TenantID, owner.UserID, "owner", false, core.BulkUnitsRequest{
		DryRun: false,
		Units: []core.BulkUnitItem{
			{BlockTower: "A", Floor: "10", UnitCode: "A-1001", Name: "Flat A-1001", UnitType: "flat", OccupancyMode: "owner"},
			{BlockTower: "A", Floor: "2", UnitCode: "A-201", Name: "Flat A-201", UnitType: "flat", OccupancyMode: "owner"},
			{BlockTower: "A", Floor: "4", UnitCode: "A-401", Name: "Flat A-401", UnitType: "flat", OccupancyMode: "owner"},
			{BlockTower: "A", Floor: "4", UnitCode: "A-402", Name: "Flat A-402", UnitType: "flat", OccupancyMode: "owner"},
		},
	})
	if err != nil || bulkRes.Upserted != 4 {
		t.Fatalf("bulk upsert units: upserted=%d err=%v", bulkRes.Upserted, err)
	}

	xf := excelize.NewFile()
	defer func() { _ = xf.Close() }()
	sheet := xf.GetSheetName(0)
	for i, h := range []string{"block_tower", "floor", "unit_code", "name", "unit_type", "occupancy_mode"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = xf.SetCellValue(sheet, cell, h)
	}
	for i, v := range []string{"B", "2", "B-201", "Flat B-201", "flat", "owner"} {
		cell, _ := excelize.CoordinatesToCellName(i+1, 2)
		_ = xf.SetCellValue(sheet, cell, v)
	}
	var xbuf bytes.Buffer
	if err := xf.Write(&xbuf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	impRes, err := coreSvc.ImportUnitsFromReader(ctx, tenant.TenantID, owner.UserID, "owner", false, "units.xlsx", bytes.NewReader(xbuf.Bytes()), false)
	if err != nil || impRes.Upserted != 1 {
		t.Fatalf("xlsx import failed: %+v err=%v", impRes, err)
	}

	var unitA401, unitA402 core.Unit
	for _, u := range bulkRes.Units {
		if u.UnitCode == "A-401" {
			unitA401 = u
		} else if u.UnitCode == "A-402" {
			unitA402 = u
		}
	}

	// 2. Role delegation & Rental Routing (occupancy_mode = 'tenant' notifies ONLY tenant_admin/tenant)
	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, owner.UserID, "owner", false, unitA402.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &memberAdmin.UserID, Role: "member_admin",
	}); err != nil {
		t.Fatalf("assign member_admin: %v", err)
	}
	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, unitA402.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &memberUser.UserID, Role: "member",
	}); err != nil {
		t.Fatalf("member_admin assign member: %v", err)
	}
	if _, err := coreSvc.UpdateUnit(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, unitA402.UnitID, core.UpdateUnitRequest{
		OccupancyMode: "tenant",
	}); err != nil {
		t.Fatalf("member_admin switch occupancy_mode: %v", err)
	}
	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, unitA402.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &tenantAdmin.UserID, Role: "tenant_admin",
	}); err != nil {
		t.Fatalf("member_admin assign tenant_admin: %v", err)
	}
	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, tenantAdmin.UserID, "host", false, unitA402.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &tenantUser.UserID, Role: "tenant",
	}); err != nil {
		t.Fatalf("tenant_admin assign tenant: %v", err)
	}

	recips, err := coreSvc.ResolveUnitApprovalRecipients(ctx, tenant.TenantID, unitA402.UnitID)
	if err != nil || len(recips) != 2 {
		t.Fatalf("expected 2 tenant recipients, got %+v err=%v", recips, err)
	}
	for _, r := range recips {
		if r.UserID == memberAdmin.UserID || r.UserID == memberUser.UserID {
			t.Fatalf("owner/member should NOT be notified in tenant occupancy_mode: %+v", r)
		}
	}

	// Verify natural numeric floor sorting (2, 4, 10) and member summaries on ListUnits
	towerA := "A"
	listedA, err := coreSvc.ListUnits(ctx, tenant.TenantID, &towerA, nil, nil, nil, 50, 0)
	if err != nil || len(listedA) != 4 {
		t.Fatalf("list tower A units: len=%d err=%v", len(listedA), err)
	}
	if listedA[0].Floor != "2" || listedA[1].Floor != "4" || listedA[3].Floor != "10" {
		t.Fatalf("expected numeric floor order [2, 4, 4, 10], got [%s, %s, %s, %s]", listedA[0].Floor, listedA[1].Floor, listedA[2].Floor, listedA[3].Floor)
	}
	for _, u := range listedA {
		if u.UnitID == unitA402.UnitID {
			if u.MemberCount != 4 || u.ActiveOccupantCount != 2 || u.PrimaryContactName == nil || *u.PrimaryContactName != tenantAdmin.UserName {
				t.Fatalf("unexpected member summary on A-402: %+v", u)
			}
		}
	}

	// 3. Site + Dual QR Gate + 60s grace window + expired rejection
	site, err := gateSvc.CreateSite(ctx, tenant.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "North Block", Code: "NB"})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	g, err := gateSvc.CreateGate(ctx, tenant.TenantID, owner.UserID, gate.CreateGateRequest{
		SiteID: site.SiteID, Name: "Main Gate", Code: "MG1", QRMode: "both", StaticRequiresPIN: true,
	})
	if err != nil {
		t.Fatalf("create gate: %v", err)
	}
	qr, err := gateSvc.GenerateGateQRToken(ctx, tenant.TenantID, g.GateID)
	if err != nil {
		t.Fatalf("generate qr token: %v", err)
	}
	scanMeta, err := gateSvc.PublicScanGate(ctx, qr.DynamicToken)
	if err != nil {
		t.Fatalf("scan current dynamic token: %v", err)
	}
	if !scanMeta.GeofenceRequired || scanMeta.GeofenceRadiusM <= 0 {
		t.Fatalf("expected geofence_required=true and positive radius, got %+v", scanMeta)
	}
	now = now.Add(60 * time.Second)
	if _, err := gateSvc.PublicScanGate(ctx, qr.DynamicToken); err != nil {
		t.Fatalf("expected dynamic token valid in 60s grace window: %v", err)
	}
	now = now.Add(70 * time.Second)
	if _, err := gateSvc.PublicScanGate(ctx, qr.DynamicToken); err == nil {
		t.Fatalf("expected expired dynamic token to be rejected")
	}

	// 4. Visitor QR request -> 60s timeout -> timed_out -> manual resident approval after phone call
	qr, err = gateSvc.GenerateGateQRToken(ctx, tenant.TenantID, g.GateID)
	if err != nil {
		t.Fatalf("refresh qr token: %v", err)
	}
	guestMob := "+9198" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return '4'
	}, uuid.NewString()[:8])

	gateLat, gateLng, gateAcc := 19.0822, 72.8417, 10.0
	otpVer, err := gateSvc.VerifyGateOTP(ctx, "127.0.0.1", gate.PublicOTPVerifyInput{
		Token: qr.StaticQRToken, Mobile: guestMob, OTP: "121212",
		Latitude: &gateLat, Longitude: &gateLng, AccuracyM: &gateAcc,
	})
	if err != nil {
		t.Fatalf("verify gate otp: %v", err)
	}

	pubReq, err := gateSvc.SubmitPublicGateRequest(ctx, "127.0.0.1", gate.PublicGateRequestInput{
		Token:               qr.StaticQRToken,
		VisitorSessionToken: otpVer.VisitorSessionToken,
		GatePIN:             qr.RotatingPIN,
		UnitID:              unitA402.UnitID,
		VisitorName:         "Gate Visitor",
		VisitorMobile:       guestMob,
		PassType:            "visitor",
		Latitude:            &gateLat,
		Longitude:           &gateLng,
		AccuracyM:           &gateAcc,
	})
	if err != nil {
		t.Fatalf("submit public gate request: %v", err)
	}
	guestRow, err := coreSvc.LookupUser(ctx, guestMob, "")
	if err != nil || guestRow.IsVerified || guestRow.AccountType != "guest" {
		t.Fatalf("guest must remain unverified Guest, got %+v err=%v", guestRow, err)
	}

	// Verify owner is excluded from tenant visitor queue in ListMyUnitPasses
	ownerPasses, err := gateSvc.ListMyUnitPasses(ctx, tenant.TenantID, memberAdmin.UserID, nil, nil, 50, 0)
	if err != nil {
		t.Fatalf("list owner passes: %v", err)
	}
	for _, op := range ownerPasses {
		if op.PassID == pubReq.PassID {
			t.Fatalf("owner memberAdmin should NOT see tenant-mode unit visitor request in ListMyUnitPasses")
		}
	}

	// Timeout after 65s
	now = now.Add(65 * time.Second)
	st, err := gateSvc.GetPublicRequestStatus(ctx, pubReq.PassID, pubReq.PollToken)
	if err != nil || st.Status != "timed_out" || st.FallbackAction != "call_member_for_manual_allow" {
		t.Fatalf("expected timed_out fallback, got %+v err=%v", st, err)
	}

	// Manual resident approval after timeout still succeeds, and second resident gets 409
	decided, err := gateSvc.DecidePass(ctx, tenant.TenantID, tenantAdmin.UserID, "host", false, pubReq.PassID, gate.DecidePassRequest{
		Decision: "approve", Notes: strPtr("Manual phone confirm"),
	})
	if err != nil || decided.Status != "approved" {
		t.Fatalf("manual approval after timeout failed: %+v err=%v", decided, err)
	}
	_, err = gateSvc.DecidePass(ctx, tenant.TenantID, tenantUser.UserID, "host", false, pubReq.PassID, gate.DecidePassRequest{
		Decision: "reject",
	})
	var domErr *httpx.DomainError
	if !errors.As(err, &domErr) || domErr.Status != 409 {
		t.Fatalf("expected 409 Conflict on second decide, got %v", err)
	}

	// 5. 6-digit single-use pre-approved code consumption
	prePass, err := gateSvc.CreatePreApprovedPass(ctx, tenant.TenantID, tenantUser.UserID, "host", false, gate.PreApprovePassRequest{
		SiteID: site.SiteID, UnitID: &unitA402.UnitID, VisitorName: "Cab Driver", PassType: "cab", TTLMinutes: 60,
	})
	if err != nil || len(prePass.PassCode) != 6 {
		t.Fatalf("preapprove failed: %+v err=%v", prePass, err)
	}
	qr, _ = gateSvc.GenerateGateQRToken(ctx, tenant.TenantID, g.GateID)
	if _, _, err := gateSvc.RedeemCodePublic(ctx, "127.0.0.2", gate.PublicRedeemCodeRequest{
		Token: qr.DynamicToken, Code: prePass.PassCode,
	}); err != nil {
		t.Fatalf("redeem 6-digit code failed: %v", err)
	}
	if _, _, err := gateSvc.RedeemCodePublic(ctx, "127.0.0.2", gate.PublicRedeemCodeRequest{
		Token: qr.DynamicToken, Code: prePass.PassCode,
	}); err == nil {
		t.Fatalf("expected single-use 6-digit code to fail on second use")
	}

	// 6. Frequent staff multi-unit pass check-in
	staffMob := "+9197" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return '3'
	}, uuid.NewString()[:8])
	staffPass, links, err := gateSvc.CreateFrequentStaffPass(ctx, tenant.TenantID, owner.UserID, "owner", false, gate.FrequentStaffRequest{
		SiteID:        site.SiteID,
		UnitIDs:       []uuid.UUID{unitA401.UnitID, unitA402.UnitID},
		VisitorName:   "Maid Lakshmi",
		VisitorMobile: &staffMob,
		PassType:      "staff",
		Schedule:      json.RawMessage(`{"days":[0,1,2,3,4,5,6],"start":"00:00","end":"23:59"}`),
	})
	if err != nil || len(links) != 2 {
		t.Fatalf("create frequent staff pass: links=%d err=%v", len(links), err)
	}
	for i := 0; i < 2; i++ {
		if _, _, err := gateSvc.VerifyCodeGuard(ctx, tenant.TenantID, owner.UserID, "127.0.0.1", gate.VerifyCodeRequest{
			SiteID: site.SiteID, GateID: &g.GateID, Code: staffPass.PassCode,
		}); err != nil {
			t.Fatalf("frequent staff check-in #%d failed: %v", i+1, err)
		}
	}

	// 7. Strict Approval Isolation, Visitor Log Export Request, Geofence & Midnight Auto-Checkout
	gateSvc.SetAuditLogger(coreSvc)
	superUser := seedTestUser(t, store, tx, "gate-super")
	if _, err := tx.Exec(ctx, `INSERT INTO core.platform_admins (user_id, is_active) VALUES ($1, true)`, superUser.UserID); err != nil {
		t.Fatalf("seed platform admin: %v", err)
	}
	lat, lng := 19.0822, 72.8417
	rad := 200
	if _, err := gateSvc.UpdateSite(ctx, tenant.TenantID, owner.UserID, site.SiteID, gate.UpdateSiteRequest{
		Latitude: &lat, Longitude: &lng, GeofenceRadiusM: &rad,
	}); err != nil {
		t.Fatalf("update site geofence: %v", err)
	}

	// Society Owner gets 403 on direct visitor pass listing
	if _, err := gateSvc.ListPasses(ctx, tenant.TenantID, owner.UserID, "owner", false, nil, nil, nil, nil, 20, 0); err == nil {
		t.Fatalf("expected 403 for society owner listing visitor passes directly")
	}

	// Super Admin and Society Owner get 403 on DecidePass for unit they don't occupy
	qr, _ = gateSvc.GenerateGateQRToken(ctx, tenant.TenantID, g.GateID)
	geoOtp, err := gateSvc.VerifyGateOTP(ctx, "127.0.0.5", gate.PublicOTPVerifyInput{
		Token: qr.DynamicToken, Mobile: "+919866677788", OTP: "121212",
		Latitude: &lat, Longitude: &lng, AccuracyM: &gateAcc,
	})
	if err != nil {
		t.Fatalf("verify geo otp: %v", err)
	}
	geoReq, err := gateSvc.SubmitPublicGateRequest(ctx, "127.0.0.5", gate.PublicGateRequestInput{
		Token: qr.DynamicToken, VisitorSessionToken: geoOtp.VisitorSessionToken, UnitID: unitA402.UnitID,
		VisitorName: "Geo Visitor", VisitorMobile: "+919866677788", PassType: "visitor",
		Latitude: &lat, Longitude: &lng, AccuracyM: &gateAcc,
	})
	if err != nil {
		t.Fatalf("submit geo request: %v", err)
	}
	if _, err := gateSvc.DecidePass(ctx, tenant.TenantID, superUser.UserID, "owner", true, geoReq.PassID, gate.DecidePassRequest{Decision: "approve"}); err == nil {
		t.Fatalf("expected 403 for super admin deciding pass")
	}
	if _, err := gateSvc.DecidePass(ctx, tenant.TenantID, owner.UserID, "owner", false, geoReq.PassID, gate.DecidePassRequest{Decision: "approve"}); err == nil {
		t.Fatalf("expected 403 for society owner deciding pass")
	}
	if _, err := gateSvc.DecidePass(ctx, tenant.TenantID, tenantUser.UserID, "host", false, geoReq.PassID, gate.DecidePassRequest{Decision: "approve"}); err != nil {
		t.Fatalf("tenant approve failed: %v", err)
	}
	if _, _, err := gateSvc.CheckIn(ctx, tenant.TenantID, owner.UserID, geoReq.PassID, gate.GateScanRequest{GateID: &g.GateID}); err != nil {
		t.Fatalf("check-in geo pass: %v", err)
	}
	// Noisy spike ignored, then 2 consecutive accurate outside readings -> auto_geofence
	noisyResp, err := gateSvc.ReportPublicVisitorLocation(ctx, "127.0.0.5", geoReq.PassID, gate.PublicLocationPingRequest{
		PollToken: geoReq.PollToken, Latitude: 19.0950, Longitude: 72.8500, AccuracyM: 150,
	})
	if err != nil || !noisyResp.Ignored || noisyResp.AutoCheckedOut {
		t.Fatalf("expected noisy ping ignored, got %+v err=%v", noisyResp, err)
	}
	if _, err := gateSvc.ReportPublicVisitorLocation(ctx, "127.0.0.5", geoReq.PassID, gate.PublicLocationPingRequest{
		PollToken: geoReq.PollToken, Latitude: 19.0922, Longitude: 72.8417, AccuracyM: 15,
	}); err != nil {
		t.Fatalf("geofence strike 1: %v", err)
	}
	geoOut2, err := gateSvc.ReportPublicVisitorLocation(ctx, "127.0.0.5", geoReq.PassID, gate.PublicLocationPingRequest{
		PollToken: geoReq.PollToken, Latitude: 19.0925, Longitude: 72.8417, AccuracyM: 12,
	})
	if err != nil || !geoOut2.AutoCheckedOut || geoOut2.Status != "checked_out" {
		t.Fatalf("expected auto_checked_out after 2 outside readings, got %+v err=%v", geoOut2, err)
	}

	// Society Owner submits Export Request & Super Admin downloads CSV
	ist := time.FixedZone("IST", 5*3600+30*60)
	dayStr := now.In(ist).Format("2006-01-02")
	expReq, err := gateSvc.SubmitDataExportRequest(ctx, tenant.TenantID, owner.UserID, "owner", false, gate.CreateDataExportRequest{
		FromDate: dayStr, ToDate: dayStr, Reason: "Integration compliance audit",
	})
	if err != nil {
		t.Fatalf("submit export request: %v", err)
	}
	csvBytes, _, err := gateSvc.AdminDownloadDataExportCSV(ctx, superUser.UserID, expReq.RequestID)
	if err != nil || !strings.Contains(string(csvBytes), "auto_geofence") {
		t.Fatalf("expected CSV with auto_geofence, err=%v csv=%s", err, string(csvBytes))
	}

	// Midnight Auto-Checkout: pass checked in yesterday in Asia/Kolkata gets checked out when clock crosses midnight
	preMid, err := gateSvc.CreatePreApprovedPass(ctx, tenant.TenantID, tenantUser.UserID, "host", false, gate.PreApprovePassRequest{
		SiteID: site.SiteID, UnitID: &unitA402.UnitID, VisitorName: "Late Guest", PassType: "visitor", TTLMinutes: 600,
	})
	if err != nil {
		t.Fatalf("create midnight test pass: %v", err)
	}
	if _, _, err := gateSvc.CheckIn(ctx, tenant.TenantID, owner.UserID, preMid.PassID, gate.GateScanRequest{GateID: &g.GateID}); err != nil {
		t.Fatalf("check-in midnight pass: %v", err)
	}
	nextDay := now.Add(25 * time.Hour)
	midCount, err := gateSvc.RunMidnightAutoCheckout(ctx, nextDay)
	if err != nil || midCount < 1 {
		t.Fatalf("expected RunMidnightAutoCheckout >= 1, got %d err=%v", midCount, err)
	}
	checkedMid, err := gateSvc.GetPass(ctx, tenant.TenantID, superUser.UserID, "owner", true, preMid.PassID)
	if err != nil || checkedMid.Status != "checked_out" || checkedMid.CheckoutReason == nil || *checkedMid.CheckoutReason != "auto_midnight" {
		t.Fatalf("expected checked_out with auto_midnight, got %+v err=%v", checkedMid, err)
	}
}

func TestConcurrentAtomicFirstResponderApproval(t *testing.T) {
	store := openPoolStore(t)
	ctx := context.Background()
	owner := seedTestUser(t, store, nil, "conc-owner")
	resA := seedTestUser(t, store, nil, "conc-resA")
	resB := seedTestUser(t, store, nil, "conc-resB")
	tenant := seedTestTenant(t, store, nil, owner.UserID, "gate")

	coreSvc := core.NewService(core.NewPostgresRepository(store))
	gateSvc := gate.NewService(gate.NewPostgresRepository(store), coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)

	bulkRes, err := coreSvc.BulkUpsertUnits(ctx, tenant.TenantID, owner.UserID, "owner", false, core.BulkUnitsRequest{
		Units: []core.BulkUnitItem{{BlockTower: "A", Floor: "1", UnitCode: "A-101", Name: "Flat A-101", UnitType: "flat", OccupancyMode: "owner"}},
	})
	if err != nil {
		t.Fatalf("create unit: %v", err)
	}
	unit := bulkRes.Units[0]
	for _, uid := range []uuid.UUID{resA.UserID, resB.UserID} {
		if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, owner.UserID, "owner", false, unit.UnitID, core.UpsertUnitMembershipRequest{
			UserID: &uid, Role: "member",
		}); err != nil {
			t.Fatalf("add unit member: %v", err)
		}
	}

	site, err := gateSvc.CreateSite(ctx, tenant.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "Site", Code: "S1"})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	g, err := gateSvc.CreateGate(ctx, tenant.TenantID, owner.UserID, gate.CreateGateRequest{SiteID: site.SiteID, Name: "Gate 1", Code: "G1"})
	if err != nil {
		t.Fatalf("create gate: %v", err)
	}
	qr, err := gateSvc.GenerateGateQRToken(ctx, tenant.TenantID, g.GateID)
	if err != nil {
		t.Fatalf("qr token: %v", err)
	}

	guestMob := "+9196" + strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return '2'
	}, uuid.NewString()[:8])
	concLat, concLng, concAcc := 19.0822, 72.8417, 10.0
	concOtp, err := gateSvc.VerifyGateOTP(ctx, "127.0.0.3", gate.PublicOTPVerifyInput{
		Token: qr.DynamicToken, Mobile: guestMob, OTP: "121212",
		Latitude: &concLat, Longitude: &concLng, AccuracyM: &concAcc,
	})
	if err != nil {
		t.Fatalf("verify conc otp: %v", err)
	}
	pubReq, err := gateSvc.SubmitPublicGateRequest(ctx, "127.0.0.3", gate.PublicGateRequestInput{
		Token: qr.DynamicToken, VisitorSessionToken: concOtp.VisitorSessionToken, UnitID: unit.UnitID,
		VisitorName: "Concurrent Visitor", VisitorMobile: guestMob, PassType: "visitor",
		Latitude: &concLat, Longitude: &concLng, AccuracyM: &concAcc,
	})
	if err != nil {
		t.Fatalf("submit public request: %v", err)
	}
	t.Cleanup(func() {
		_, _ = store.Pool.Exec(context.Background(), `DELETE FROM core.tenants WHERE tenant_id = $1`, tenant.TenantID)
		if guest, err := coreSvc.LookupUser(context.Background(), guestMob, ""); err == nil {
			_, _ = store.Pool.Exec(context.Background(), `DELETE FROM core.users WHERE user_id = $1`, guest.UserID)
		}
	})

	var wg sync.WaitGroup
	errs := make([]error, 2)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, errs[0] = gateSvc.DecidePass(ctx, tenant.TenantID, resA.UserID, "host", false, pubReq.PassID, gate.DecidePassRequest{Decision: "approve"})
	}()
	go func() {
		defer wg.Done()
		_, errs[1] = gateSvc.DecidePass(ctx, tenant.TenantID, resB.UserID, "host", false, pubReq.PassID, gate.DecidePassRequest{Decision: "reject"})
	}()
	wg.Wait()

	successes := 0
	conflicts := 0
	for _, e := range errs {
		if e == nil {
			successes++
		} else {
			var domErr *httpx.DomainError
			if errors.As(e, &domErr) && domErr.Status == 409 {
				conflicts++
			} else {
				t.Fatalf("unexpected concurrent error: %v", e)
			}
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("expected 1 success and 1 409 conflict, got successes=%d conflicts=%d errs=%v", successes, conflicts, errs)
	}
}

func TestGatePilotPolishPostgresIntegration(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()

	owner := seedTestUser(t, store, tx, "pilot-owner")
	memberAdmin := seedTestUser(t, store, tx, "pilot-madmin")
	tenantAdmin := seedTestUser(t, store, tx, "pilot-tadmin")
	joiner := seedTestUser(t, store, tx, "pilot-joiner")
	joiner2 := seedTestUser(t, store, tx, "pilot-joiner2")
	guardUser := seedTestUser(t, store, tx, "pilot-guard")
	superUser := seedTestUser(t, store, tx, "pilot-super")
	_, err := tx.Exec(ctx, `INSERT INTO core.platform_admins (user_id, granted_by, is_active) VALUES ($1, $1, true)`, superUser.UserID)
	if err != nil {
		t.Fatalf("grant super admin: %v", err)
	}

	tenant := seedTestTenant(t, store, tx, owner.UserID, "gate")
	coreRepo := core.NewPostgresRepository(store)
	coreSvc := core.NewService(coreRepo)
	gateRepo := gate.NewPostgresRepository(store)
	gateSvc := gate.NewService(gateRepo, coreSvc)
	gateSvc.SetUnitCoordinator(coreSvc)

	if _, err := coreRepo.UpsertTenantMembership(ctx, tenant.TenantID, guardUser.UserID, "guard", true, json.RawMessage(`{}`)); err != nil {
		t.Fatalf("assign guard membership: %v", err)
	}

	bulkRes, err := coreSvc.BulkUpsertUnits(ctx, tenant.TenantID, owner.UserID, "owner", false, core.BulkUnitsRequest{
		DryRun: false,
		Units:  []core.BulkUnitItem{{BlockTower: "A", Floor: "1", UnitCode: "A-101", Name: "Flat A-101", UnitType: "flat", OccupancyMode: "owner"}},
	})
	if err != nil {
		t.Fatalf("bulk create unit: %v", err)
	}
	unit := bulkRes.Units[0]

	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, owner.UserID, "owner", false, unit.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &memberAdmin.UserID, Role: "member_admin",
	}); err != nil {
		t.Fatalf("assign member_admin: %v", err)
	}
	if _, err := coreSvc.UpsertUnitMembership(ctx, tenant.TenantID, owner.UserID, "owner", false, unit.UnitID, core.UpsertUnitMembershipRequest{
		UserID: &tenantAdmin.UserID, Role: "tenant_admin",
	}); err != nil {
		t.Fatalf("assign tenant_admin: %v", err)
	}

	// Delegation checks
	if _, err := coreSvc.CreateUnitInvite(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, unit.UnitID, core.CreateUnitInviteRequest{
		Role: "member_admin", MaxUses: 1, ExpiresInHours: 24,
	}); err == nil {
		t.Fatalf("expected error when member_admin tries to invite member_admin")
	}
	if _, err := coreSvc.CreateUnitInvite(ctx, tenant.TenantID, tenantAdmin.UserID, "host", false, unit.UnitID, core.CreateUnitInviteRequest{
		Role: "member", MaxUses: 1, ExpiresInHours: 24,
	}); err == nil {
		t.Fatalf("expected error when tenant_admin tries to invite member")
	}

	// Valid single-use invite -> preview -> redeem -> 2nd redeem fails
	inv, err := coreSvc.CreateUnitInvite(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, unit.UnitID, core.CreateUnitInviteRequest{
		Role: "member", MaxUses: 1, ExpiresInHours: 24,
	})
	if err != nil {
		t.Fatalf("create unit invite: %v", err)
	}
	pubInv, err := coreSvc.GetPublicUnitInvite(ctx, inv.InviteCode)
	if err != nil || pubInv.UnitCode != "A-101" {
		t.Fatalf("public invite lookup: %+v err=%v", pubInv, err)
	}
	redeemed, err := coreSvc.RedeemUnitInvite(ctx, joiner.UserID, inv.InviteCode)
	if err != nil || redeemed.UnitCode != "A-101" || redeemed.Membership.Role != "member" {
		t.Fatalf("redeem invite: %+v err=%v", redeemed, err)
	}
	if _, err := coreSvc.RedeemUnitInvite(ctx, joiner2.UserID, inv.InviteCode); err == nil {
		t.Fatalf("expected exhausted invite error on 2nd redeem")
	}

	// Revoke invite check
	inv2, err := coreSvc.CreateUnitInvite(ctx, tenant.TenantID, tenantAdmin.UserID, "host", false, unit.UnitID, core.CreateUnitInviteRequest{
		Role: "tenant", MaxUses: 2, ExpiresInHours: 24,
	})
	if err != nil {
		t.Fatalf("create 2nd invite: %v", err)
	}
	if _, err := coreSvc.RevokeUnitInvite(ctx, tenant.TenantID, owner.UserID, "owner", false, inv2.InviteID); err != nil {
		t.Fatalf("revoke invite: %v", err)
	}
	if _, err := coreSvc.GetPublicUnitInvite(ctx, inv2.InviteCode); err == nil {
		t.Fatalf("expected error on revoked invite lookup")
	}

	// Guard Site Summary privacy + live counters + visitor photo persistence
	site, err := gateSvc.CreateSite(ctx, tenant.TenantID, owner.UserID, gate.CreateSiteRequest{Name: "Pilot Site", Code: "PLT"})
	if err != nil {
		t.Fatalf("create site: %v", err)
	}
	pre, err := gateSvc.CreatePreApprovedPass(ctx, tenant.TenantID, memberAdmin.UserID, "host", false, gate.PreApprovePassRequest{
		SiteID: site.SiteID, UnitID: &unit.UnitID, VisitorName: "Photo Guest", PassType: "visitor", TTLMinutes: 60,
	})
	if err != nil {
		t.Fatalf("create preapproved pass: %v", err)
	}
	updatedPhotoPass, err := gateRepo.UpdatePassVisitorPhoto(ctx, tenant.TenantID, guardUser.UserID, pre.PassID, tenant.TenantID.String()+"/2026-12/test.jpg")
	if err != nil || updatedPhotoPass.VisitorPhotoPath == nil {
		t.Fatalf("update pass visitor photo: %+v err=%v", updatedPhotoPass, err)
	}
	if _, _, err := gateSvc.CheckIn(ctx, tenant.TenantID, guardUser.UserID, pre.PassID, gate.GateScanRequest{}); err != nil {
		t.Fatalf("guard check-in: %v", err)
	}

	// Non-super Society Admin must be blocked (403)
	if _, err := gateSvc.GetSiteSummary(ctx, tenant.TenantID, owner.UserID, "owner", false, site.SiteID); err == nil {
		t.Fatalf("expected 403 for non-super society owner on GetSiteSummary")
	}
	// Guard and Super Admin allowed
	guardSummary, err := gateSvc.GetSiteSummary(ctx, tenant.TenantID, guardUser.UserID, "guard", false, site.SiteID)
	if err != nil || guardSummary.CurrentlyInsideCount != 1 || guardSummary.TodayCheckinsCount != 1 {
		t.Fatalf("unexpected guard site summary: %+v err=%v", guardSummary, err)
	}
	superSummary, err := gateSvc.GetSiteSummary(ctx, tenant.TenantID, superUser.UserID, "owner", true, site.SiteID)
	if err != nil || superSummary.CurrentlyInsideCount != 1 {
		t.Fatalf("unexpected super admin site summary: %+v err=%v", superSummary, err)
	}
}

func TestPOSPilotPolishPostgresIntegration(t *testing.T) {
	store, tx := openRolledBackTxStore(t)
	ctx := context.Background()

	owner := seedTestUser(t, store, tx, "posp-owner")
	tenant := seedTestTenant(t, store, tx, owner.UserID, "pos")

	coreSvc := core.NewService(core.NewPostgresRepository(store))
	posSvc := pos.NewService(pos.NewPostgresRepository(store), coreSvc)

	outlet, err := posSvc.CreateOutlet(ctx, tenant.TenantID, owner.UserID, pos.CreateOutletRequest{
		Name: "Pilot Bistro", Code: "PLT", StateCode: "27", InvoicePrefix: "PLT",
	})
	if err != nil {
		t.Fatalf("create outlet: %v", err)
	}

	tbl, err := posSvc.CreateTable(ctx, tenant.TenantID, owner.UserID, pos.CreateTableRequest{
		OutletID: outlet.OutletID, FloorSection: "Main Hall", TableCode: "T1", Capacity: 4, SortOrder: 1,
	})
	if err != nil || tbl.OccupancyStatus != "free" {
		t.Fatalf("create table: %+v err=%v", tbl, err)
	}

	item, err := posSvc.CreateMenuItem(ctx, tenant.TenantID, owner.UserID, pos.CreateMenuItemRequest{
		OutletID: outlet.OutletID, SKU: "TIKKA-1", Name: "Paneer Tikka", PricePaise: 28000, TaxRateBps: 500,
		Variants: []pos.MenuItemVariant{{Code: "HALF", Label: "Half", PricePaise: 18000}},
		ModifierGroups: []pos.ModifierGroup{{
			Name: "Add-ons", MaxSelect: 2,
			Options: []pos.ModifierOption{{Code: "CHEESE", Label: "Extra Cheese", PriceDeltaPaise: 4000}},
		}},
	})
	if err != nil {
		t.Fatalf("create menu item: %v", err)
	}

	halfCode := "HALF"
	ord, err := posSvc.CreateOrder(ctx, tenant.TenantID, owner.UserID, pos.CreateOrderRequest{
		OutletID: outlet.OutletID, OrderType: "dine_in", TableID: &tbl.TableID,
		Items: []pos.OrderItemInput{{MenuItemID: item.ItemID, Quantity: 2, VariantCode: &halfCode, ModifierCodes: []string{"CHEESE"}}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if ord.SubtotalPaise != 44000 || ord.TaxPaise != 2200 || ord.TotalPaise != 46200 {
		t.Fatalf("unexpected order totals: %+v", ord)
	}

	// Table is occupied
	tbls1, err := posSvc.ListTablesWithStatus(ctx, tenant.TenantID, owner.UserID, outlet.OutletID)
	if err != nil || len(tbls1) != 1 || tbls1[0].OccupancyStatus != "occupied" {
		t.Fatalf("expected occupied table, got %+v err=%v", tbls1, err)
	}

	// KOT marked ready -> table becomes ready
	if _, err := posSvc.UpdateKOTStatus(ctx, tenant.TenantID, owner.UserID, ord.KOTs[0].KOTID, pos.UpdateKOTStatusRequest{Status: "ready"}); err != nil {
		t.Fatalf("update KOT ready: %v", err)
	}
	tbls2, err := posSvc.ListTablesWithStatus(ctx, tenant.TenantID, owner.UserID, outlet.OutletID)
	if err != nil || len(tbls2) != 1 || tbls2[0].OccupancyStatus != "ready" {
		t.Fatalf("expected ready table, got %+v err=%v", tbls2, err)
	}

	// Invoice billed -> table returns to free
	inv, err := posSvc.CreateInvoice(ctx, tenant.TenantID, owner.UserID, pos.CreateInvoiceRequest{
		OutletID: outlet.OutletID, OrderID: &ord.OrderID, CustomerName: "Walk-in",
		Payments: []pos.PaymentInput{{PaymentMethod: "upi", AmountPaise: 46200}},
	})
	if err != nil {
		t.Fatalf("create invoice: %v", err)
	}
	tbls3, err := posSvc.ListTablesWithStatus(ctx, tenant.TenantID, owner.UserID, outlet.OutletID)
	if err != nil || len(tbls3) != 1 || tbls3[0].OccupancyStatus != "free" {
		t.Fatalf("expected free table after billing, got %+v err=%v", tbls3, err)
	}

	// Z-Report & GSTR-1 CSV against live Postgres
	ist, _ := time.LoadLocation("Asia/Kolkata")
	today := inv.IssuedAt.In(ist).Format("2006-01-02")
	zr, err := posSvc.GetZReport(ctx, tenant.TenantID, owner.UserID, outlet.OutletID, today)
	if err != nil || zr.TaxInvoiceCount != 1 || zr.NetBilledPaise != 46200 || zr.TotalCollectedPaise != 46200 {
		t.Fatalf("unexpected Z-Report: %+v err=%v", zr, err)
	}
	csvData, _, err := posSvc.GenerateGSTR1CSV(ctx, tenant.TenantID, owner.UserID, outlet.OutletID, today, today)
	if err != nil || !strings.Contains(string(csvData), "440.00,5,11.00,11.00,0.00,462.00") {
		t.Fatalf("unexpected GSTR-1 CSV: %s err=%v", string(csvData), err)
	}

	// Verify multi-vertical dashboard SQL queries against live Postgres + RLS
	dash, err := coreSvc.GetWorkspaceDashboard(ctx, tenant.TenantID, owner.UserID)
	if err != nil {
		t.Fatalf("get workspace dashboard: %v", err)
	}
	if dash.Gate != nil {
		t.Fatalf("expected nil gate summary when gate module is disabled, got %+v", dash.Gate)
	}
	if dash.POS == nil || dash.POS.TodayNetSalesPaise != 46200 || dash.POS.TodayInvoiceCount != 1 || dash.POS.TotalTablesCount != 1 {
		t.Fatalf("unexpected POS dashboard summary: %+v", dash.POS)
	}
}
