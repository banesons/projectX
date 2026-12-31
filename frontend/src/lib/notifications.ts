import { browser } from '$app/environment';
import { derived, get, writable } from 'svelte/store';
import { api } from '$lib/api/client';

export type NotificationPermissionState = 'granted' | 'default' | 'denied' | 'unsupported';

export interface NotificationStoreState {
	initialized: boolean;
	permission: NotificationPermissionState;
	isPushSubscribed: boolean;
	optedOut: boolean;
	vapidEnabled: boolean;
	vapidPublicKey: string;
	busy: boolean;
	statusMessage: string;
	liveAlert: {
		id: string;
		title: string;
		body: string;
		type: string;
	} | null;
}

const PUSH_OPT_OUT_KEY = 'projectx_webpush_opted_out';

function readOptOutFlag(): boolean {
	if (!browser) return false;
	try {
		return localStorage.getItem(PUSH_OPT_OUT_KEY) === '1';
	} catch {
		return false;
	}
}

function writeOptOutFlag(optedOut: boolean): void {
	if (!browser) return;
	try {
		if (optedOut) {
			localStorage.setItem(PUSH_OPT_OUT_KEY, '1');
		} else {
			localStorage.removeItem(PUSH_OPT_OUT_KEY);
		}
	} catch {
		// ignore storage errors
	}
}

const initialState: NotificationStoreState = {
	initialized: false,
	permission: browser && 'Notification' in window ? Notification.permission : 'unsupported',
	isPushSubscribed: false,
	optedOut: readOptOutFlag(),
	vapidEnabled: false,
	vapidPublicKey: '',
	busy: false,
	statusMessage: '',
	liveAlert: null
};

export const notificationState = writable<NotificationStoreState>(initialState);

export const notificationPermission = derived(notificationState, ($s) => $s.permission);
export const isPushSubscribed = derived(notificationState, ($s) => $s.isPushSubscribed);
export const vapidEnabled = derived(notificationState, ($s) => $s.vapidEnabled);

let listenersAttached = false;

function urlBase64ToUint8Array(base64String: string): Uint8Array {
	const padding = '='.repeat((4 - (base64String.length % 4)) % 4);
	const base64 = (base64String + padding).replace(/-/g, '+').replace(/_/g, '/');
	const rawData = atob(base64);
	const outputArray = new Uint8Array(rawData.length);
	for (let i = 0; i < rawData.length; ++i) {
		outputArray[i] = rawData.charCodeAt(i);
	}
	return outputArray;
}

async function waitForActiveServiceWorker(reg: ServiceWorkerRegistration): Promise<ServiceWorkerRegistration> {
	if (reg.active) return reg;
	const worker = reg.installing || reg.waiting;
	if (!worker) return reg;
	await new Promise<void>((resolve) => {
		const onState = () => {
			if (worker.state === 'activated' || worker.state === 'redundant') {
				worker.removeEventListener('statechange', onState);
				resolve();
			}
		};
		worker.addEventListener('statechange', onState);
	});
	return reg;
}

function attachPermissionListeners() {
	if (!browser || listenersAttached) return;
	listenersAttached = true;

	window.addEventListener('focus', () => {
		void checkNotificationState();
	});

	if (navigator.permissions?.query) {
		void navigator.permissions
			.query({ name: 'notifications' as PermissionName })
			.then((permStatus) => {
				permStatus.onchange = () => {
					void checkNotificationState();
				};
			})
			.catch(() => {
				// Ignore browsers that reject permissions.query({ name: 'notifications' })
			});
	}
}

async function subscribeAndSyncWebPush(vapidKey: string): Promise<boolean> {
	if (!browser || !('serviceWorker' in navigator) || !('PushManager' in window) || !vapidKey) {
		return false;
	}
	const reg = await waitForActiveServiceWorker(await navigator.serviceWorker.register('/sw-push.js'));
	let sub = await reg.pushManager.getSubscription();
	if (!sub) {
		sub = await reg.pushManager.subscribe({
			userVisibleOnly: true,
			applicationServerKey: urlBase64ToUint8Array(vapidKey) as BufferSource
		});
	}
	const json = sub.toJSON();
	await api.upsertPushSubscription({
		endpoint: sub.endpoint,
		p256dh: json.keys?.p256dh ?? '',
		auth_key: json.keys?.auth ?? '',
		user_agent: navigator.userAgent
	});
	return true;
}

function friendlyPushError(e: unknown): string {
	const msg = e instanceof Error ? e.message : 'Web Push setup failed';
	if (/push service error|Registration failed/i.test(msg)) {
		return 'Browser push service unavailable (normal Chrome profiles support Web Push; Incognito/private windows and some privacy blockers disable PushManager). Live SSE alerts will still notify you while open.';
	}
	return msg;
}

