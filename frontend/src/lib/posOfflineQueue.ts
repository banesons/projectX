export type PosOutboxAction = 'create_order' | 'add_kot';

export interface PosOutboxItem {
	id: string;
	idempotency_key: string;
	action: PosOutboxAction;
	endpoint: string;
	payload: Record<string, unknown>;
	tenant_id: string;
	outlet_id: string;
	summary: string;
	created_at: string;
	seq: number;
	last_error?: string | null;
}

export interface OutboxStorage {
	getAll(): Promise<PosOutboxItem[]>;
	put(item: PosOutboxItem): Promise<void>;
	remove(id: string): Promise<void>;
}

export interface OutboxHttpErrorLike {
	status: number;
	message: string;
}

export interface OutboxFlushResult {
	synced: number;
	stoppedOffline: boolean;
	validationErrors: Array<{ id: string; summary: string; message: string }>;
	remaining: PosOutboxItem[];
}

const DB_NAME = 'projectx_pos_outbox_db';
const STORE_NAME = 'outbox';
const LS_KEY = 'projectx_pos_outbox_v1';

export function isOfflineOrNetworkError(err: unknown): boolean {
	if (typeof navigator !== 'undefined' && navigator.onLine === false) {
		return true;
	}
	if (err instanceof TypeError) {
		return true;
	}
	if (err instanceof Error && /network|failed to fetch|load failed/i.test(err.message)) {
		return !('status' in err);
	}
	return false;
}

function sortFIFO(items: PosOutboxItem[]): PosOutboxItem[] {
	return [...items].sort((a, b) => {
		const tDiff = a.created_at.localeCompare(b.created_at);
		if (tDiff !== 0) return tDiff;
		return (a.seq ?? 0) - (b.seq ?? 0);
	});
}

export function createMemoryOutboxStorage(initial: PosOutboxItem[] = []): OutboxStorage {
	const map = new Map<string, PosOutboxItem>();
	for (const item of initial) {
		map.set(item.id, { ...item });
	}
	return {
		async getAll() {
			return sortFIFO(Array.from(map.values()));
		},
		async put(item) {
			map.set(item.id, { ...item });
		},
		async remove(id) {
			map.delete(id);
		}
	};
}

function createLocalStorageOutbox(): OutboxStorage {
	const readList = (): PosOutboxItem[] => {
		if (typeof localStorage === 'undefined') return [];
		try {
			const raw = localStorage.getItem(LS_KEY);
			if (!raw) return [];
			const parsed = JSON.parse(raw);
			return Array.isArray(parsed) ? parsed : [];
		} catch {
			return [];
		}
	};
	const writeList = (items: PosOutboxItem[]) => {
		if (typeof localStorage === 'undefined') return;
		localStorage.setItem(LS_KEY, JSON.stringify(items));
	};

	return {
		async getAll() {
			return sortFIFO(readList());
		},
		async put(item) {
			const list = readList().filter((x) => x.id !== item.id);
			list.push(item);
			writeList(sortFIFO(list));
		},
		async remove(id) {
			writeList(readList().filter((x) => x.id !== id));
		}
	};
}

function openOutboxDB(): Promise<IDBDatabase> {
	return new Promise((resolve, reject) => {
		if (typeof indexedDB === 'undefined') {
			reject(new Error('indexedDB unavailable'));
			return;
		}
		const req = indexedDB.open(DB_NAME, 1);
		req.onupgradeneeded = () => {
			const db = req.result;
			if (!db.objectStoreNames.contains(STORE_NAME)) {
				db.createObjectStore(STORE_NAME, { keyPath: 'id' });
			}
		};
		req.onsuccess = () => resolve(req.result);
		req.onerror = () => reject(req.error ?? new Error('failed to open outbox DB'));
	});
}

