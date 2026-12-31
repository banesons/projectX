// Locked Master Database Contract (core.users)
export interface User {
	user_id: string;
	auth_user_id?: string | null;
	user_name: string;
	user_mobile: string | null;
	user_email: string | null;
	isActive: boolean;
	isVerified: boolean;
	accountType: 'registered' | 'guest';
	created_at: string;
	updated_at: string;
}

export interface TenantModule {
	tenant_module_id: string;
	tenant_id: string;
	module_key: string;
	is_enabled: boolean;
	config: Record<string, unknown>;
	created_at: string;
	updated_at: string;
}

export interface Tenant {
	tenant_id: string;
	slug: string;
	name: string;
	legal_name?: string | null;
	gstin?: string | null;
	state_code?: string | null;
	timezone: string;
	address_line1?: string | null;
	address_line2?: string | null;
	city?: string | null;
	state?: string | null;
	pincode?: string | null;
	latitude?: number | null;
	longitude?: number | null;
	geofence_radius_m?: number;
	is_active: boolean;
	settings: Record<string, unknown>;
	member_role?: string;
	created_at: string;
	updated_at: string;
}

export interface TenantWithModules extends Tenant {
	modules: TenantModule[];
}

export interface BootstrapResponse {
	user: User;
	isSuperAdmin: boolean;
	tenants: TenantWithModules[];
}

export interface PlatformAdmin {
	user_id: string;
	is_active: boolean;
	granted_by?: string | null;
	notes?: string | null;
	user?: User;
	created_at: string;
	updated_at: string;
}

export interface TenantMembership {
	membership_id: string;
	tenant_id: string;
	user_id: string;
	role: string;
	is_active: boolean;
	metadata: Record<string, unknown>;
	user?: User;
	created_at: string;
	updated_at: string;
}

export interface AuditLog {
	audit_id: string;
	tenant_id?: string;
	actor_user_id?: string;
	module_key: string;
	action: string;
	entity_type: string;
	entity_id?: string;
	payload: Record<string, unknown>;
	created_at: string;
}

// Core Units & Household Memberships
export interface UnitMemberSummary {
	user_id: string;
	user_name: string;
	user_mobile?: string | null;
	role: 'member_admin' | 'member' | 'tenant_admin' | 'tenant' | string;
	can_approve: boolean;
	notify_enabled: boolean;
}

export interface Unit {
	unit_id: string;
	tenant_id: string;
	block_tower: string;
	floor: string;
	unit_code: string;
	name: string;
	unit_type: string;
	occupancy_mode: 'owner' | 'tenant' | 'vacant' | string;
	is_active: boolean;
	metadata: Record<string, unknown>;
	member_count?: number;
	active_occupant_count?: number;
	primary_contact_name?: string | null;
	primary_contact_mobile?: string | null;
	primary_contact_role?: string | null;
	members?: UnitMemberSummary[];
	created_at: string;
	updated_at: string;
}

export interface PublicUnit {
	unit_id: string;
	block_tower: string;
	floor: string;
	unit_code: string;
	name: string;
	unit_type: string;
	occupancy_mode: 'owner' | 'tenant' | 'vacant' | string;
}

export interface UnitInvite {
	invite_id: string;
	tenant_id: string;
	unit_id: string;
	role: 'member_admin' | 'member' | 'tenant_admin' | 'tenant' | string;
	invite_code: string;
	max_uses: number;
	used_count: number;
	expires_at: string;
	is_active: boolean;
	created_by_user_id?: string | null;
	created_at: string;
}

export interface PublicUnitInvite {
	tenant_name: string;
	unit_code: string;
	block_tower: string;
	floor: string;
	role: string;
	expires_at: string;
}

export interface RedeemUnitInviteResponse {
	invite: UnitInvite;
	membership: UnitMembership;
	tenant_id: string;
	unit_code: string;
}

export interface UnitMembership {
	unit_membership_id: string;
	tenant_id: string;
	unit_id: string;
	user_id: string;
	role: 'member_admin' | 'member' | 'tenant_admin' | 'tenant' | string;
	can_approve: boolean;
	notify_enabled: boolean;
	is_active: boolean;
	move_in_date?: string | null;
	move_out_date?: string | null;
	metadata: Record<string, unknown>;
	user?: User;
	unit?: Unit;
	created_at: string;
	updated_at: string;
}