/**
 * Inspects browser Notification permission, existing /sw-push.js PushSubscription,
 * and server VAPID readiness. When permission is already granted and not opted out,
 * automatically registers and syncs the browser subscription with the active tenant.
 */
export async function checkNotificationState(): Promise<NotificationPermissionState> {
	if (!browser) return 'unsupported';

	attachPermissionListeners();

	if (!('Notification' in window)) {
		notificationState.update((s) => ({
			...s,
			initialized: true,
			permission: 'unsupported',
			isPushSubscribed: false
		}));
		return 'unsupported';
	}

	const permission: NotificationPermissionState = Notification.permission;
	const optedOut = readOptOutFlag();
	let subscribed = false;
	let vapidFetched = false;
	let nextVapidEnabled = get(notificationState).vapidEnabled;
	let nextVapidKey = get(notificationState).vapidPublicKey;
	let nextStatus = get(notificationState).statusMessage;

	try {
		const res = await api.getVapidKey();
		nextVapidEnabled = res.enabled;
		nextVapidKey = res.public_key;
		vapidFetched = true;
	} catch {
		// Tenant may not be selected yet or request failed; keep graceful fallback
	}

	if (permission === 'granted' && vapidFetched && nextVapidEnabled && nextVapidKey && !optedOut) {
		try {
			subscribed = await subscribeAndSyncWebPush(nextVapidKey);
			if (subscribed && /unavailable|failed|blocked/i.test(nextStatus)) {
				nextStatus = '';
			}
		} catch (e) {
			subscribed = false;
			nextStatus = friendlyPushError(e);
		}
	} else if ('serviceWorker' in navigator && 'PushManager' in window) {
		try {
			const reg = await navigator.serviceWorker.getRegistration('/sw-push.js');
			const sub = await reg?.pushManager.getSubscription();
			subscribed = Boolean(sub);
		} catch {
			subscribed = false;
		}
	}

	notificationState.update((s) => ({
		...s,
		initialized: true,
		permission,
		optedOut,
		isPushSubscribed: subscribed,
		vapidEnabled: nextVapidEnabled,
		vapidPublicKey: nextVapidKey,
		statusMessage: nextStatus
	}));

	return permission;
}

/**
 * Requests browser Notification permission and registers Web Push (VAPID) if available.
 * Falls back gracefully to browser/SSE notifications if VAPID is unconfigured on the server.
 */
export async function enableNotifications(): Promise<NotificationPermissionState> {
	if (!browser || !('Notification' in window)) {
		notificationState.update((s) => ({
			...s,
			initialized: true,
			permission: 'unsupported',
			statusMessage: 'Browser notifications are not supported in this view.'
		}));
		return 'unsupported';
	}

	writeOptOutFlag(false);
	notificationState.update((s) => ({ ...s, busy: true, optedOut: false, statusMessage: '' }));

	try {
		const perm = await Notification.requestPermission();
		notificationState.update((s) => ({ ...s, initialized: true, permission: perm }));

		if (perm !== 'granted') {
			notificationState.update((s) => ({
				...s,
				busy: false,
				statusMessage:
					perm === 'denied'
						? 'Browser notification permission is blocked.'
						: 'Notification permission dismissed.'
			}));
			return perm;
		}

		let vapidOn = get(notificationState).vapidEnabled;
		let vapidKey = get(notificationState).vapidPublicKey;
		if (!vapidKey) {
			try {
				const res = await api.getVapidKey();
				vapidOn = res.enabled;
				vapidKey = res.public_key;
				notificationState.update((s) => ({
					...s,
					vapidEnabled: vapidOn,
					vapidPublicKey: vapidKey
				}));
			} catch {
				// Ignore; fall back to SSE/browser notifications
			}
		}

		if (!('serviceWorker' in navigator) || !('PushManager' in window)) {
			notificationState.update((s) => ({
				...s,
				busy: false,
				statusMessage: 'Browser notifications enabled (live in-app SSE alerts active).'
			}));
			return perm;
		}

		if (!vapidOn || !vapidKey) {
			notificationState.update((s) => ({
				...s,
				busy: false,
				statusMessage: 'Notifications enabled! Live in-app SSE alerts active (VAPID optional).'
			}));
			return perm;
		}

		await subscribeAndSyncWebPush(vapidKey);

		notificationState.update((s) => ({
			...s,
			busy: false,
			isPushSubscribed: true,
			statusMessage: 'Web Push alerts enabled and synced for this device!'
		}));
		return perm;
	} catch (e) {
		notificationState.update((s) => ({
			...s,
			busy: false,
			isPushSubscribed: false,
			statusMessage: friendlyPushError(e)
		}));
		return get(notificationState).permission;
	}
}

