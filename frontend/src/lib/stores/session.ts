import { browser } from '$app/environment';
import type { Session } from '@supabase/supabase-js';
import { derived, get, writable } from 'svelte/store';
import { api, configureApiAuth } from '$lib/api/client';
import type { TenantWithModules, User } from '$lib/api/types';
import { supabase } from '$lib/supabase';

const TENANT_STORAGE_KEY = 'projectx_active_tenant_id';

export interface AppSessionState {
	initialized: boolean;
	loading: boolean;
	authSession: Session | null;
	user: User | null;
	isSuperAdmin: boolean;
	tenants: TenantWithModules[];
	activeTenantId: string | null;
	error: string | null;
}

const initialState: AppSessionState = {
	initialized: false,
	loading: false,
	authSession: null,
	user: null,
	isSuperAdmin: false,
	tenants: [],
	activeTenantId: browser ? localStorage.getItem(TENANT_STORAGE_KEY) : null,
	error: null
};

export const appSession = writable<AppSessionState>(initialState);

export const isSuperAdmin = derived(appSession, ($s) => $s.isSuperAdmin);

export const activeTenant = derived(appSession, ($s) => {
	if (!$s.activeTenantId) return $s.tenants[0] ?? null;
	return $s.tenants.find((t) => t.tenant_id === $s.activeTenantId) ?? $s.tenants[0] ?? null;
});

export const enabledModules = derived(activeTenant, ($t) => {
	const set = new Set<string>();
	if (!$t) return set;
	for (const m of $t.modules ?? []) {
		if (m.is_enabled) set.add(m.module_key);
	}
	return set;
});

configureApiAuth(
	() => get(appSession).authSession?.access_token ?? null,
	() => get(activeTenant)?.tenant_id ?? null
);

export function selectTenant(tenantId: string) {
	if (browser) {
		localStorage.setItem(TENANT_STORAGE_KEY, tenantId);
	}
	appSession.update((s) => ({ ...s, activeTenantId: tenantId }));
}

export async function bootstrapSession(session: Session | null) {
	if (!session) {
		appSession.set({
			initialized: true,
			loading: false,
			authSession: null,
			user: null,
			isSuperAdmin: false,
			tenants: [],
			activeTenantId: null,
			error: null
		});
		return;
	}

	appSession.update((s) => ({ ...s, authSession: session, loading: true, error: null }));
	try {
		const data = await api.bootstrap(session.access_token);
		const storedId = browser ? localStorage.getItem(TENANT_STORAGE_KEY) : null;
		const validStored = data.tenants.find((t) => t.tenant_id === storedId)?.tenant_id;
		const resolvedTenantId = validStored ?? data.tenants[0]?.tenant_id ?? null;
		if (browser && resolvedTenantId) {
			localStorage.setItem(TENANT_STORAGE_KEY, resolvedTenantId);
		}
		appSession.set({
			initialized: true,
			loading: false,
			authSession: session,
			user: data.user,
			isSuperAdmin: Boolean(data.isSuperAdmin),
			tenants: data.tenants,
			activeTenantId: resolvedTenantId,
			error: null
		});
	} catch (err) {
		appSession.update((s) => ({
			...s,
			initialized: true,
			loading: false,
			error: err instanceof Error ? err.message : 'Failed to bootstrap session from Go API'
		}));
	}
}

export async function initAuthListener(): Promise<() => void> {
	const {
		data: { session }
	} = await supabase.auth.getSession();
	await bootstrapSession(session);

	const {
		data: { subscription }
	} = supabase.auth.onAuthStateChange((_event, nextSession) => {
		void bootstrapSession(nextSession);
	});

	return () => subscription.unsubscribe();
}

export async function signOut() {
	if (browser) {
		localStorage.removeItem(TENANT_STORAGE_KEY);
	}
	await supabase.auth.signOut();
}
