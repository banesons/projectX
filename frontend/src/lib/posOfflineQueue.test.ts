import assert from 'node:assert/strict';
import test from 'node:test';
import {
	createMemoryOutboxStorage,
	PosOfflineOutbox,
	type PosOutboxItem
} from './posOfflineQueue.ts';

test('PosOfflineOutbox replays queued mutations strictly in FIFO order and preserves Idempotency-Key', async () => {
	const outbox = new PosOfflineOutbox(createMemoryOutboxStorage());
	const first = await outbox.enqueue({
		idempotencyKey: 'idem-ord-001',
		action: 'create_order',
		endpoint: '/api/v1/pos/orders',
		payload: { outlet_id: 'o1', items: [{ menu_item_id: 'm1', quantity: 1 }] },
		tenantId: 't1',
		outletId: 'o1',
		summary: 'New Dine-In Order (T1)',
		createdAt: '2026-12-27T08:00:00.000Z'
	});
	const second = await outbox.enqueue({
		idempotencyKey: 'idem-kot-002',
		action: 'add_kot',
		endpoint: '/api/v1/pos/orders/ord-1/kots',
		payload: { items: [{ menu_item_id: 'm2', quantity: 2 }] },
		tenantId: 't1',
		outletId: 'o1',
		summary: 'Add KOT to ORD-1',
		createdAt: '2026-12-27T08:00:01.000Z'
	});

	assert.equal(first.idempotency_key, 'idem-ord-001');
	assert.equal(second.idempotency_key, 'idem-kot-002');

	const replayed: Array<{ endpoint: string; key: string }> = [];
	const res = await outbox.flush(async (item: PosOutboxItem) => {
		replayed.push({ endpoint: item.endpoint, key: item.idempotency_key });
	}, 't1');

	assert.equal(res.synced, 2);
	assert.equal(res.stoppedOffline, false);
	assert.equal(res.remaining.length, 0);
	assert.deepEqual(replayed, [
		{ endpoint: '/api/v1/pos/orders', key: 'idem-ord-001' },
		{ endpoint: '/api/v1/pos/orders/ord-1/kots', key: 'idem-kot-002' }
	]);
});

test('PosOfflineOutbox halts on network drop and keeps original Idempotency-Key for next reconnect', async () => {
	const outbox = new PosOfflineOutbox(createMemoryOutboxStorage());
	await outbox.enqueue({
		idempotencyKey: 'idem-flaky-1',
		action: 'create_order',
		endpoint: '/api/v1/pos/orders',
		payload: { outlet_id: 'o1', items: [{ menu_item_id: 'm1', quantity: 1 }] },
		tenantId: 't1',
		outletId: 'o1',
		summary: 'Takeaway Order',
		createdAt: '2026-12-27T08:01:00.000Z'
	});
	await outbox.enqueue({
		idempotencyKey: 'idem-flaky-2',
		action: 'create_order',
		endpoint: '/api/v1/pos/orders',
		payload: { outlet_id: 'o1', items: [{ menu_item_id: 'm2', quantity: 1 }] },
		tenantId: 't1',
		outletId: 'o1',
		summary: 'Dine-In Order',
		createdAt: '2026-12-27T08:01:05.000Z'
	});

	let calls = 0;
	const firstTry = await outbox.flush(async () => {
		calls++;
		if (calls === 2) {
			throw new TypeError('Failed to fetch');
		}
	}, 't1');

	assert.equal(firstTry.synced, 1);
	assert.equal(firstTry.stoppedOffline, true);
	assert.equal(firstTry.remaining.length, 1);
	assert.equal(firstTry.remaining[0].idempotency_key, 'idem-flaky-2');

	const secondTryKeys: string[] = [];
	const secondTry = await outbox.flush(async (item) => {
		secondTryKeys.push(item.idempotency_key);
	}, 't1');
	assert.equal(secondTry.synced, 1);
	assert.deepEqual(secondTryKeys, ['idem-flaky-2']);
	assert.equal(secondTry.remaining.length, 0);
});

test('PosOfflineOutbox surfaces 4xx validation errors without discarding item', async () => {
	const outbox = new PosOfflineOutbox(createMemoryOutboxStorage());
	await outbox.enqueue({
		idempotencyKey: 'idem-bad-400',
		action: 'create_order',
		endpoint: '/api/v1/pos/orders',
		payload: { outlet_id: 'o1', items: [] },
		tenantId: 't1',
		outletId: 'o1',
		summary: 'Invalid Empty Order',
		createdAt: '2026-12-27T08:02:00.000Z'
	});

	const res = await outbox.flush(async () => {
		const err = Object.assign(new Error('at least one item is required'), { status: 400 });
		throw err;
	}, 't1');

	assert.equal(res.synced, 0);
	assert.equal(res.stoppedOffline, false);
	assert.equal(res.validationErrors.length, 1);
	assert.equal(res.validationErrors[0].message, 'at least one item is required');
	assert.equal(res.remaining.length, 1);
	assert.equal(res.remaining[0].last_error, 'at least one item is required');
});