/**
 * Unsubscribes from browser PushManager and removes the subscription from the backend.
 */
export async function disablePushSubscription(): Promise<void> {
	if (!browser) return;
	writeOptOutFlag(true);
	notificationState.update((s) => ({ ...s, busy: true, optedOut: true, statusMessage: '' }));

	try {
		if ('serviceWorker' in navigator && 'PushManager' in window) {
			const reg = await navigator.serviceWorker.getRegistration('/sw-push.js');
			const sub = await reg?.pushManager.getSubscription();
			if (sub) {
				await api.deletePushSubscription(sub.endpoint);
				await sub.unsubscribe();
			}
		}
		notificationState.update((s) => ({
			...s,
			busy: false,
			isPushSubscribed: false,
			statusMessage: 'Push notifications disabled.'
		}));
	} catch (e) {
		notificationState.update((s) => ({
			...s,
			busy: false,
			statusMessage: e instanceof Error ? e.message : 'Failed to disable push notifications'
		}));
	}
}

let activeEventSource: EventSource | null = null;
let activeStreamUrl: string | null = null;
let alertClearTimer: ReturnType<typeof setTimeout> | null = null;

export function dismissLiveAlert(): void {
	if (alertClearTimer) {
		clearTimeout(alertClearTimer);
		alertClearTimer = null;
	}
	notificationState.update((s) => ({ ...s, liveAlert: null }));
}

/**
 * Connects a single global authenticated SSE listener for gate/test notifications so any
 * open page surfaces incoming alerts and triggers a browser Notification fallback if Web Push isn't subscribed.
 */
export function syncGlobalAlertStream(streamUrl: string | null): void {
	if (!browser) return;
	if (!streamUrl) {
		if (activeEventSource) {
			activeEventSource.close();
			activeEventSource = null;
			activeStreamUrl = null;
		}
		return;
	}
	if (activeStreamUrl === streamUrl && activeEventSource) return;

	if (activeEventSource) {
		activeEventSource.close();
	}
	activeStreamUrl = streamUrl;
	const es = new EventSource(streamUrl);
	activeEventSource = es;

	for (const evtName of ['visitor_request', 'pass_decided', 'frequent_staff_entry', 'test_notification']) {
		es.addEventListener(evtName, (e: MessageEvent) => {
			try {
				const data = JSON.parse(e.data) as {
					event_id?: string;
					title?: string;
					body?: string;
					type?: string;
				};
				const title = data.title || 'Project X Gate Alert';
				const body = data.body || 'New gate notification received.';
				const id = data.event_id || `${evtName}-${Date.now()}`;

				notificationState.update((s) => ({
					...s,
					liveAlert: { id, title, body, type: data.type || evtName }
				}));
				if (alertClearTimer) clearTimeout(alertClearTimer);
				alertClearTimer = setTimeout(() => {
					notificationState.update((s) => (s.liveAlert?.id === id ? { ...s, liveAlert: null } : s));
				}, 8000);

				const state = get(notificationState);
				if ('Notification' in window && Notification.permission === 'granted' && !state.isPushSubscribed) {
					try {
						new Notification(title, { body, tag: id });
					} catch {
						// Some browsers disallow direct Notification() constructor; SW handles push when subscribed
					}
				}
			} catch {
				// Ignore malformed SSE event payloads
			}
		});
	}
}

/**
 * Triggers a backend Web Push (VAPID) + SSE test notification to the current user's subscriptions.
 */
export async function sendTestNotification(): Promise<void> {
	if (!browser) return;
	notificationState.update((s) => ({ ...s, busy: true, statusMessage: '' }));

	try {
		const res = await api.testPushNotification();
		const pushSummary = res.vapidEnabled
			? `Web Push: ${res.sent} sent${res.failed > 0 ? `, ${res.failed} failed` : ''}`
			: 'Web Push: VAPID disabled';
		const sseSummary = res.sseDelivered ? 'SSE: delivered' : 'SSE: inactive';
		notificationState.update((s) => ({
			...s,
			busy: false,
			statusMessage: `Test notification dispatched (${pushSummary} · ${sseSummary}).`
		}));
	} catch (e) {
		notificationState.update((s) => ({
			...s,
			busy: false,
			statusMessage: e instanceof Error ? e.message : 'Failed to send test notification'
		}));
	}
}
