-- supabase/seed_demo.sql
-- Idempotent Clean Reset & Reusable Demo Seed for Project X
-- Keeps superadmin@projectx.local as Platform Super Admin (replace with your own admin email before running) and creates:
--   - Demo workspace: "Demo Sandbox — Pratap CHS & Bistro" (slug: demo-sandbox)
--   - Second Workspace Admin: workspace.admin@projectx.local / DemoAdmin@123 (role: admin, NOT super admin)
--   - Guard & Cashier staff accounts
--   - 16 Spatial Units across Tower A (Floors 1, 2, 3, 10) & Tower B (Floors 1, 2)
--   - Realistic Indian owner & tenant households + Gate passes + Frequent Staff + POS Bistro data

BEGIN;

-- ============================================================================
-- 1. Wipe Existing Application Data Cleanly & Remove Non-Super-Admin Auth Users
-- ============================================================================
TRUNCATE TABLE
    pos.payments,
    pos.invoice_items,
    pos.invoices,
    pos.invoice_sequences,
    pos.order_items,
    pos.kots,
    pos.orders,
    pos.tables,
    pos.menu_items,
    pos.menu_categories,
    pos.outlets,
    gate.pass_units,
    gate.gate_events,
    gate.passes,
    gate.destinations,
    gate.gates,
    gate.sites,
    core.push_subscriptions,
    core.idempotency_keys,
    core.audit_logs,
    core.unit_invites,
    core.unit_memberships,
    core.units,
    core.tenant_modules,
    core.tenant_memberships,
    core.platform_admins,
    core.tenants,
    core.users
RESTART IDENTITY CASCADE;

DELETE FROM auth.identities
WHERE user_id IN (
    SELECT id FROM auth.users WHERE lower(email) <> 'superadmin@projectx.local'
);

DELETE FROM auth.users
WHERE lower(email) <> 'superadmin@projectx.local';

-- ============================================================================
-- 2. Seed Users, Auth Workspace Admin, Tenant, Modules & Demo Dataset
-- ============================================================================
DO $$
DECLARE
    v_super_auth_id       UUID;
    v_super_user_id       UUID;
    v_ws_admin_auth_id    UUID := '11111111-0000-4000-8000-000000000002';
    v_ws_admin_user_id    UUID;
    v_guard_user_id       UUID;
    v_cashier_user_id     UUID;
    v_tenant_id           UUID;

    -- Gate IDs
    v_site_id             UUID;
    v_main_gate_id        UUID;
    v_service_gate_id     UUID;

    -- 16 Spatial Units
    v_u_a101 UUID; v_u_a102 UUID; v_u_a103 UUID;
    v_u_a201 UUID; v_u_a202 UUID; v_u_a203 UUID;
    v_u_a301 UUID; v_u_a302 UUID; v_u_a303 UUID;
    v_u_a1001 UUID; v_u_a1002 UUID;
    v_u_b101 UUID; v_u_b102 UUID; v_u_b103 UUID;
    v_u_b201 UUID; v_u_b202 UUID;

    -- Household Users (Owners & Tenants)
    v_own_a101 UUID; v_own_a101_mem UUID;
    v_own_a102 UUID;
    v_own_a201 UUID;
    v_own_a301 UUID; v_own_a302 UUID;
    v_own_a1001 UUID; v_own_a1001_mem UUID;
    v_own_b101 UUID; v_own_b102 UUID; v_own_b201 UUID;

    v_own_a103 UUID; v_ten_a103 UUID;
    v_own_a202 UUID; v_ten_a202_adm UUID; v_ten_a202_mem UUID;
    v_own_a303 UUID; v_ten_a303 UUID;
    v_own_a1002 UUID; v_ten_a1002 UUID;
    v_own_b202 UUID; v_ten_b202_adm UUID; v_ten_b202_mem UUID;

    -- Guests & Passes
    v_g_swiggy UUID; v_g_aarav UUID; v_g_uber UUID; v_g_meera UUID;
    v_g_sunita UUID; v_g_mahesh UUID;
    v_p_swiggy UUID; v_p_aarav UUID; v_p_uber UUID; v_p_meera UUID;
    v_p_sunita UUID; v_p_mahesh UUID;

    -- POS IDs
    v_outlet_id UUID;
    v_tbl_t1 UUID; v_tbl_t2 UUID; v_tbl_t3 UUID; v_tbl_t4 UUID; v_tbl_t5 UUID;
    v_tbl_a1 UUID; v_tbl_a2 UUID; v_tbl_a3 UUID;
    v_cat_starters UUID; v_cat_mains UUID; v_cat_bevs UUID;
    v_it_paneer_tikka UUID; v_it_corn UUID; v_it_malai_kebab UUID;
    v_it_dal UUID; v_it_butter_chk UUID; v_it_pbm UUID; v_it_pasta UUID;
    v_it_coffee UUID; v_it_lime UUID; v_it_cold_brew UUID;
    v_ord1 UUID; v_ord2 UUID; v_ord3 UUID; v_ord4 UUID;
    v_kot1 UUID; v_kot2 UUID; v_kot3 UUID; v_kot4 UUID;
    v_pos_guest1 UUID; v_pos_guest2 UUID;
    v_seq1 BIGINT; v_seq2 BIGINT; v_seq3 BIGINT;
    v_inv1 UUID; v_inv2 UUID; v_cn1 UUID;
