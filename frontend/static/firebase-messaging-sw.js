// Dedicated Service Worker for Firebase Cloud Messaging (FCM) Web Push
// Registered under /firebase-cloud-messaging-push-scope so it never collides with /sw-push.js.

self.addEventListener('push', (event) => {
	let title = 'Project X Notification';
	let body = '';
	let link = '/core';

	try {
		if (event.data) {
			const payload = event.data.json();
			title = payload?.notification?.title || payload?.data?.title || payload?.title || title;
			body = payload?.notification?.body || payload?.data?.body || payload?.body || '';
			link = payload?.fcmOptions?.link || payload?.notification?.click_action || payload?.data?.link || '/core';
		}
	} catch {
		// Fallback to raw text if payload isn't JSON
		if (event.data) {
			body = event.data.text();
		}
	}

	event.waitUntil(
		self.registration.showNotification(title, {
			body,
			tag: 'projectx-fcm-message',
			data: { link }
		})
	);
});

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	const targetUrl = event.notification?.data?.link || '/core';
	event.waitUntil(
		clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windowClients) => {
			for (const client of windowClients) {
				if ('focus' in client) {
					return client.focus();
				}
			}
			return clients.openWindow(targetUrl);
		})
	);
});