export interface BulkUnitItem {
	block_tower: string;
	floor: string;
	unit_code: string;
	name: string;
	unit_type: string;
	occupancy_mode: string;
}

export interface BulkUnitError {
	row: number;
	unit_code?: string;
	field?: string;
	message: string;
}

export interface BulkUnitPreviewItem {
	row: number;
	action: 'create' | 'update' | 'error';
	block_tower: string;
	floor: string;
	unit_code: string;
	name: string;
	unit_type: string;
	occupancy_mode: string;
}

export interface BulkUnitsResponse {
	dryRun: boolean;
	total: number;
	valid_count: number;
	error_count: number;
	upserted: number;
	preview?: BulkUnitPreviewItem[];
	errors: BulkUnitError[];
	units?: Unit[];
}

// Gate Management
export interface Site {
	site_id: string;
	tenant_id: string;
	name: string;
	code: string;
	address?: string | null;
	timezone: string;
	latitude?: number | null;
	longitude?: number | null;
	geofence_radius_m: number;
	is_active: boolean;
	metadata: Record<string, unknown>;
	created_at: string;
}

export interface Gate {
	gate_id: string;
	tenant_id: string;
	site_id: string;
	name: string;
	code: string;
	gate_type: string;
	qr_mode?: string;
	static_qr_token?: string;
	static_requires_pin?: boolean;
	is_active: boolean;
	metadata: Record<string, unknown>;
}

export interface Destination {
	destination_id: string;
	tenant_id: string;
	site_id: string;
	unit_id?: string | null;
	name: string;
	code: string;
	destination_type: string;
	host_user_id?: string | null;
	is_active: boolean;
	metadata: Record<string, unknown>;
}

export interface Pass {
	pass_id: string;
	tenant_id: string;
	site_id: string;
	destination_id?: string | null;
	unit_id?: string | null;
	gate_id?: string | null;
	visitor_user_id: string;
	host_user_id?: string | null;
	visitor_name: string;
	visitor_mobile?: string | null;
	pass_code: string;
	pass_type: string;
	entry_mode?: string;
	status: string;
	purpose?: string | null;
	vehicle_number?: string | null;
	valid_from: string;
	valid_until: string;
	max_uses?: number | null;
	used_count?: number;
	approval_expires_at?: string | null;
	schedule?: { days?: number[]; start?: string; end?: string };
	approved_by?: string | null;
	approved_at?: string | null;
	checked_in_at?: string | null;
	checked_out_at?: string | null;
	checkout_reason?: string | null;
	last_location_at?: string | null;
	outside_geofence_strikes?: number;
	visitor_photo_path?: string | null;
	visitor_photo_url?: string | null;
	can_decide?: boolean;
	metadata: Record<string, unknown>;
	created_at: string;
}

export interface SitePassSummaryItem extends Pass {
	unit_code: string;
}

export interface SiteSummaryResponse {
	site_id: string;
	site_name: string;
	site_timezone: string;
	currently_inside_count: number;
	pending_approvals_count: number;
	today_checkins_count: number;
	today_checkouts_count: number;
	auto_checkouts_today: number;
	currently_inside: SitePassSummaryItem[];
}

export interface PassUnit {
	pass_id: string;
	unit_id: string;
	tenant_id: string;
	notify_on_entry: boolean;
	block_tower?: string;
	floor?: string;
	unit_code?: string;
	unit_name?: string;
	occupancy_mode?: string;
}

export interface GateQRTokenResponse {
	gate_id: string;
	site_id: string;
	gate_name: string;
	qr_mode: string;
	dynamic_token?: string;
	dynamic_qr_path?: string;
	expires_at: string;
	ttl_seconds: number;
	static_qr_token?: string;
	static_qr_path?: string;
	static_requires_pin: boolean;
	rotating_pin?: string;
}

export interface PublicScanResponse {
	gate_id: string;
	site_id: string;
	tenant_name: string;
	site_name: string;
	gate_name: string;
	gate_mode: 'static' | 'dynamic';
	qr_mode?: string;
	static_requires_pin: boolean;
	geofence_required: boolean;
	geofence_radius_m: number;
}

export interface PublicOTPRequestResponse {
	sent: boolean;
	mode: string;
	mobile: string;
	expires_in_seconds: number;
}

export interface PublicOTPVerifyResponse {
	visitor_session_token: string;
	mobile: string;
	existing_name: string;
	is_returning_visitor: boolean;
	units: PublicUnit[];
}

