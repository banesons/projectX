import { browser } from '$app/environment';
import { env } from '$env/dynamic/public';

function isLocalHostname(hostname: string): boolean {
	return hostname === 'localhost' || hostname === '127.0.0.1' || hostname === '::1' || hostname === '[::1]';
}

/**
 * Resolves the API base URL for browser and SSR calls.
 * Falls back to same-origin (`""`) when `PUBLIC_API_BASE_URL` is unset, `"same-origin"`,
 * or still points to localhost/127.0.0.1 while the app is open on a LAN IP or tunnel domain.
 */
export function resolveApiBaseUrl(): string {
	const raw = (env.PUBLIC_API_BASE_URL ?? '').trim();
	if (!raw || raw.toLowerCase() === 'same-origin') {
		return '';
	}
	if (browser && !isLocalHostname(window.location.hostname)) {
		try {
			const parsed = new URL(raw);
			if (isLocalHostname(parsed.hostname)) {
				return '';
			}
		} catch {
			return '';
		}
	}
	return raw.replace(/\/+$/, '');
}
import type {
	AuditLog,
	BootstrapResponse,
	BulkUnitItem,
	BulkUnitsResponse,
	DataExportRequest,
	Destination,
	Gate,
	GateEvent,
	GateQRTokenResponse,
	Invoice,
	KOT,
	MenuCategory,
	MenuItem,
	MenuItemVariant,
	ModifierGroup,
	Order,
	Outlet,
	Pass,
	PassUnit,
	Payment,
	PlatformAdmin,
	PosTable,
	PublicGateRequestResponse,
	PublicLocationPingResponse,
	PublicOTPRequestResponse,
	PublicOTPVerifyResponse,
	PublicPass,
	PublicRequestStatusResponse,
	PublicScanResponse,
	PublicUnitInvite,
	RedeemUnitInviteResponse,
	Site,
	SiteSummaryResponse,
	Tenant,
	TenantMembership,
	TenantModule,
	TenantWithModules,
	Unit,
	UnitInvite,
	UnitMembership,
	User,
	WorkspaceDashboardResponse,
	ZReportResponse
} from './types';

export class ApiError extends Error {
	status: number;
	code: string;
	details?: unknown;

	constructor(status: number, code: string, message: string, details?: unknown) {
		super(message);
		this.status = status;
		this.code = code;
		this.details = details;
	}
}

interface RequestOptions {
	method?: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';
	body?: unknown;
	token?: string | null;
	tenantId?: string | null;
	idempotent?: boolean;
	idempotencyKey?: string;
}

let activeTokenProvider: () => string | null = () => null;
let activeTenantProvider: () => string | null = () => null;

export function configureApiAuth(
	getToken: () => string | null,
	getTenantId: () => string | null
) {
	activeTokenProvider = getToken;
	activeTenantProvider = getTenantId;
}

async function request<T>(path: string, opts: RequestOptions = {}): Promise<T> {
	const method = opts.method ?? 'GET';
	const headers: Record<string, string> = {};

	const token = opts.token !== undefined ? opts.token : activeTokenProvider();
	if (token) {
		headers['Authorization'] = `Bearer ${token}`;
	}

	const tenantId = opts.tenantId !== undefined ? opts.tenantId : activeTenantProvider();
	if (tenantId) {
		headers['X-Tenant-ID'] = tenantId;
	}

	if (opts.idempotent) {
		headers['Idempotency-Key'] = opts.idempotencyKey || crypto.randomUUID();
	}

	let bodyStr: string | undefined;
	if (opts.body !== undefined) {
		headers['Content-Type'] = 'application/json';
		bodyStr = JSON.stringify(opts.body);
	}

	const baseUrl = resolveApiBaseUrl();
	const res = await fetch(`${baseUrl}${path}`, {
		method,
		headers,
		body: bodyStr
	});

	const text = await res.text();
	const parsed = text ? JSON.parse(text) : null;

	if (!res.ok) {
		const errObj = parsed?.error;
		throw new ApiError(
			res.status,
			errObj?.code ?? 'http_error',
			errObj?.message ?? `Request failed with status ${res.status}`,
			errObj?.details
		);
	}
	return parsed as T;
}

