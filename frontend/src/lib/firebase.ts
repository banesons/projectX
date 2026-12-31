import { browser } from '$app/environment';
import { env } from '$env/dynamic/public';
import { getApp, getApps, initializeApp, type FirebaseApp } from 'firebase/app';
import { getAnalytics, isSupported, logEvent, type Analytics } from 'firebase/analytics';
import { getId, getInstallations } from 'firebase/installations';
import {
	getMessaging,
	getToken,
	isSupported as isMessagingSupported,
	onMessage,
	type Messaging
} from 'firebase/messaging';
import { getPerformance, type FirebasePerformance } from 'firebase/performance';

let appInstance: FirebaseApp | null = null;
let analyticsInstance: Analytics | null = null;
let performanceInstance: FirebasePerformance | null = null;
let messagingInstance: Messaging | null = null;
let initPromise: Promise<void> | null = null;

export interface ForegroundFcmPayload {
	title?: string;
	body?: string;
	data?: Record<string, string>;
}

function readFirebaseConfig() {
	const apiKey = env.PUBLIC_FIREBASE_API_KEY?.trim() ?? '';
	const authDomain = env.PUBLIC_FIREBASE_AUTH_DOMAIN?.trim() ?? '';
	const projectId = env.PUBLIC_FIREBASE_PROJECT_ID?.trim() ?? '';
	const storageBucket = env.PUBLIC_FIREBASE_STORAGE_BUCKET?.trim() ?? '';
	const messagingSenderId = env.PUBLIC_FIREBASE_MESSAGING_SENDER_ID?.trim() ?? '';
	const appId = env.PUBLIC_FIREBASE_APP_ID?.trim() ?? '';
	const measurementId = env.PUBLIC_FIREBASE_MEASUREMENT_ID?.trim() ?? '';

	if (!apiKey || !projectId || !appId) {
		return null;
	}
	return {
		apiKey,
		authDomain,
		projectId,
		storageBucket,
		messagingSenderId,
		appId,
		measurementId
	};
}

/**
 * Initializes Firebase Analytics and Performance Monitoring strictly in the browser.
 * Safe under SSR, ad-blockers, private browsing, or missing env vars.
 */
export function initFirebase(): Promise<void> {
	if (!browser) {
		return Promise.resolve();
	}
	if (initPromise) {
		return initPromise;
	}

	initPromise = (async () => {
		const config = readFirebaseConfig();
		if (!config) {
			return;
		}

		try {
			appInstance = getApps().length > 0 ? getApp() : initializeApp(config);
		} catch {
			return;
		}

		try {
			if (!performanceInstance) {
				performanceInstance = getPerformance(appInstance);
			}
		} catch {
			// Performance monitoring unavailable (e.g. blocked or unsupported browser)
		}

		try {
			if (await isSupported()) {
				analyticsInstance = getAnalytics(appInstance);
			}
		} catch {
			// Analytics unavailable (ad-blocker or private browsing)
		}
	})();

	return initPromise;
}

/**
 * Logs a non-PII product telemetry event to Firebase Analytics.
 * No-ops gracefully when analytics is unavailable or disabled.
 */
export function trackEvent(
	name: string,
	params?: Record<string, string | number | boolean>
): void {
	if (!browser || !analyticsInstance) {
		return;
	}
	try {
		logEvent(analyticsInstance, name, params);
	} catch {
		// Never break product flows on telemetry failure
	}
}

/**
 * Returns the browser's Firebase Installation ID (FID) or null if unavailable/blocked.
 */
export async function getFirebaseInstallationId(): Promise<string | null> {
	if (!browser) {
		return null;
	}
	try {
		await initFirebase();
		if (!appInstance) {
			return null;
		}
		const installations = getInstallations(appInstance);
		return await getId(installations);
	} catch {
		return null;
	}
}

/**
 * Registers /firebase-messaging-sw.js under its dedicated push scope and returns
 * the FCM Web Push registration token when Notification permission is granted.
 */
export async function getFcmWebToken(): Promise<string | null> {
	if (!browser || !('Notification' in window) || !('serviceWorker' in navigator)) {
		return null;
	}
	if (Notification.permission !== 'granted') {
		return null;
	}
	const vapidKey = env.PUBLIC_FIREBASE_VAPID_KEY?.trim() ?? '';
	if (!vapidKey) {
		return null;
	}

	try {
		if (!(await isMessagingSupported())) {
			return null;
		}
		await initFirebase();
		if (!appInstance) {
			return null;
		}

		const serviceWorkerRegistration = await navigator.serviceWorker.register(
			'/firebase-messaging-sw.js',
			{ scope: '/firebase-cloud-messaging-push-scope' }
		);
		if (!serviceWorkerRegistration.active) {
			const worker = serviceWorkerRegistration.installing || serviceWorkerRegistration.waiting;
			if (worker) {
				await new Promise<void>((resolve) => {
					const onState = () => {
						if (worker.state === 'activated' || worker.state === 'redundant') {
							worker.removeEventListener('statechange', onState);
							resolve();
						}
					};
					worker.addEventListener('statechange', onState);
				});
			}
		}
		if (!messagingInstance) {
			messagingInstance = getMessaging(appInstance);
		}
		const token = await getToken(messagingInstance, {
			vapidKey,
			serviceWorkerRegistration
		});
		return token || null;
	} catch {
		return null;
	}
}

/**
 * Subscribes to foreground FCM messages and returns a synchronous unsubscribe callback.
 */
export function onForegroundFcmMessage(
	cb: (payload: ForegroundFcmPayload) => void
): () => void {
	if (!browser) {
		return () => {};
	}

	let cancelled = false;
	let innerUnsub: (() => void) | null = null;

	void (async () => {
		try {
			if (!(await isMessagingSupported())) {
				return;
			}
			await initFirebase();
			if (cancelled || !appInstance) {
				return;
			}
			if (!messagingInstance) {
				messagingInstance = getMessaging(appInstance);
			}
			innerUnsub = onMessage(messagingInstance, (payload) => {
				if (cancelled) return;
				cb({
					title: payload.notification?.title ?? payload.data?.title,
					body: payload.notification?.body ?? payload.data?.body,
					data: payload.data
				});
			});
		} catch {
			// Messaging unsupported or blocked
		}
	})();

	return () => {
		cancelled = true;
		innerUnsub?.();
	};
}