export interface PublicGateRequestResponse {
	pass_id: string;
	status: string;
	approval_expires_at: string;
	poll_token: string;
	unit_code: string;
	gate_name: string;
	visitor_name: string;
}

export interface PublicRequestStatusResponse {
	pass_id: string;
	status: string;
	approval_expires_at?: string;
	pass_code?: string;
	fallback_action?: string;
	visitor_name: string;
	checked_in_at?: string | null;
}

export interface DataExportRequest {
	request_id: string;
	tenant_id: string;
	tenant_name?: string;
	tenant_timezone?: string;
	requested_by_user_id: string;
	requested_by_name?: string;
	from_date: string;
	to_date: string;
	unit_id?: string | null;
	unit_code?: string;
	reason: string;
	status: 'pending' | 'approved' | 'fulfilled' | 'rejected' | string;
	reviewed_by_user_id?: string | null;
	reviewed_at?: string | null;
	review_notes?: string | null;
	created_at: string;
	updated_at: string;
}

export interface PublicLocationPingResponse {
	pass_id: string;
	status: string;
	auto_checked_out: boolean;
	ignored?: boolean;
	ignore_reason?: string;
	distance_m?: number;
	geofence_radius_m?: number;
	outside_geofence_strikes: number;
}

export interface GateNotificationEvent {
	event_id: string;
	tenant_id: string;
	type: string;
	title: string;
	body: string;
	pass_id?: string;
	unit_id?: string;
	site_id?: string;
	payload?: Record<string, unknown>;
	created_at: string;
}

export interface PublicPass {
	pass_id: string;
	pass_code: string;
	pass_type: string;
	status: string;
	visitor_name: string;
	tenant_name: string;
	site_name: string;
	destination_name?: string;
	purpose?: string | null;
	vehicle_number?: string | null;
	valid_from: string;
	valid_until: string;
	checked_in_at?: string | null;
	checked_out_at?: string | null;
}

export interface GateEvent {
	event_id: string;
	tenant_id: string;
	site_id: string;
	gate_id?: string | null;
	pass_id?: string | null;
	visitor_user_id: string;
	visitor_name: string;
	visitor_mobile?: string | null;
	event_type: string;
	notes?: string | null;
	visitor_photo_path?: string | null;
	visitor_photo_url?: string | null;
	metadata: Record<string, unknown>;
	occurred_at: string;
}

// POS / Restaurant Billing
export interface Outlet {
	outlet_id: string;
	tenant_id: string;
	name: string;
	code: string;
	gstin?: string | null;
	state_code: string;
	address?: string | null;
	phone?: string | null;
	invoice_prefix: string;
	is_active: boolean;
}

export interface MenuCategory {
	category_id: string;
	tenant_id: string;
	outlet_id: string;
	name: string;
	sort_order: number;
	is_active: boolean;
}

export interface MenuItemVariant {
	code: string;
	label: string;
	price_paise: number;
}

export interface ModifierOption {
	code: string;
	label: string;
	price_delta_paise: number;
}

export interface ModifierGroup {
	name: string;
	max_select: number;
	options: ModifierOption[];
}

export interface MenuItem {
	item_id: string;
	tenant_id: string;
	outlet_id: string;
	category_id?: string | null;
	sku: string;
	name: string;
	description?: string | null;
	price_paise: number;
	tax_rate_bps: number;
	hsn_sac_code: string;
	is_veg: boolean;
	is_available: boolean;
	variants?: MenuItemVariant[];
	modifier_groups?: ModifierGroup[];
}

export interface PosTable {
	table_id: string;
	tenant_id: string;
	outlet_id: string;
	floor_section: string;
	table_code: string;
	capacity: number;
	sort_order: number;
	is_active: boolean;
	occupancy_status: 'free' | 'occupied' | 'ready' | string;
	active_order_id?: string | null;
	active_order_number?: string | null;
	running_total_paise: number;
	occupied_since?: string | null;
	created_at: string;
	updated_at: string;
}

export interface OrderItem {
	order_item_id: string;
	menu_item_id: string;
	item_name: string;
	hsn_sac_code: string;
	quantity: number;
	unit_price_paise: number;
	tax_rate_bps: number;
	subtotal_paise: number;
	tax_paise: number;
	total_paise: number;
	selected_variant?: MenuItemVariant | null;
	selected_modifiers?: ModifierOption[];
	notes?: string | null;
}

