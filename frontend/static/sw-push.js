self.addEventListener('push', (event) => {
	let data = { title: 'Project X Gate Alert', body: 'New visitor activity at your gate.' };
	try {
		if (event.data) {
			data = event.data.json();
		}
	} catch {
		// fallback to text
	}
	event.waitUntil(
		self.registration.showNotification(data.title || 'Project X Gate Alert', {
			body: data.body || '',
			tag: data.event_id || data.pass_id || 'gate-alert',
			data: data
		})
	);
});

self.addEventListener('notificationclick', (event) => {
	event.notification.close();
	event.waitUntil(clients.openWindow('/gate/resident'));
});