export const api = {
	// Core
	bootstrap: (token?: string) => request<BootstrapResponse>('/api/v1/me', { token }),
	getMe: () => request<User>('/api/v1/core/me'),
	updateMe: (payload: { user_name?: string; user_mobile?: string | null; user_email?: string | null }) =>
		request<User>('/api/v1/core/me', { method: 'PATCH', body: payload }),
	createTenant: (payload: {
		slug: string;
		name: string;
		legal_name?: string | null;
		gstin?: string | null;
		state_code?: string | null;
		timezone?: string;
		address_line1?: string | null;
		address_line2?: string | null;
		city?: string | null;
		state?: string | null;
		pincode?: string | null;
		latitude?: number | null;
		longitude?: number | null;
		geofence_radius_m?: number;
		modules: string[];
	}) => request<Tenant>('/api/v1/core/tenants', { method: 'POST', body: payload, tenantId: null }),
	updateCurrentTenant: (payload: {
		name?: string;
		legal_name?: string | null;
		gstin?: string | null;
		state_code?: string | null;
		timezone?: string;
		address_line1?: string | null;
		address_line2?: string | null;
		city?: string | null;
		state?: string | null;
		pincode?: string | null;
		latitude?: number | null;
		longitude?: number | null;
		clear_location?: boolean;
		geofence_radius_m?: number;
	}) => request<Tenant>('/api/v1/core/tenants/current', { method: 'PATCH', body: payload }),
	lookupUser: (params: { mobile?: string; email?: string }) => {
		const qs = new URLSearchParams();
		if (params.mobile) qs.set('mobile', params.mobile);
		if (params.email) qs.set('email', params.email);
		return request<User>(`/api/v1/core/users/lookup?${qs.toString()}`);
	},
	listMemberships: () =>
		request<{ memberships: TenantMembership[] }>('/api/v1/core/memberships').then((r) => r.memberships),
	upsertMembership: (payload: {
		user_id?: string;
		user_name?: string;
		user_mobile?: string | null;
		user_email?: string | null;
		role: string;
		is_active?: boolean;
	}) => request<TenantMembership>('/api/v1/core/memberships', { method: 'PUT', body: payload }),
	listModules: () =>
		request<{ modules: TenantModule[] }>('/api/v1/core/modules').then((r) => r.modules),
	upsertModule: (payload: { module_key: string; is_enabled: boolean; config?: Record<string, unknown> }) =>
		request<TenantModule>('/api/v1/core/modules', { method: 'PUT', body: payload }),
	listAuditLogs: () =>
		request<{ audit_logs: AuditLog[] }>('/api/v1/core/audit-logs?limit=50').then((r) => r.audit_logs),
	getDashboard: () => request<WorkspaceDashboardResponse>('/api/v1/core/dashboard'),

	// Core Units & Household Memberships
	listUnits: (params?: { block_tower?: string; floor?: string; occupancy_mode?: string; search?: string }) => {
		const qs = new URLSearchParams();
		if (params?.block_tower) qs.set('block_tower', params.block_tower);
		if (params?.floor) qs.set('floor', params.floor);
		if (params?.occupancy_mode) qs.set('occupancy_mode', params.occupancy_mode);
		if (params?.search) qs.set('search', params.search);
		const suffix = qs.toString() ? `?${qs.toString()}` : '';
		return request<{ units: Unit[] }>(`/v1/core/units${suffix}`).then((r) => r.units);
	},
	createUnit: (payload: BulkUnitItem) =>
		request<Unit>('/v1/core/units', { method: 'POST', body: payload }),
	updateUnit: (unitId: string, payload: Partial<BulkUnitItem> & { is_active?: boolean }) =>
		request<Unit>(`/v1/core/units/${unitId}`, { method: 'PATCH', body: payload }),
	deleteUnit: (unitId: string) =>
		request<{ deleted: boolean }>(`/v1/core/units/${unitId}`, { method: 'DELETE' }),
	bulkUnits: (payload: { dryRun: boolean; units: BulkUnitItem[] }) =>
		request<BulkUnitsResponse>('/v1/core/units/bulk', { method: 'POST', body: payload }),
	importUnitsFile: async (file: File, dryRun: boolean): Promise<BulkUnitsResponse> => {
		const form = new FormData();
		form.append('file', file);
		form.append('dryRun', String(dryRun));
		const headers: Record<string, string> = {};
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (token) headers['Authorization'] = `Bearer ${token}`;
		if (tenantId) headers['X-Tenant-ID'] = tenantId;
		const baseUrl = resolveApiBaseUrl();
		const res = await fetch(`${baseUrl}/v1/core/units/import?dryRun=${dryRun}`, {
			method: 'POST',
			headers,
			body: form
		});
		const text = await res.text();
		const parsed = text ? JSON.parse(text) : null;
		if (!res.ok) {
			throw new ApiError(
				res.status,
				parsed?.error?.code ?? 'http_error',
				parsed?.error?.message ?? 'Import failed',
				parsed?.error?.details
			);
		}
		return parsed as BulkUnitsResponse;
	},
	downloadUnitsTemplate: async (format: 'xlsx' | 'csv' = 'xlsx') => {
		const headers: Record<string, string> = {};
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (token) headers['Authorization'] = `Bearer ${token}`;
		if (tenantId) headers['X-Tenant-ID'] = tenantId;
		const baseUrl = resolveApiBaseUrl();
		const res = await fetch(`${baseUrl}/v1/core/units/template?format=${format}`, { headers });
		if (!res.ok) throw new Error('Failed to download template');
		const blob = await res.blob();
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = format === 'csv' ? 'units-template.csv' : 'units-template.xlsx';
		a.click();
		URL.revokeObjectURL(url);
	},
	listUnitMemberships: (unitId: string) =>
		request<{ memberships: UnitMembership[] }>(`/v1/core/units/${unitId}/memberships`).then(
			(r) => r.memberships
		),
	listMyUnits: () =>
		request<{ units: UnitMembership[] }>('/v1/core/my-units').then((r) => r.units),
	upsertUnitMembership: (
		unitId: string,
		payload: {
			user_id?: string;
			user_name?: string;
			user_mobile?: string | null;
			user_email?: string | null;
			role: string;
			can_approve?: boolean;
			notify_enabled?: boolean;
			is_active?: boolean;
		}
	) =>
		request<UnitMembership>(`/v1/core/units/${unitId}/memberships`, {
			method: 'PUT',
			body: payload
		}),
	deleteUnitMembership: (unitId: string, userId: string) =>
		request<{ deleted: boolean }>(`/v1/core/units/${unitId}/memberships/${userId}`, {
			method: 'DELETE'
		}),
	createUnitInvite: (
		unitId: string,
		payload: { role: string; max_uses?: number; expires_in_hours?: number }
	) =>
		request<UnitInvite>(`/api/v1/core/units/${unitId}/invites`, {
			method: 'POST',
			body: payload
		}),
	listUnitInvites: (unitId: string) =>
		request<{ invites: UnitInvite[] }>(`/api/v1/core/units/${unitId}/invites`).then(
			(r) => r.invites
		),
	revokeUnitInvite: (inviteId: string) =>
		request<UnitInvite>(`/api/v1/core/invites/${inviteId}`, { method: 'DELETE' }),
	publicPreviewUnitInvite: (code: string) =>
		request<PublicUnitInvite>(`/api/v1/public/invites/${encodeURIComponent(code)}`, {
			token: null,
			tenantId: null
		}),
	redeemUnitInvite: (code: string) =>
		request<RedeemUnitInviteResponse>(`/api/v1/core/invites/${encodeURIComponent(code)}/redeem`, {
			method: 'POST',
			body: {},
			tenantId: null
		}),
	getVapidKey: () =>
		request<{ enabled: boolean; public_key: string }>('/v1/core/push-subscriptions/vapid-key'),
	upsertPushSubscription: (payload: {
		endpoint: string;
		p256dh: string;
		auth_key: string;
		user_agent?: string;
	}) => request('/v1/core/push-subscriptions', { method: 'POST', body: payload }),
	deletePushSubscription: (endpoint: string) =>
		request('/v1/core/push-subscriptions', { method: 'DELETE', body: { endpoint } }),
	testPushNotification: () =>
		request<{
			sent: number;
			failed: number;
			sseDelivered: boolean;
			vapidEnabled: boolean;
		}>('/api/v1/core/push-subscriptions/test', { method: 'POST' }),

	// Platform Super Admin
	adminListTenants: () =>
		request<{ tenants: TenantWithModules[] }>('/v1/admin/tenants', { tenantId: null }).then(
			(r) => r.tenants
		),
	adminCreateTenant: (payload: {
		slug?: string;
		name: string;
		gstin?: string | null;
		state_code?: string | null;
		address_line1?: string | null;
		address_line2?: string | null;
		city?: string | null;
		state?: string | null;
		pincode?: string | null;
		latitude?: number | null;
		longitude?: number | null;
		geofence_radius_m?: number;
		modules: string[];
	}) => request<Tenant>('/v1/admin/tenants', { method: 'POST', body: payload, tenantId: null }),
	adminUpdateTenant: (
		tenantId: string,
		payload: {
			name?: string;
			is_active?: boolean;
			address_line1?: string | null;
			address_line2?: string | null;
			city?: string | null;
			state?: string | null;
			pincode?: string | null;
			latitude?: number | null;
			longitude?: number | null;
			clear_location?: boolean;
			geofence_radius_m?: number;
		}
	) =>
		request<Tenant>(`/v1/admin/tenants/${tenantId}`, {
			method: 'PATCH',
			body: payload,
			tenantId: null
		}),
	adminUpsertModule: (tenantId: string, moduleKey: string, isEnabled: boolean) =>
		request<TenantModule>(`/v1/admin/tenants/${tenantId}/modules/${moduleKey}`, {
			method: 'PUT',
			body: { is_enabled: isEnabled, config: {} },
			tenantId: null
		}),
	listPlatformAdmins: () =>
		request<{ platform_admins: PlatformAdmin[] }>('/v1/admin/platform-admins', {
			tenantId: null
		}).then((r) => r.platform_admins),
	grantPlatformAdmin: (payload: { user_email?: string; user_mobile?: string; notes?: string }) =>
		request<PlatformAdmin>('/v1/admin/platform-admins', {
			method: 'POST',
			body: payload,
			tenantId: null
		}),
	revokePlatformAdmin: (userId: string) =>
		request<PlatformAdmin>(`/v1/admin/platform-admins/${userId}`, {
			method: 'DELETE',
			tenantId: null
		}),

	// Gate Management
	listSites: () => request<{ sites: Site[] }>('/api/v1/gate/sites').then((r) => r.sites),
	createSite: (payload: {
		name: string;
		code: string;
		address?: string;
		latitude?: number | null;
		longitude?: number | null;
		geofence_radius_m?: number;
		metadata?: Record<string, unknown>;
	}) => request<Site>('/api/v1/gate/sites', { method: 'POST', body: payload }),
	updateSite: (
		siteId: string,
		payload: {
			name?: string;
			address?: string | null;
			timezone?: string;
			latitude?: number | null;
			longitude?: number | null;
			clear_location?: boolean;
			geofence_radius_m?: number;
			is_active?: boolean;
		}
	) => request<Site>(`/api/v1/gate/sites/${siteId}`, { method: 'PATCH', body: payload }),
	listGates: (siteId: string) =>
		request<{ gates: Gate[] }>(`/api/v1/gate/sites/${siteId}/gates`).then((r) => r.gates),
	createGate: (payload: {
		site_id: string;
		name: string;
		code: string;
		gate_type: string;
		qr_mode?: string;
		static_requires_pin?: boolean;
	}) => request<Gate>('/api/v1/gate/gates', { method: 'POST', body: payload }),
	getGateQRToken: (gateId: string) =>
		request<GateQRTokenResponse>(`/v1/gate/gates/${gateId}/qr-token`),
	publicScanGate: (token: string) =>
		request<PublicScanResponse>(`/v1/public/gate/scan?token=${encodeURIComponent(token)}`, {
			token: null,
			tenantId: null
		}),
	publicRequestGateOTP: (payload: {
		token: string;
		mobile: string;
		latitude: number | null;
		longitude: number | null;
		accuracy_m: number | null;
	}) =>
		request<PublicOTPRequestResponse>('/v1/public/gate/otp/request', {
			method: 'POST',
			body: payload,
			token: null,
			tenantId: null
		}),
	publicVerifyGateOTP: (payload: {
		token: string;
		mobile: string;
		otp: string;
		latitude: number | null;
		longitude: number | null;
		accuracy_m: number | null;
	}) =>
		request<PublicOTPVerifyResponse>('/v1/public/gate/otp/verify', {
			method: 'POST',
			body: payload,
			token: null,
			tenantId: null
		}),
	publicUploadVisitorPhoto: async (
		visitorSessionToken: string,
		file: Blob,
		filename = 'selfie.jpg'
	): Promise<{ photo_path: string }> => {
		const form = new FormData();
		form.append('visitor_session_token', visitorSessionToken);
		form.append('photo', file, filename);
		const baseUrl = resolveApiBaseUrl();
		const res = await fetch(`${baseUrl}/api/v1/public/gate/requests/photo`, {
			method: 'POST',
			body: form
		});
		const text = await res.text();
		const parsed = text ? JSON.parse(text) : null;
		if (!res.ok) {
			throw new ApiError(
				res.status,
				parsed?.error?.code ?? 'http_error',
				parsed?.error?.message ?? 'Failed to upload visitor photo',
				parsed?.error?.details
			);
		}
		return parsed as { photo_path: string };
	},
	uploadGuardPassPhoto: async (
		passId: string,
		file: Blob,
		filename = 'visitor.jpg'
	): Promise<Pass> => {
		const form = new FormData();
		form.append('photo', file, filename);
		const headers: Record<string, string> = {};
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (token) headers['Authorization'] = `Bearer ${token}`;
		if (tenantId) headers['X-Tenant-ID'] = tenantId;
		const baseUrl = resolveApiBaseUrl();
		const res = await fetch(`${baseUrl}/api/v1/gate/passes/${passId}/photo`, {
			method: 'POST',
			headers,
			body: form
		});
		const text = await res.text();
		const parsed = text ? JSON.parse(text) : null;
		if (!res.ok) {
			throw new ApiError(
				res.status,
				parsed?.error?.code ?? 'http_error',
				parsed?.error?.message ?? 'Failed to upload pass photo',
				parsed?.error?.details
			);
		}
		return parsed as Pass;
	},
	getSiteSummary: (siteId: string) =>
		request<SiteSummaryResponse>(`/api/v1/gate/sites/${siteId}/summary`),
	publicSubmitGateRequest: (payload: {
		token: string;
		visitor_session_token: string;
		gate_pin?: string;
		unit_id: string;
		visitor_name: string;
		visitor_mobile: string;
		pass_type: string;
		purpose?: string | null;
		vehicle_number?: string | null;
		visitor_photo_path?: string | null;
		latitude: number | null;
		longitude: number | null;
		accuracy_m: number | null;
	}) =>
		request<PublicGateRequestResponse>('/v1/public/gate/requests', {
			method: 'POST',
			body: payload,
			token: null,
			tenantId: null
		}),
	publicPollGateRequest: (passId: string, pollToken: string) =>
		request<PublicRequestStatusResponse>(
			`/v1/public/gate/requests/${passId}/status?poll_token=${encodeURIComponent(pollToken)}`,
			{ token: null, tenantId: null }
		),
	publicReportLocation: (
		passId: string,
		payload: { poll_token: string; latitude: number; longitude: number; accuracy_m: number }
	) =>
		request<PublicLocationPingResponse>(`/api/v1/public/gate/requests/${passId}/location`, {
			method: 'POST',
			body: payload,
			token: null,
			tenantId: null
		}),
	submitExportRequest: (payload: {
		from_date: string;
		to_date: string;
		unit_id?: string | null;
		reason: string;
	}) => request<DataExportRequest>('/api/v1/gate/export-requests', { method: 'POST', body: payload }),
	listTenantExportRequests: () =>
		request<{ requests: DataExportRequest[] }>('/api/v1/gate/export-requests').then(
			(r) => r.requests
		),
	adminListExportRequests: (status?: string) => {
		const suffix = status ? `?status=${encodeURIComponent(status)}` : '';
		return request<{ requests: DataExportRequest[] }>(
			`/api/v1/admin/gate-export-requests${suffix}`,
			{ tenantId: null }
		).then((r) => r.requests);
	},
	adminDecideExportRequest: (requestId: string, decision: 'approve' | 'reject', notes?: string) =>
		request<DataExportRequest>(`/api/v1/admin/gate-export-requests/${requestId}/decision`, {
			method: 'POST',
			body: { decision, notes: notes || null },
			tenantId: null
		}),
	adminDownloadExportCsv: async (requestId: string) => {
		const headers: Record<string, string> = {};
		const token = activeTokenProvider();
		if (token) headers['Authorization'] = `Bearer ${token}`;
		const baseUrl = resolveApiBaseUrl();
		const res = await fetch(`${baseUrl}/api/v1/admin/gate-export-requests/${requestId}/download`, {
			headers
		});
		if (!res.ok) {
			const text = await res.text();
			let msg = `Download failed (${res.status})`;
			try {
				msg = JSON.parse(text)?.error?.message ?? msg;
			} catch {
				// ignore
			}
			throw new Error(msg);
		}
		const blob = await res.blob();
		const disp = res.headers.get('Content-Disposition') ?? '';
		const match = disp.match(/filename="([^"]+)"/);
		const filename = match?.[1] ?? `gate-visitor-export-${requestId}.csv`;
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = filename;
		a.click();
		URL.revokeObjectURL(url);
	},
	publicRedeemCode: (payload: { token: string; code: string; gate_pin?: string }) =>
		request<{ pass: Pass; event: GateEvent; message: string }>('/v1/public/gate/redeem-code', {
			method: 'POST',
			body: payload,
			token: null,
			tenantId: null
		}),
	decidePass: (passId: string, decision: 'approve' | 'reject', notes?: string) =>
		request<Pass>(`/v1/gate/passes/${passId}/decide`, {
			method: 'POST',
			body: { decision, notes }
		}),
	preApprovePass: (payload: {
		site_id: string;
		unit_id?: string | null;
		visitor_name: string;
		visitor_mobile?: string | null;
		pass_type: string;
		purpose?: string | null;
		vehicle_number?: string | null;
		ttl_minutes?: number;
		max_uses?: number;
	}) => request<Pass>('/v1/gate/passes/preapprove', { method: 'POST', body: payload }),
	verifyCodeGuard: (payload: {
		site_id: string;
		gate_id?: string | null;
		code: string;
		check_in?: boolean;
		notes?: string;
	}) =>
		request<{ pass: Pass; event?: GateEvent }>('/v1/gate/passes/verify-code', {
			method: 'POST',
			body: payload
		}),
	createFrequentStaffPass: (payload: {
		site_id: string;
		unit_ids: string[];
		visitor_name: string;
		visitor_mobile?: string | null;
		pass_type: string;
		purpose?: string | null;
		schedule: { days: number[]; start: string; end: string };
	}) =>
		request<{ pass: Pass; units: PassUnit[] }>('/v1/gate/passes/frequent-staff', {
			method: 'POST',
			body: payload
		}),
	setFrequentStaffUnits: (passId: string, unitIds: string[], notifyOnEntry = true) =>
		request<{ units: PassUnit[] }>(`/v1/gate/passes/${passId}/units`, {
			method: 'PUT',
			body: { unit_ids: unitIds, notify_on_entry: notifyOnEntry }
		}),
	listFrequentStaffUnits: (passId: string) =>
		request<{ units: PassUnit[] }>(`/v1/gate/frequent-staff/${passId}/units`).then((r) => r.units),
	listMyPasses: (params?: { status?: string; entry_mode?: string }) => {
		const qs = new URLSearchParams();
		if (params?.status) qs.set('status', params.status);
		if (params?.entry_mode) qs.set('entry_mode', params.entry_mode);
		const suffix = qs.toString() ? `?${qs.toString()}` : '';
		return request<{ passes: Pass[] }>(`/v1/gate/my-passes${suffix}`).then((r) => r.passes);
	},
	gateNotificationStreamUrl: (): string | null => {
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (!token || !tenantId) return null;
		const baseUrl = resolveApiBaseUrl();
		return `${baseUrl}/v1/gate/notifications/stream?access_token=${encodeURIComponent(token)}&tenant_id=${encodeURIComponent(tenantId)}`;
	},
	listDestinations: (siteId: string) =>
		request<{ destinations: Destination[] }>(`/api/v1/gate/sites/${siteId}/destinations`).then(
			(r) => r.destinations
		),
	createDestination: (payload: {
		site_id: string;
		name: string;
		code: string;
		destination_type: string;
		metadata?: Record<string, unknown>;
	}) => request<Destination>('/api/v1/gate/destinations', { method: 'POST', body: payload }),
	listPasses: (params?: { site_id?: string; status?: string; entry_mode?: string; unit_id?: string }) => {
		const qs = new URLSearchParams();
		if (params?.site_id) qs.set('site_id', params.site_id);
		if (params?.status) qs.set('status', params.status);
		if (params?.entry_mode) qs.set('entry_mode', params.entry_mode);
		if (params?.unit_id) qs.set('unit_id', params.unit_id);
		const suffix = qs.toString() ? `?${qs.toString()}` : '';
		return request<{ passes: Pass[] }>(`/api/v1/gate/passes${suffix}`).then((r) => r.passes);
	},
	getPassByCode: (passCode: string) =>
		request<Pass>(`/api/v1/gate/passes/by-code/${encodeURIComponent(passCode)}`),
	createPass: (payload: {
		site_id: string;
		destination_id?: string | null;
		unit_id?: string | null;
		visitor_name: string;
		visitor_mobile?: string | null;
		visitor_email?: string | null;
		pass_type: string;
		purpose?: string | null;
		vehicle_number?: string | null;
		pre_approve?: boolean;
		metadata?: Record<string, unknown>;
	}) => request<Pass>('/api/v1/gate/passes', { method: 'POST', body: payload }),
	approvePass: (passId: string, notes?: string) =>
		request<Pass>(`/api/v1/gate/passes/${passId}/approve`, { method: 'POST', body: { notes } }),
	rejectPass: (passId: string, notes?: string) =>
		request<Pass>(`/api/v1/gate/passes/${passId}/reject`, { method: 'POST', body: { notes } }),
	cancelPass: (passId: string, notes?: string) =>
		request<Pass>(`/api/v1/gate/passes/${passId}/cancel`, { method: 'POST', body: { notes } }),
	checkInPass: (passId: string, gateId?: string | null, notes?: string) =>
		request<{ pass: Pass; event: GateEvent }>(`/api/v1/gate/passes/${passId}/check-in`, {
			method: 'POST',
			body: { gate_id: gateId || null, notes }
		}),
	checkOutPass: (passId: string, gateId?: string | null, notes?: string) =>
		request<{ pass: Pass; event: GateEvent }>(`/api/v1/gate/passes/${passId}/check-out`, {
			method: 'POST',
			body: { gate_id: gateId || null, notes }
		}),
	listGateEvents: (passId?: string) => {
		const qs = passId ? `?pass_id=${encodeURIComponent(passId)}` : '';
		return request<{ events: GateEvent[] }>(`/api/v1/gate/events${qs}`).then((r) => r.events);
	},
	getPublicPass: (passId: string) =>
		request<PublicPass>(`/api/v1/public/passes/${passId}`, { token: null, tenantId: null }),

	// POS / Restaurant Billing
	listOutlets: () => request<{ outlets: Outlet[] }>('/api/v1/pos/outlets').then((r) => r.outlets),
	createOutlet: (payload: {
		name: string;
		code: string;
		gstin?: string | null;
		state_code: string;
		address?: string | null;
		phone?: string | null;
		invoice_prefix: string;
	}) => request<Outlet>('/api/v1/pos/outlets', { method: 'POST', body: payload }),
	listMenuCategories: (outletId: string) =>
		request<{ categories: MenuCategory[] }>(`/api/v1/pos/outlets/${outletId}/categories`).then(
			(r) => r.categories
		),
	createMenuCategory: (payload: { outlet_id: string; name: string; sort_order: number }) =>
		request<MenuCategory>('/api/v1/pos/categories', { method: 'POST', body: payload }),
	listMenuItems: (outletId: string) =>
		request<{ menu_items: MenuItem[] }>(`/api/v1/pos/outlets/${outletId}/menu-items`).then(
			(r) => r.menu_items
		),
	createMenuItem: (payload: {
		outlet_id: string;
		category_id?: string | null;
		sku: string;
		name: string;
		price_paise: number;
		tax_rate_bps: number;
		hsn_sac_code?: string;
		is_veg?: boolean;
		variants?: MenuItemVariant[];
		modifier_groups?: ModifierGroup[];
	}) => request<MenuItem>('/api/v1/pos/menu-items', { method: 'POST', body: payload }),
	updateMenuItem: (
		itemId: string,
		payload: {
			name?: string;
			price_paise?: number;
			tax_rate_bps?: number;
			is_veg?: boolean;
			is_available?: boolean;
			variants?: MenuItemVariant[];
			modifier_groups?: ModifierGroup[];
		}
	) => request<MenuItem>(`/api/v1/pos/menu-items/${itemId}`, { method: 'PATCH', body: payload }),
	listTables: (outletId: string) =>
		request<{ tables: PosTable[] }>(`/api/v1/pos/outlets/${outletId}/tables`).then((r) => r.tables),
	createTable: (payload: {
		outlet_id: string;
		floor_section: string;
		table_code: string;
		capacity: number;
		sort_order?: number;
	}) => request<PosTable>('/api/v1/pos/tables', { method: 'POST', body: payload }),
	updateTable: (
		tableId: string,
		payload: {
			floor_section?: string;
			table_code?: string;
			capacity?: number;
			sort_order?: number;
			is_active?: boolean;
		}
	) => request<PosTable>(`/api/v1/pos/tables/${tableId}`, { method: 'PATCH', body: payload }),
	deleteTable: (tableId: string) =>
		request<PosTable>(`/api/v1/pos/tables/${tableId}`, { method: 'DELETE' }),
	listOrders: (outletId?: string) => {
		const qs = outletId ? `?outlet_id=${encodeURIComponent(outletId)}` : '';
		return request<{ orders: Order[] }>(`/api/v1/pos/orders${qs}`).then((r) => r.orders);
	},
	getOrder: (orderId: string) => request<Order>(`/api/v1/pos/orders/${orderId}`),
	createOrder: (
		payload: {
			outlet_id: string;
			order_type: string;
			table_id?: string | null;
			table_label?: string | null;
			allow_duplicate_table?: boolean;
			customer_name?: string | null;
			customer_mobile?: string | null;
			discount_paise: number;
			notes?: string | null;
			items: Array<{
				menu_item_id: string;
				quantity: number;
				variant_code?: string | null;
				modifier_codes?: string[];
				notes?: string | null;
			}>;
		},
		idempotencyKey?: string
	) =>
		request<Order>('/api/v1/pos/orders', {
			method: 'POST',
			body: payload,
			idempotent: true,
			idempotencyKey
		}),
	addKOT: (
		orderId: string,
		payload: {
			items: Array<{
				menu_item_id: string;
				quantity: number;
				variant_code?: string | null;
				modifier_codes?: string[];
				notes?: string | null;
			}>;
			notes?: string;
		},
		idempotencyKey?: string
	) =>
		request<{ order: Order; kot: KOT }>(`/api/v1/pos/orders/${orderId}/kots`, {
			method: 'POST',
			body: payload,
			idempotent: true,
			idempotencyKey
		}),
	sendOutboxMutation: (endpoint: string, payload: unknown, idempotencyKey: string) =>
		request<unknown>(endpoint, {
			method: 'POST',
			body: payload,
			idempotent: true,
			idempotencyKey
		}),
	listActiveKOTs: (outletId: string) =>
		request<{ kots: KOT[] }>(`/api/v1/pos/outlets/${outletId}/kots`).then((r) => r.kots),
	posKotStreamUrl: (): string | null => {
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (!token || !tenantId) return null;
		const baseUrl = resolveApiBaseUrl();
		return `${baseUrl}/api/v1/pos/kots/stream?access_token=${encodeURIComponent(token)}&tenant_id=${encodeURIComponent(tenantId)}`;
	},
	updateKOTStatus: (kotId: string, status: string) =>
		request<KOT>(`/api/v1/pos/kots/${kotId}/status`, { method: 'PATCH', body: { status } }),
	getZReport: (outletId: string, date?: string) => {
		const qs = date ? `?date=${encodeURIComponent(date)}` : '';
		return request<ZReportResponse>(`/api/v1/pos/outlets/${outletId}/z-report${qs}`);
	},
	downloadGSTR1Csv: async (outletId: string, fromDate: string, toDate: string) => {
		const headers: Record<string, string> = {};
		const token = activeTokenProvider();
		const tenantId = activeTenantProvider();
		if (token) headers['Authorization'] = `Bearer ${token}`;
		if (tenantId) headers['X-Tenant-ID'] = tenantId;
		const baseUrl = resolveApiBaseUrl();
		const qs = new URLSearchParams({ from: fromDate, to: toDate }).toString();
		const res = await fetch(`${baseUrl}/api/v1/pos/outlets/${outletId}/gstr1-export?${qs}`, { headers });
		if (!res.ok) {
			const text = await res.text();
			let msg = `Export failed (${res.status})`;
			try {
				msg = JSON.parse(text)?.error?.message ?? msg;
			} catch {
				// ignore
			}
			throw new Error(msg);
		}
		const blob = await res.blob();
		const disp = res.headers.get('Content-Disposition') ?? '';
		const match = disp.match(/filename="([^"]+)"/);
		const filename = match?.[1] ?? `gstr1-${fromDate}-to-${toDate}.csv`;
		const url = URL.createObjectURL(blob);
		const a = document.createElement('a');
		a.href = url;
		a.download = filename;
		a.click();
		URL.revokeObjectURL(url);
	},
	listInvoices: (outletId?: string) => {
		const qs = outletId ? `?outlet_id=${encodeURIComponent(outletId)}` : '';
		return request<{ invoices: Invoice[] }>(`/api/v1/pos/invoices${qs}`).then((r) => r.invoices);
	},
	getInvoice: (invoiceId: string) => request<Invoice>(`/api/v1/pos/invoices/${invoiceId}`),
	createInvoice: (
		payload: {
			outlet_id: string;
			order_id?: string | null;
			customer_name: string;
			customer_mobile?: string | null;
			customer_gstin?: string | null;
			place_of_supply?: string;
			discount_paise?: number;
			round_to_rupee?: boolean;
			items?: Array<{ menu_item_id: string; quantity: number }>;
			payments?: Array<{ payment_method: string; amount_paise: number; reference_number?: string }>;
		},
		idempotencyKey?: string
	) =>
		request<Invoice>('/api/v1/pos/invoices', {
			method: 'POST',
			body: payload,
			idempotent: true,
			idempotencyKey
		}),
	recordPayments: (
		invoiceId: string,
		payments: Array<{ payment_method: string; amount_paise: number; reference_number?: string }>,
		idempotencyKey?: string
	) =>
		request<{ payments: Payment[] }>(`/api/v1/pos/invoices/${invoiceId}/payments`, {
			method: 'POST',
			body: { payments },
			idempotent: true,
			idempotencyKey
		}),
	issueCreditNote: (
		invoiceId: string,
		payload: { reason: string; full: boolean; amount_paise?: number },
		idempotencyKey?: string
	) =>
		request<Invoice>(`/api/v1/pos/invoices/${invoiceId}/credit-notes`, {
			method: 'POST',
			body: payload,
			idempotent: true,
			idempotencyKey
		})
};