export interface KOT {
	kot_id: string;
	tenant_id: string;
	outlet_id: string;
	order_id: string;
	kot_number: string;
	status: string;
	items: Array<{
		menu_item_id?: string;
		item_name?: string;
		name?: string;
		quantity?: number;
		qty?: number;
		variant_label?: string;
		modifiers?: string[];
		notes?: string | null;
	}>;
	notes?: string | null;
	order_number?: string;
	order_type?: string;
	table_label?: string | null;
	table_id?: string | null;
	created_at: string;
}

export interface Order {
	order_id: string;
	tenant_id: string;
	outlet_id: string;
	order_number: string;
	order_type: string;
	table_id?: string | null;
	table_label?: string | null;
	customer_name?: string | null;
	customer_mobile?: string | null;
	status: string;
	subtotal_paise: number;
	discount_paise: number;
	tax_paise: number;
	total_paise: number;
	notes?: string | null;
	items?: OrderItem[];
	kots?: KOT[];
	created_at: string;
}

export interface InvoiceItem {
	invoice_item_id: string;
	item_name: string;
	hsn_sac_code: string;
	quantity: number;
	unit_price_paise: number;
	discount_paise: number;
	taxable_paise: number;
	tax_rate_bps: number;
	cgst_paise: number;
	sgst_paise: number;
	igst_paise: number;
	total_paise: number;
}

export interface Payment {
	payment_id: string;
	invoice_id: string;
	payment_method: string;
	amount_paise: number;
	status: string;
	reference_number?: string | null;
	paid_at: string;
}

export interface Invoice {
	invoice_id: string;
	tenant_id: string;
	outlet_id: string;
	order_id?: string | null;
	document_type: 'tax_invoice' | 'credit_note';
	parent_invoice_id?: string | null;
	fy_code: string;
	sequence_number: number;
	invoice_number: string;
	customer_user_id?: string | null;
	customer_name: string;
	customer_mobile?: string | null;
	customer_gstin?: string | null;
	seller_gstin?: string | null;
	place_of_supply: string;
	subtotal_paise: number;
	discount_paise: number;
	cgst_paise: number;
	sgst_paise: number;
	igst_paise: number;
	total_tax_paise: number;
	round_off_paise: number;
	total_paise: number;
	is_finalized: boolean;
	issued_at: string;
	notes?: string | null;
	items?: InvoiceItem[];
	payments?: Payment[];
}

export interface ZReportPaymentTotal {
	payment_method: string;
	amount_paise: number;
	count: number;
}

export interface ZReportTopItem {
	item_name: string;
	quantity: number;
	gross_paise: number;
}

export interface ZReportResponse {
	outlet_id: string;
	outlet_name: string;
	outlet_code: string;
	date: string;
	timezone: string;
	tax_invoice_count: number;
	credit_note_count: number;
	gross_sales_paise: number;
	discounts_paise: number;
	net_taxable_paise: number;
	cgst_paise: number;
	sgst_paise: number;
	igst_paise: number;
	total_tax_paise: number;
	round_off_paise: number;
	net_billed_paise: number;
	credit_notes_paise: number;
	total_collected_paise: number;
	outstanding_paise: number;
	payments_by_method: ZReportPaymentTotal[];
	top_items: ZReportTopItem[];
}

export interface CoreDashboardSummary {
	total_units: number;
	owner_units: number;
	tenant_units: number;
	vacant_units: number;
	active_memberships: number;
	active_invites: number;
}

export interface GateDashboardSummary {
	currently_inside_count: number;
	pending_approvals_count: number;
	today_checkins_count: number;
	today_checkouts_count: number;
	active_frequent_staff_count: number;
}

export interface DashboardPaymentTotal {
	payment_method: string;
	amount_paise: number;
	count: number;
}

export interface POSDashboardSummary {
	today_net_sales_paise: number;
	today_invoice_count: number;
	open_orders_count: number;
	active_kots_count: number;
	occupied_tables_count: number;
	total_tables_count: number;
	payments_by_method: DashboardPaymentTotal[];
}

export interface WorkspaceDashboardResponse {
	tenant_id: string;
	date: string;
	timezone: string;
	enabled_modules: string[];
	core: CoreDashboardSummary;
	gate?: GateDashboardSummary;
	pos?: POSDashboardSummary;
}