BEGIN
    SELECT id INTO v_super_auth_id
    FROM auth.users
    WHERE lower(email) = 'superadmin@projectx.local'
    LIMIT 1;

    IF v_super_auth_id IS NULL THEN
        RAISE EXCEPTION 'Missing auth.users row for superadmin@projectx.local (replace with your admin email before running)';
    END IF;

    -- Seed Super Admin user row
    INSERT INTO core.users (auth_user_id, user_name, user_mobile, user_email, is_active, is_verified)
    VALUES (v_super_auth_id, 'Platform Admin', '+919820010000', 'superadmin@projectx.local', true, true)
    RETURNING user_id INTO v_super_user_id;

    INSERT INTO core.platform_admins (user_id, is_active, granted_by, notes)
    VALUES (v_super_user_id, true, v_super_user_id, 'Primary Platform Super Admin');

    -- Seed Second Workspace Admin in Supabase Auth (confirmed email/password: DemoAdmin@123)
    INSERT INTO auth.users (
        instance_id, id, aud, role, email, encrypted_password,
        email_confirmed_at, recovery_token, email_change_token_new, email_change,
        confirmation_token, phone_change, phone_change_token, reauthentication_token,
        raw_app_meta_data, raw_user_meta_data,
        is_sso_user, is_anonymous, created_at, updated_at
    ) VALUES (
        '00000000-0000-0000-0000-000000000000',
        v_ws_admin_auth_id,
        'authenticated',
        'authenticated',
        'workspace.admin@projectx.local',
        extensions.crypt('DemoAdmin@123', extensions.gen_salt('bf')),
        now(), '', '', '',
        '', '', '', '',
        '{"provider":"email","providers":["email"]}'::jsonb,
        jsonb_build_object('sub', v_ws_admin_auth_id::text, 'email', 'workspace.admin@projectx.local', 'full_name', 'Rohan Deshmukh', 'email_verified', true, 'phone_verified', false),
        false, false, now(), now()
    );

    INSERT INTO auth.identities (
        provider_id, user_id, identity_data, provider, last_sign_in_at, created_at, updated_at
    ) VALUES (
        v_ws_admin_auth_id::text,
        v_ws_admin_auth_id,
        jsonb_build_object('sub', v_ws_admin_auth_id::text, 'email', 'workspace.admin@projectx.local', 'full_name', 'Rohan Deshmukh', 'email_verified', true, 'phone_verified', false),
        'email',
        now(), now(), now()
    );

    INSERT INTO core.users (auth_user_id, user_name, user_mobile, user_email, is_active, is_verified)
    VALUES (v_ws_admin_auth_id, 'Rohan Deshmukh', '+919820010001', 'workspace.admin@projectx.local', true, true)
    RETURNING user_id INTO v_ws_admin_user_id;

    -- Staff accounts (no auth login needed for demo table display)
    INSERT INTO core.users (user_name, user_mobile, user_email, is_active, is_verified)
    VALUES ('Ramesh Yadav', '+919820010002', 'guard.ramesh@projectx.local', true, true)
    RETURNING user_id INTO v_guard_user_id;

    INSERT INTO core.users (user_name, user_mobile, user_email, is_active, is_verified)
    VALUES ('Neha Patil', '+919820010003', 'cashier.neha@projectx.local', true, true)
    RETURNING user_id INTO v_cashier_user_id;

    -- ========================================================================
    -- 3. Demo Workspace Tenant & Modules
    -- ========================================================================
    INSERT INTO core.tenants (
        slug, name, legal_name, gstin, state_code, timezone,
        address_line1, address_line2, city, state, pincode,
        latitude, longitude, geofence_radius_m, is_active
    )
    VALUES (
        'demo-sandbox',
        'Demo Sandbox — Pratap CHS & Bistro',
        'Pratap Co-operative Housing & Bistro Pvt Ltd',
        '27AABCP1234F1Z5',
        '27',
        'Asia/Kolkata',
        'Pratap CHS Complex, Vakola Pipeline Road',
        'Santacruz East',
        'Mumbai',
        'Maharashtra',
        '400055',
        19.077444,
        72.848778,
        200,
        true
    )
    RETURNING tenant_id INTO v_tenant_id;

    INSERT INTO core.tenant_memberships (tenant_id, user_id, role, is_active) VALUES
        (v_tenant_id, v_super_user_id, 'owner', true),
        (v_tenant_id, v_ws_admin_user_id, 'admin', true),
        (v_tenant_id, v_guard_user_id, 'guard', true),
        (v_tenant_id, v_cashier_user_id, 'cashier', true);

    INSERT INTO core.tenant_modules (tenant_id, module_key, is_enabled) VALUES
        (v_tenant_id, 'gate', true),
        (v_tenant_id, 'pos', true);

    -- ========================================================================
    -- 4. Gate Site, Gates & 16 Spatial Units (Tower A: Floors 1,2,3,10; Tower B: 1,2)
    -- ========================================================================
    INSERT INTO gate.sites (tenant_id, name, code, address, timezone, latitude, longitude, geofence_radius_m, is_active)
    VALUES (v_tenant_id, 'Main Campus', 'MAIN', 'Pratap CHS Complex, Vakola Pipeline Road, Santacruz East, Mumbai, Maharashtra 400055', 'Asia/Kolkata', 19.077444, 72.848778, 200, true)
    RETURNING site_id INTO v_site_id;

    INSERT INTO gate.gates (tenant_id, site_id, name, code, gate_type, qr_mode, static_qr_token, static_requires_pin, is_active)
    VALUES (v_tenant_id, v_site_id, 'Main Gate', 'MG1', 'mixed', 'both', 'demo-main-gate-static-qr', false, true)
    RETURNING gate_id INTO v_main_gate_id;

    INSERT INTO gate.gates (tenant_id, site_id, name, code, gate_type, qr_mode, static_qr_token, static_requires_pin, is_active)
    VALUES (v_tenant_id, v_site_id, 'Service Gate', 'SG1', 'pedestrian', 'static', 'demo-service-gate-static-qr', true, true)
    RETURNING gate_id INTO v_service_gate_id;

    -- Tower A (11 units: 6 owner, 4 tenant, 1 vacant)
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '1', 'A-101', 'Flat A-101', 'flat', 'owner') RETURNING unit_id INTO v_u_a101;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '1', 'A-102', 'Flat A-102', 'flat', 'owner') RETURNING unit_id INTO v_u_a102;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '1', 'A-103', 'Flat A-103', 'flat', 'tenant') RETURNING unit_id INTO v_u_a103;

    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '2', 'A-201', 'Flat A-201', 'flat', 'owner') RETURNING unit_id INTO v_u_a201;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '2', 'A-202', 'Flat A-202', 'flat', 'tenant') RETURNING unit_id INTO v_u_a202;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '2', 'A-203', 'Flat A-203', 'flat', 'vacant') RETURNING unit_id INTO v_u_a203;

    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '3', 'A-301', 'Flat A-301', 'flat', 'owner') RETURNING unit_id INTO v_u_a301;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '3', 'A-302', 'Flat A-302', 'flat', 'owner') RETURNING unit_id INTO v_u_a302;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '3', 'A-303', 'Flat A-303', 'flat', 'tenant') RETURNING unit_id INTO v_u_a303;

    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '10', 'A-1001', 'Penthouse A-1001', 'flat', 'owner') RETURNING unit_id INTO v_u_a1001;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'A', '10', 'A-1002', 'Penthouse A-1002', 'flat', 'tenant') RETURNING unit_id INTO v_u_a1002;

    -- Tower B (5 units: 3 owner, 1 tenant, 1 vacant) => Total 16 units (9 owner, 5 tenant, 2 vacant)
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'B', '1', 'B-101', 'Flat B-101', 'flat', 'owner') RETURNING unit_id INTO v_u_b101;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'B', '1', 'B-102', 'Flat B-102', 'flat', 'owner') RETURNING unit_id INTO v_u_b102;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'B', '1', 'B-103', 'Flat B-103', 'flat', 'vacant') RETURNING unit_id INTO v_u_b103;

    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'B', '2', 'B-201', 'Flat B-201', 'flat', 'owner') RETURNING unit_id INTO v_u_b201;
    INSERT INTO core.units (tenant_id, block_tower, floor, unit_code, name, unit_type, occupancy_mode)
    VALUES (v_tenant_id, 'B', '2', 'B-202', 'Flat B-202', 'flat', 'tenant') RETURNING unit_id INTO v_u_b202;

    -- ========================================================================
    -- 5. Household Users & Unit Memberships (Owners + Tenants)
    -- ========================================================================
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Rajesh Sharma', '+919811100101', true, false) RETURNING user_id INTO v_own_a101;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Sunita Sharma', '+919811100102', true, false) RETURNING user_id INTO v_own_a101_mem;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Amit Gokhale', '+919811100103', true, false) RETURNING user_id INTO v_own_a102;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Meenakshi Verma', '+919811100201', true, false) RETURNING user_id INTO v_own_a201;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Prakash Nair', '+919811100301', true, false) RETURNING user_id INTO v_own_a301;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Deepika Rao', '+919811100302', true, false) RETURNING user_id INTO v_own_a302;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Harish Singhania', '+919811101001', true, false) RETURNING user_id INTO v_own_a1001;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Nandini Singhania', '+919811101002', true, false) RETURNING user_id INTO v_own_a1001_mem;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Kiran Bhosale', '+919811200101', true, false) RETURNING user_id INTO v_own_b101;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Sanjay Chavan', '+919811200102', true, false) RETURNING user_id INTO v_own_b102;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Pooja Patwardhan', '+919811200201', true, false) RETURNING user_id INTO v_own_b201;

    -- Tenant-mode flats: EVERY tenant flat has BOTH owner(s) and active tenant(s)
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Vikram Joshi (Owner)', '+919822100103', true, false) RETURNING user_id INTO v_own_a103;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Ritu Chatterjee', '+919822100104', true, false) RETURNING user_id INTO v_ten_a103;

    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Ananya Iyer (Owner)', '+919822100202', true, false) RETURNING user_id INTO v_own_a202;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Priya Kulkarni', '+919822100203', true, false) RETURNING user_id INTO v_ten_a202_adm;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Siddharth Kulkarni', '+919822100204', true, false) RETURNING user_id INTO v_ten_a202_mem;

    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Suresh Menon (Owner)', '+919822100303', true, false) RETURNING user_id INTO v_own_a303;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Nikhil Bansal', '+919822100304', true, false) RETURNING user_id INTO v_ten_a303;

    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Kavita Malhotra (Owner)', '+919822101002', true, false) RETURNING user_id INTO v_own_a1002;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Aditya Kapoor', '+919822101003', true, false) RETURNING user_id INTO v_ten_a1002;

    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Deepak Sawant (Owner)', '+919822200202', true, false) RETURNING user_id INTO v_own_b202;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Sneha Pawar', '+919822200203', true, false) RETURNING user_id INTO v_ten_b202_adm;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Omkar Pawar', '+919822200204', true, false) RETURNING user_id INTO v_ten_b202_mem;

    INSERT INTO core.unit_memberships (tenant_id, unit_id, user_id, role, can_approve, notify_enabled) VALUES
        -- Owner flats
        (v_tenant_id, v_u_a101, v_own_a101, 'member_admin', true, true),
        (v_tenant_id, v_u_a101, v_own_a101_mem, 'member', true, true),
        (v_tenant_id, v_u_a102, v_own_a102, 'member_admin', true, true),
        (v_tenant_id, v_u_a201, v_own_a201, 'member_admin', true, true),
        (v_tenant_id, v_u_a301, v_own_a301, 'member_admin', true, true),
        (v_tenant_id, v_u_a302, v_own_a302, 'member_admin', true, true),
        (v_tenant_id, v_u_a1001, v_own_a1001, 'member_admin', true, true),
        (v_tenant_id, v_u_a1001, v_own_a1001_mem, 'member', true, true),
        (v_tenant_id, v_u_b101, v_own_b101, 'member_admin', true, true),
        (v_tenant_id, v_u_b102, v_own_b102, 'member_admin', true, true),
        (v_tenant_id, v_u_b201, v_own_b201, 'member_admin', true, true),
        -- Tenant-occupied flats (Owner + Tenant co-exist in memberships; routing excludes owner)
        (v_tenant_id, v_u_a103, v_own_a103, 'member_admin', true, true),
        (v_tenant_id, v_u_a103, v_ten_a103, 'tenant_admin', true, true),
        (v_tenant_id, v_u_a202, v_own_a202, 'member_admin', true, true),
        (v_tenant_id, v_u_a202, v_ten_a202_adm, 'tenant_admin', true, true),
        (v_tenant_id, v_u_a202, v_ten_a202_mem, 'tenant', true, true),
        (v_tenant_id, v_u_a303, v_own_a303, 'member_admin', true, true),
        (v_tenant_id, v_u_a303, v_ten_a303, 'tenant_admin', true, true),
        (v_tenant_id, v_u_a1002, v_own_a1002, 'member_admin', true, true),
        (v_tenant_id, v_u_a1002, v_ten_a1002, 'tenant_admin', true, true),
        (v_tenant_id, v_u_b202, v_own_b202, 'member_admin', true, true),
        (v_tenant_id, v_u_b202, v_ten_b202_adm, 'tenant_admin', true, true),
        (v_tenant_id, v_u_b202, v_ten_b202_mem, 'tenant', true, true);

    -- Also link Super Admin (Shubham) as member_admin of A-101 so Resident Portal has a flat ready on login
    INSERT INTO core.unit_memberships (tenant_id, unit_id, user_id, role, can_approve, notify_enabled)
    VALUES (v_tenant_id, v_u_a101, v_super_user_id, 'member_admin', true, true);

    -- ========================================================================
    -- 6. Sample Gate Passes & Frequent Staff Passes
    -- ========================================================================
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Swiggy Rider — Arjun', '+919890011101', true, false) RETURNING user_id INTO v_g_swiggy;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Aarav Mehta', '+919890022202', true, false) RETURNING user_id INTO v_g_aarav;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Uber Driver — Raju', '+919890033303', true, false) RETURNING user_id INTO v_g_uber;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Meera Desai', '+919890044404', true, false) RETURNING user_id INTO v_g_meera;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Sunita Devi — Maid', '+919890055501', true, false) RETURNING user_id INTO v_g_sunita;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Mahesh — Car Cleaner', '+919890055502', true, false) RETURNING user_id INTO v_g_mahesh;

    -- Pending walk-in delivery (unverified guest)
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, valid_from, valid_until,
        max_uses, used_count, approval_expires_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_a202, v_main_gate_id, v_g_swiggy, 'Swiggy Rider — Arjun', '+919890011101',
        '482910', 'delivery', 'gate_qr_request', 'pending', 'Lunch parcel for A-202', now(), now() + interval '12 hours',
        1, 0, now() + interval '15 minutes', v_guard_user_id
    ) RETURNING pass_id INTO v_p_swiggy;

    -- Approved 6-digit pre-approved guest pass
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, host_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, valid_from, valid_until,
        max_uses, used_count, approved_by, approved_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_a101, v_main_gate_id, v_g_aarav, v_super_user_id, 'Aarav Mehta', '+919890022202',
        '739204', 'visitor', 'preapproved_code', 'approved', 'Evening tea visit', now() - interval '15 minutes', now() + interval '4 hours',
        1, 0, v_super_user_id, now() - interval '15 minutes', v_super_user_id
    ) RETURNING pass_id INTO v_p_aarav;

    -- Checked-in cab
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, host_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, vehicle_number, valid_from, valid_until,
        max_uses, used_count, approved_by, approved_at, checked_in_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_a1001, v_main_gate_id, v_g_uber, v_own_a1001, 'Uber Driver — Raju', '+919890033303',
        '519084', 'cab', 'preapproved_code', 'checked_in', 'Airport pickup', 'MH12TR4821', now() - interval '20 minutes', now() + interval '2 hours',
        1, 1, v_own_a1001, now() - interval '20 minutes', now() - interval '5 minutes', v_own_a1001
    ) RETURNING pass_id INTO v_p_uber;

    -- Checked-out visitor
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, host_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, valid_from, valid_until,
        max_uses, used_count, approved_by, approved_at, checked_in_at, checked_out_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_b101, v_main_gate_id, v_g_meera, v_own_b101, 'Meera Desai', '+919890044404',
        '604318', 'visitor', 'gate_qr_request', 'checked_out', 'Family visit', now() - interval '3 hours', now() + interval '9 hours',
        1, 1, v_own_b101, now() - interval '175 minutes', now() - interval '170 minutes', now() - interval '60 minutes', v_guard_user_id
    ) RETURNING pass_id INTO v_p_meera;

    -- Frequent Staff #1: Sunita Devi — Maid (linked to 4 flats)
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, valid_from, valid_until,
        max_uses, used_count, schedule, approved_by, approved_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_a101, v_service_gate_id, v_g_sunita, 'Sunita Devi — Maid', '+919890055501',
        '810401', 'staff', 'frequent_staff', 'approved', 'Daily morning & evening housekeeping',
        now() - interval '7 days', now() + interval '358 days',
        NULL, 12, '{"days":[0,1,2,3,4,5,6],"start":"06:30","end":"21:00"}'::jsonb, v_ws_admin_user_id, now() - interval '7 days', v_ws_admin_user_id
    ) RETURNING pass_id INTO v_p_sunita;

    INSERT INTO gate.pass_units (pass_id, unit_id, tenant_id, notify_on_entry) VALUES
        (v_p_sunita, v_u_a101, v_tenant_id, true),
        (v_p_sunita, v_u_a202, v_tenant_id, true),
        (v_p_sunita, v_u_a301, v_tenant_id, true),
        (v_p_sunita, v_u_b101, v_tenant_id, true);

    -- Frequent Staff #2: Mahesh — Car Cleaner (linked to 3 flats)
    INSERT INTO gate.passes (
        tenant_id, site_id, unit_id, gate_id, visitor_user_id, visitor_name, visitor_mobile,
        pass_code, pass_type, entry_mode, status, purpose, valid_from, valid_until,
        max_uses, used_count, schedule, approved_by, approved_at, created_by
    ) VALUES (
        v_tenant_id, v_site_id, v_u_a102, v_service_gate_id, v_g_mahesh, 'Mahesh — Car Cleaner', '+919890055502',
        '810402', 'staff', 'frequent_staff', 'approved', 'Morning car wash',
        now() - interval '7 days', now() + interval '358 days',
        NULL, 9, '{"days":[1,2,3,4,5,6],"start":"06:00","end":"12:00"}'::jsonb, v_ws_admin_user_id, now() - interval '7 days', v_ws_admin_user_id
    ) RETURNING pass_id INTO v_p_mahesh;

    INSERT INTO gate.pass_units (pass_id, unit_id, tenant_id, notify_on_entry) VALUES
        (v_p_mahesh, v_u_a102, v_tenant_id, true),
        (v_p_mahesh, v_u_a1001, v_tenant_id, true),
        (v_p_mahesh, v_u_b202, v_tenant_id, true);

    -- Gate Events
    INSERT INTO gate.gate_events (tenant_id, site_id, gate_id, pass_id, visitor_user_id, guard_user_id, visitor_name, visitor_mobile, event_type, notes) VALUES
        (v_tenant_id, v_site_id, v_main_gate_id, v_p_swiggy, v_g_swiggy, v_guard_user_id, 'Swiggy Rider — Arjun', '+919890011101', 'pass_created', 'Waiting at Main Gate for A-202'),
        (v_tenant_id, v_site_id, v_main_gate_id, v_p_aarav, v_g_aarav, NULL, 'Aarav Mehta', '+919890022202', 'approved', '6-digit code 739204 generated'),
        (v_tenant_id, v_site_id, v_main_gate_id, v_p_uber, v_g_uber, v_guard_user_id, 'Uber Driver — Raju', '+919890033303', 'checked_in', 'Verified code 519084 at Main Gate'),
        (v_tenant_id, v_site_id, v_main_gate_id, v_p_meera, v_g_meera, v_guard_user_id, 'Meera Desai', '+919890044404', 'checked_out', 'Exited Main Gate');

    -- ========================================================================
    -- 7. Restaurant / POS Bistro Outlet, Menu (10 Items), Orders/KOTs & Invoices
    -- ========================================================================
    INSERT INTO pos.outlets (tenant_id, name, code, gstin, state_code, address, phone, invoice_prefix, is_active)
    VALUES (v_tenant_id, 'Bistro Ground Floor', 'BISTRO', '27AABCP1234F1Z5', '27', 'Ground Floor Clubhouse, Pratap CHS Complex, Santacruz East, Mumbai 400055', '+912026120000', 'INV', true)
    RETURNING outlet_id INTO v_outlet_id;

    -- 8 Floor & Table Map rows across Main Hall (T1-T5) and AC Lounge (A1-A3)
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Main Hall', 'T1', 2, 1) RETURNING table_id INTO v_tbl_t1;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Main Hall', 'T2', 4, 2) RETURNING table_id INTO v_tbl_t2;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Main Hall', 'T3', 4, 3) RETURNING table_id INTO v_tbl_t3;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Main Hall', 'T4', 6, 4) RETURNING table_id INTO v_tbl_t4;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Main Hall', 'T5', 4, 5) RETURNING table_id INTO v_tbl_t5;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'AC Lounge', 'A1', 4, 1) RETURNING table_id INTO v_tbl_a1;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'AC Lounge', 'A2', 6, 2) RETURNING table_id INTO v_tbl_a2;
    INSERT INTO pos.tables (tenant_id, outlet_id, floor_section, table_code, capacity, sort_order) VALUES (v_tenant_id, v_outlet_id, 'AC Lounge', 'A3', 2, 3) RETURNING table_id INTO v_tbl_a3;

    INSERT INTO pos.menu_categories (tenant_id, outlet_id, name, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Starters', 1) RETURNING category_id INTO v_cat_starters;
    INSERT INTO pos.menu_categories (tenant_id, outlet_id, name, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Mains', 2) RETURNING category_id INTO v_cat_mains;
    INSERT INTO pos.menu_categories (tenant_id, outlet_id, name, sort_order) VALUES (v_tenant_id, v_outlet_id, 'Beverages', 3) RETURNING category_id INTO v_cat_bevs;

    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg, variants, modifier_groups) VALUES
        (
            v_tenant_id, v_outlet_id, v_cat_starters, 'STR-01', 'Paneer Tikka',
            'Char-grilled cottage cheese skewers with mint chutney', 28000, 500, true,
            '[{"code":"HALF","label":"Half (4 pcs)","price_paise":18000},{"code":"FULL","label":"Full (8 pcs)","price_paise":28000}]'::jsonb,
            '[{"name":"Preparation & Add-ons","max_select":3,"options":[{"code":"JAIN","label":"Jain / No Onion-Garlic","price_delta_paise":0},{"code":"EXTRA_CHEESE","label":"Extra Cheese","price_delta_paise":4000},{"code":"EXTRA_BUTTER","label":"Extra Butter","price_delta_paise":2500}]}]'::jsonb
        ) RETURNING item_id INTO v_it_paneer_tikka;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_starters, 'STR-02', 'Crispy Corn Salt & Pepper', 'Wok-tossed sweet corn kernels with scallions', 22000, 500, true) RETURNING item_id INTO v_it_corn;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg, variants, modifier_groups) VALUES
        (
            v_tenant_id, v_outlet_id, v_cat_starters, 'STR-03', 'Chicken Malai Kebab',
            'Creamy cardamom-marinated chicken morsels', 34000, 500, false,
            '[{"code":"HALF","label":"Half (4 pcs)","price_paise":21000},{"code":"FULL","label":"Full (8 pcs)","price_paise":34000}]'::jsonb,
            '[{"name":"Add-ons","max_select":2,"options":[{"code":"EXTRA_CHEESE","label":"Extra Cheese","price_delta_paise":4000},{"code":"EXTRA_BUTTER","label":"Extra Butter","price_delta_paise":2500}]}]'::jsonb
        ) RETURNING item_id INTO v_it_malai_kebab;

    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg, variants, modifier_groups) VALUES
        (
            v_tenant_id, v_outlet_id, v_cat_mains, 'MAN-01', 'Dal Tadka & Jeera Rice',
            'Tempered yellow lentils served with cumin basmati rice', 26000, 500, true,
            '[{"code":"HALF","label":"Half Bowl","price_paise":16000},{"code":"FULL","label":"Full Bowl","price_paise":26000}]'::jsonb,
            '[{"name":"Customizations","max_select":2,"options":[{"code":"JAIN","label":"Jain / No Onion-Garlic","price_delta_paise":0},{"code":"EXTRA_BUTTER","label":"Extra Butter","price_delta_paise":2500}]}]'::jsonb
        ) RETURNING item_id INTO v_it_dal;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_mains, 'MAN-02', 'Butter Chicken Bowl', 'Tandoori chicken simmered in spiced tomato-butter gravy', 38000, 500, false) RETURNING item_id INTO v_it_butter_chk;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg, variants, modifier_groups) VALUES
        (
            v_tenant_id, v_outlet_id, v_cat_mains, 'MAN-03', 'Paneer Butter Masala',
            'Silky makhani gravy with soft paneer cubes', 32000, 500, true,
            '[{"code":"HALF","label":"Half Portion","price_paise":20000},{"code":"FULL","label":"Full Portion","price_paise":32000}]'::jsonb,
            '[{"name":"Customizations","max_select":3,"options":[{"code":"JAIN","label":"Jain / No Onion-Garlic","price_delta_paise":0},{"code":"EXTRA_CHEESE","label":"Extra Cheese","price_delta_paise":4000},{"code":"EXTRA_BUTTER","label":"Extra Butter","price_delta_paise":2500}]}]'::jsonb
        ) RETURNING item_id INTO v_it_pbm;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_mains, 'MAN-04', 'Truffle Mushroom Pasta', 'Fettuccine in wild mushroom cream & truffle oil', 48000, 500, true) RETURNING item_id INTO v_it_pasta;

    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_bevs, 'BEV-01', 'Filter Coffee', 'South Indian brass-decoction filter coffee', 12000, 500, true) RETURNING item_id INTO v_it_coffee;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_bevs, 'BEV-02', 'Fresh Lime Soda', 'Sweet & salted sparkling lime cooler', 14000, 500, true) RETURNING item_id INTO v_it_lime;
    INSERT INTO pos.menu_items (tenant_id, outlet_id, category_id, sku, name, description, price_paise, tax_rate_bps, is_veg) VALUES
        (v_tenant_id, v_outlet_id, v_cat_bevs, 'BEV-03', 'Classic Cold Brew', '18-hour slow-steeped Chikmagalur arabica', 18000, 500, true) RETURNING item_id INTO v_it_cold_brew;

    -- Dine-in Guest Customer Rows (unverified guests in core.users)
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Rohan Kapadia (Guest)', '+919870011223', true, false) RETURNING user_id INTO v_pos_guest1;
    INSERT INTO core.users (user_name, user_mobile, is_active, is_verified) VALUES ('Anjali Nair (Guest)', '+919870044556', true, false) RETURNING user_id INTO v_pos_guest2;

    -- Open Order #1 (KOT pending, Table T4): 1x Crispy Corn (22000) + 1x Cold Brew (18000) => sub 40000, tax 2000, total 42000
    INSERT INTO pos.orders (tenant_id, outlet_id, order_number, order_type, table_id, table_label, customer_user_id, customer_name, customer_mobile, status, subtotal_paise, tax_paise, total_paise, created_by)
    VALUES (v_tenant_id, v_outlet_id, 'ORD-1001', 'dine_in', v_tbl_t4, 'T4', v_ten_a202_adm, 'Priya Kulkarni', '+919822100203', 'open', 40000, 2000, 42000, v_cashier_user_id)
    RETURNING order_id INTO v_ord1;

    INSERT INTO pos.kots (tenant_id, outlet_id, order_id, kot_number, status, items, created_by)
    VALUES (v_tenant_id, v_outlet_id, v_ord1, 'KOT-1001', 'pending', '[{"item_name":"Crispy Corn Salt & Pepper","quantity":1},{"item_name":"Classic Cold Brew","quantity":1}]'::jsonb, v_cashier_user_id)
    RETURNING kot_id INTO v_kot1;

    INSERT INTO pos.order_items (tenant_id, order_id, kot_id, menu_item_id, item_name, quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise) VALUES
        (v_tenant_id, v_ord1, v_kot1, v_it_corn, 'Crispy Corn Salt & Pepper', 1, 22000, 500, 22000, 1100, 23100),
        (v_tenant_id, v_ord1, v_kot1, v_it_cold_brew, 'Classic Cold Brew', 1, 18000, 500, 18000, 900, 18900);

    -- Open Order #2 (KOT preparing, Table A1): 1x Butter Chicken Bowl (38000) + 1x Dal Tadka (26000) => sub 64000, tax 3200, total 67200
    INSERT INTO pos.orders (tenant_id, outlet_id, order_number, order_type, table_id, table_label, customer_user_id, customer_name, customer_mobile, status, subtotal_paise, tax_paise, total_paise, created_by)
    VALUES (v_tenant_id, v_outlet_id, 'ORD-1002', 'dine_in', v_tbl_a1, 'A1', v_own_a101, 'Rajesh Sharma', '+919811100101', 'in_kitchen', 64000, 3200, 67200, v_cashier_user_id)
    RETURNING order_id INTO v_ord2;

    INSERT INTO pos.kots (tenant_id, outlet_id, order_id, kot_number, status, items, created_by)
    VALUES (v_tenant_id, v_outlet_id, v_ord2, 'KOT-1002', 'preparing', '[{"item_name":"Butter Chicken Bowl","quantity":1},{"item_name":"Dal Tadka & Jeera Rice","quantity":1}]'::jsonb, v_cashier_user_id)
    RETURNING kot_id INTO v_kot2;

    INSERT INTO pos.order_items (tenant_id, order_id, kot_id, menu_item_id, item_name, quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise) VALUES
        (v_tenant_id, v_ord2, v_kot2, v_it_butter_chk, 'Butter Chicken Bowl', 1, 38000, 500, 38000, 1900, 39900),
        (v_tenant_id, v_ord2, v_kot2, v_it_dal, 'Dal Tadka & Jeera Rice', 1, 26000, 500, 26000, 1300, 27300);

    -- Billed Order #3 & Finalized Invoice #1 (INV/2026-27/0001)
    INSERT INTO pos.orders (tenant_id, outlet_id, order_number, order_type, table_label, customer_user_id, customer_name, customer_mobile, status, subtotal_paise, tax_paise, total_paise, created_by)
    VALUES (v_tenant_id, v_outlet_id, 'ORD-1003', 'dine_in', 'T-02', v_pos_guest1, 'Rohan Kapadia (Guest)', '+919870011223', 'billed', 40000, 2000, 42000, v_cashier_user_id)
    RETURNING order_id INTO v_ord3;

    INSERT INTO pos.kots (tenant_id, outlet_id, order_id, kot_number, status, items, created_by)
    VALUES (v_tenant_id, v_outlet_id, v_ord3, 'KOT-1003', 'served', '[{"name":"Paneer Tikka","qty":1},{"name":"Filter Coffee","qty":1}]'::jsonb, v_cashier_user_id)
    RETURNING kot_id INTO v_kot3;

    INSERT INTO pos.order_items (tenant_id, order_id, kot_id, menu_item_id, item_name, quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise) VALUES
        (v_tenant_id, v_ord3, v_kot3, v_it_paneer_tikka, 'Paneer Tikka', 1, 28000, 500, 28000, 1400, 29400),
        (v_tenant_id, v_ord3, v_kot3, v_it_coffee, 'Filter Coffee', 1, 12000, 500, 12000, 600, 12600);

    v_seq1 := pos.next_invoice_seq(v_tenant_id, '2026-27');
    INSERT INTO pos.invoices (
        tenant_id, outlet_id, order_id, document_type, fy_code, sequence_number, invoice_number,
        customer_user_id, customer_name, customer_mobile, seller_gstin, place_of_supply,
        subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
        is_finalized, issued_by, notes
    ) VALUES (
        v_tenant_id, v_outlet_id, v_ord3, 'tax_invoice', '2026-27', v_seq1, 'INV/2026-27/' || lpad(v_seq1::text, 4, '0'),
        v_pos_guest1, 'Rohan Kapadia (Guest)', '+919870011223', '27AABCP1234F1Z5', '27',
        40000, 0, 1000, 1000, 0, 2000, 0, 42000,
        true, v_cashier_user_id, 'Split settlement (Cash + UPI)'
    ) RETURNING invoice_id INTO v_inv1;

    INSERT INTO pos.invoice_items (tenant_id, invoice_id, menu_item_id, item_name, quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps, cgst_paise, sgst_paise, igst_paise, total_paise) VALUES
        (v_tenant_id, v_inv1, v_it_paneer_tikka, 'Paneer Tikka', 1, 28000, 0, 28000, 500, 700, 700, 0, 29400),
        (v_tenant_id, v_inv1, v_it_coffee, 'Filter Coffee', 1, 12000, 0, 12000, 500, 300, 300, 0, 12600);

    INSERT INTO pos.payments (tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by) VALUES
        (v_tenant_id, v_inv1, 'cash', 20000, 'captured', 'CASH-001', v_cashier_user_id),
        (v_tenant_id, v_inv1, 'upi', 22000, 'captured', 'UPI-41209877', v_cashier_user_id);

    -- Billed Order #4 & Finalized Invoice #2 (INV/2026-27/0002)
    INSERT INTO pos.orders (tenant_id, outlet_id, order_number, order_type, table_label, customer_user_id, customer_name, customer_mobile, status, subtotal_paise, tax_paise, total_paise, created_by)
    VALUES (v_tenant_id, v_outlet_id, 'ORD-1004', 'dine_in', 'T-09', v_pos_guest2, 'Anjali Nair (Guest)', '+919870044556', 'billed', 76000, 3800, 79800, v_cashier_user_id)
    RETURNING order_id INTO v_ord4;

    INSERT INTO pos.kots (tenant_id, outlet_id, order_id, kot_number, status, items, created_by)
    VALUES (v_tenant_id, v_outlet_id, v_ord4, 'KOT-1004', 'served', '[{"name":"Truffle Mushroom Pasta","qty":1},{"name":"Fresh Lime Soda","qty":2}]'::jsonb, v_cashier_user_id)
    RETURNING kot_id INTO v_kot4;

    INSERT INTO pos.order_items (tenant_id, order_id, kot_id, menu_item_id, item_name, quantity, unit_price_paise, tax_rate_bps, subtotal_paise, tax_paise, total_paise) VALUES
        (v_tenant_id, v_ord4, v_kot4, v_it_pasta, 'Truffle Mushroom Pasta', 1, 48000, 500, 48000, 2400, 50400),
        (v_tenant_id, v_ord4, v_kot4, v_it_lime, 'Fresh Lime Soda', 2, 14000, 500, 28000, 1400, 29400);

    v_seq2 := pos.next_invoice_seq(v_tenant_id, '2026-27');
    INSERT INTO pos.invoices (
        tenant_id, outlet_id, order_id, document_type, fy_code, sequence_number, invoice_number,
        customer_user_id, customer_name, customer_mobile, seller_gstin, place_of_supply,
        subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
        is_finalized, issued_by, notes
    ) VALUES (
        v_tenant_id, v_outlet_id, v_ord4, 'tax_invoice', '2026-27', v_seq2, 'INV/2026-27/' || lpad(v_seq2::text, 4, '0'),
        v_pos_guest2, 'Anjali Nair (Guest)', '+919870044556', '27AABCP1234F1Z5', '27',
        76000, 0, 1900, 1900, 0, 3800, 0, 79800,
        true, v_cashier_user_id, 'Dine-in table T-09'
    ) RETURNING invoice_id INTO v_inv2;

    INSERT INTO pos.invoice_items (tenant_id, invoice_id, menu_item_id, item_name, quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps, cgst_paise, sgst_paise, igst_paise, total_paise) VALUES
        (v_tenant_id, v_inv2, v_it_pasta, 'Truffle Mushroom Pasta', 1, 48000, 0, 48000, 500, 1200, 1200, 0, 50400),
        (v_tenant_id, v_inv2, v_it_lime, 'Fresh Lime Soda', 2, 14000, 0, 28000, 500, 700, 700, 0, 29400);

    INSERT INTO pos.payments (tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by) VALUES
        (v_tenant_id, v_inv2, 'cash', 30000, 'captured', 'CASH-002', v_cashier_user_id),
        (v_tenant_id, v_inv2, 'upi', 49800, 'captured', 'UPI-99812033', v_cashier_user_id);

    -- Credit Note #1 linked to Invoice #2 (Partial refund for 2x Fresh Lime Soda)
    v_seq3 := pos.next_invoice_seq(v_tenant_id, '2026-27');
    INSERT INTO pos.invoices (
        tenant_id, outlet_id, order_id, document_type, parent_invoice_id, fy_code, sequence_number, invoice_number,
        customer_user_id, customer_name, customer_mobile, seller_gstin, place_of_supply,
        subtotal_paise, discount_paise, cgst_paise, sgst_paise, igst_paise, total_tax_paise, round_off_paise, total_paise,
        is_finalized, issued_by, notes
    ) VALUES (
        v_tenant_id, v_outlet_id, v_ord4, 'credit_note', v_inv2, '2026-27', v_seq3, 'CN/2026-27/' || lpad(v_seq3::text, 4, '0'),
        v_pos_guest2, 'Anjali Nair (Guest)', '+919870044556', '27AABCP1234F1Z5', '27',
        -28000, 0, -700, -700, 0, -1400, 0, -29400,
        true, v_cashier_user_id, 'Beverage quality refund'
    ) RETURNING invoice_id INTO v_cn1;

    INSERT INTO pos.invoice_items (tenant_id, invoice_id, menu_item_id, item_name, quantity, unit_price_paise, discount_paise, taxable_paise, tax_rate_bps, cgst_paise, sgst_paise, igst_paise, total_paise) VALUES
        (v_tenant_id, v_cn1, v_it_lime, 'Fresh Lime Soda', 2, -14000, 0, -28000, 500, -700, -700, 0, -29400);

    INSERT INTO pos.payments (tenant_id, invoice_id, payment_method, amount_paise, status, reference_number, collected_by) VALUES
        (v_tenant_id, v_cn1, 'credit_note_adjustment', -29400, 'refunded', 'CN-REFUND-001', v_cashier_user_id);

END $$;

COMMIT;