export function createBrowserOutboxStorage(): OutboxStorage {
	const lsFallback = createLocalStorageOutbox();

	const withIDB = async <T>(fn: (db: IDBDatabase) => Promise<T>, fallback: () => Promise<T>): Promise<T> => {
		try {
			const db = await openOutboxDB();
			try {
				return await fn(db);
			} finally {
				db.close();
			}
		} catch {
			return fallback();
		}
	};

	return {
		getAll: () =>
			withIDB(
				(db) =>
					new Promise<PosOutboxItem[]>((resolve, reject) => {
						const tx = db.transaction(STORE_NAME, 'readonly');
						const req = tx.objectStore(STORE_NAME).getAll();
						req.onsuccess = () => resolve(sortFIFO((req.result as PosOutboxItem[]) ?? []));
						req.onerror = () => reject(req.error);
					}),
				() => lsFallback.getAll()
			),
		put: (item) =>
			withIDB(
				(db) =>
					new Promise<void>((resolve, reject) => {
						const tx = db.transaction(STORE_NAME, 'readwrite');
						tx.objectStore(STORE_NAME).put(item);
						tx.oncomplete = () => resolve();
						tx.onerror = () => reject(tx.error);
					}),
				() => lsFallback.put(item)
			),
		remove: (id) =>
			withIDB(
				(db) =>
					new Promise<void>((resolve, reject) => {
						const tx = db.transaction(STORE_NAME, 'readwrite');
						tx.objectStore(STORE_NAME).delete(id);
						tx.oncomplete = () => resolve();
						tx.onerror = () => reject(tx.error);
					}),
				() => lsFallback.remove(id)
			)
	};
}

export class PosOfflineOutbox {
	private storage: OutboxStorage;
	private seqCounter = 0;

	constructor(storage: OutboxStorage = createBrowserOutboxStorage()) {
		this.storage = storage;
	}

	async list(tenantId?: string): Promise<PosOutboxItem[]> {
		const all = await this.storage.getAll();
		if (!tenantId) return all;
		return all.filter((item) => item.tenant_id === tenantId);
	}

	async enqueue(input: {
		idempotencyKey?: string;
		action: PosOutboxAction;
		endpoint: string;
		payload: Record<string, unknown>;
		tenantId: string;
		outletId: string;
		summary: string;
		createdAt?: string;
	}): Promise<PosOutboxItem> {
		const key = (input.idempotencyKey || '').trim() || crypto.randomUUID();
		const item: PosOutboxItem = {
			id: key,
			idempotency_key: key,
			action: input.action,
			endpoint: input.endpoint,
			payload: input.payload,
			tenant_id: input.tenantId,
			outlet_id: input.outletId,
			summary: input.summary,
			created_at: input.createdAt ?? new Date().toISOString(),
			seq: ++this.seqCounter,
			last_error: null
		};
		await this.storage.put(item);
		return item;
	}

	async remove(id: string): Promise<void> {
		await this.storage.remove(id);
	}

	async flush(
		sender: (item: PosOutboxItem) => Promise<void>,
		tenantId?: string
	): Promise<OutboxFlushResult> {
		const queue = await this.list(tenantId);
		let synced = 0;
		let stoppedOffline = false;
		const validationErrors: Array<{ id: string; summary: string; message: string }> = [];

		for (const item of queue) {
			try {
				await sender(item);
				await this.storage.remove(item.id);
				synced++;
			} catch (err) {
				if (isOfflineOrNetworkError(err)) {
					stoppedOffline = true;
					break;
				}
				const httpErr = err as Partial<OutboxHttpErrorLike>;
				const msg =
					typeof httpErr?.message === 'string' && httpErr.message
						? httpErr.message
						: 'Sync failed';
				await this.storage.put({ ...item, last_error: msg });
				validationErrors.push({ id: item.id, summary: item.summary, message: msg });
				// If a 5xx server transient error occurred, stop FIFO queue to avoid out-of-order replays
				if (typeof httpErr?.status === 'number' && httpErr.status >= 500) {
					break;
				}
			}
		}

		const remaining = await this.list(tenantId);
		return { synced, stoppedOffline, validationErrors, remaining };
	}
}

export const posOutbox = new PosOfflineOutbox();
