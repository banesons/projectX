<script lang="ts">
	import { browser } from '$app/environment';
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type {
		KOT,
		MenuCategory,
		MenuItem,
		MenuItemVariant,
		ModifierOption,
		Order,
		Outlet,
		PosTable
	} from '$lib/api/types';
	import ThermalReceipt from '$lib/components/ThermalReceipt.svelte';
	import { Badge, Button, Card, Input, Modal, PageHeader, PageSkeleton, Select } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import { formatPaise, parseRupeesToPaise } from '$lib/money';
	import { isOfflineOrNetworkError, posOutbox, type PosOutboxItem } from '$lib/posOfflineQueue';
	import { activeTenant } from '$lib/stores/session';

	interface CartLine {
		line_key: string;
		menu_item_id: string;
		name: string;
		price_paise: number;
		quantity: number;
		variant_code?: string | null;
		modifier_codes?: string[];
	}

	interface DraftCart {
		outletId: string;
		orderType: string;
		tableId: string;
		tableLabel: string;
		customerName: string;
		customerMobile: string;
		discountRupees: string;
		notes: string;
		idempotencyKey: string;
		items: CartLine[];
	}

	const DRAFT_KEY_PREFIX = 'projectx_pos_draft_';

	let outlets = $state<Outlet[]>([]);
	let selectedOutletId = $state('');
	let categories = $state<MenuCategory[]>([]);
	let menuItems = $state<MenuItem[]>([]);
	let tables = $state<PosTable[]>([]);
	let activeCategoryId = $state('');
	let orders = $state<Order[]>([]);
	let selectedOrder = $state<Order | null>(null);
	let printKot = $state<KOT | null>(null);
	let printWidth = $state<'58mm' | '80mm'>('80mm');

	let orderType = $state('dine_in');
	let selectedTableId = $state('');
	let tableLabel = $state('T-01');
	let customerName = $state('');
	let customerMobile = $state('');
	let discountRupees = $state('0');
	let notes = $state('');
	let cart = $state<CartLine[]>([]);
	let draftIdempotencyKey = $state(browser ? crypto.randomUUID() : '');
	let draftRestored = $state(false);

	// Customize Variant / Modifier Modal
	let customItem = $state<MenuItem | null>(null);
	let customVariantCode = $state<string>('');
	let customModCodes = $state<string[]>([]);
	let customNote = $state('');

	// Bill settlement inputs
	let payMethod = $state('upi');
	let payRef = $state('');

	let busy = $state(false);
	let loadingDesk = $state(false);
	let loadedTenantId = $state('');
	let statusMsg = $state<string | null>(null);
	let errorMsg = $state<string | null>(null);
	let isOnline = $state(browser ? navigator.onLine : true);
	let outboxItems = $state<PosOutboxItem[]>([]);
	let syncingOutbox = $state(false);
	let outboxError = $state<string | null>(null);

	let tablesBySection = $derived.by(() => {
		const groups = new Map<string, PosTable[]>();
		for (const t of tables) {
			if (!t.is_active) continue;
			const sec = t.floor_section || 'Main Hall';
			const arr = groups.get(sec) ?? [];
			arr.push(t);
			groups.set(sec, arr);
		}
		return Array.from(groups.entries());
	});

	function tableElapsed(iso?: string | null): string {
		if (!iso) return '';
		const mins = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 60000));
		if (mins < 60) return `${mins}m`;
		return `${Math.floor(mins / 60)}h ${mins % 60}m`;
	}

	function draftStorageKey(): string {
		return `${DRAFT_KEY_PREFIX}${$activeTenant?.tenant_id ?? 'none'}_${selectedOutletId || 'default'}`;
	}

	function saveDraft() {
		if (!browser || !$activeTenant || !selectedOutletId) return;
		const payload: DraftCart = {
			outletId: selectedOutletId,
			orderType,
			tableId: selectedTableId,
			tableLabel,
			customerName,
			customerMobile,
			discountRupees,
			notes,
			idempotencyKey: draftIdempotencyKey || crypto.randomUUID(),
			items: cart
		};
		localStorage.setItem(draftStorageKey(), JSON.stringify(payload));
	}

	function restoreDraft() {
		if (!browser || !$activeTenant || !selectedOutletId) return;
		const raw = localStorage.getItem(draftStorageKey());
		if (!raw) {
			draftRestored = false;
			return;
		}
		try {
			const d = JSON.parse(raw) as DraftCart;
			if (d.items && d.items.length > 0) {
				orderType = d.orderType;
				selectedTableId = d.tableId ?? '';
				tableLabel = d.tableLabel;
				customerName = d.customerName;
				customerMobile = d.customerMobile;
				discountRupees = d.discountRupees;
				notes = d.notes;
				cart = d.items.map((it) => ({
					...it,
					line_key: it.line_key || it.menu_item_id
				}));
				draftIdempotencyKey = d.idempotencyKey || crypto.randomUUID();
				draftRestored = true;
			}
		} catch {
			// ignore corrupt draft
		}
	}

	function clearDraft() {
		cart = [];
		notes = '';
		discountRupees = '0';
		draftIdempotencyKey = browser ? crypto.randomUUID() : '';
		draftRestored = false;
		if (browser && $activeTenant && selectedOutletId) {
			localStorage.removeItem(draftStorageKey());
		}
	}

	async function loadDesk() {
		if (!$activeTenant) return;
		loadingDesk = true;
		errorMsg = null;
		try {
			outlets = await api.listOutlets();
			if (!selectedOutletId && outlets.length > 0) {
				selectedOutletId = outlets[0].outlet_id;
			}
			if (selectedOutletId) {
				const [cats, items, ords, tbls] = await Promise.all([
					api.listMenuCategories(selectedOutletId),
					api.listMenuItems(selectedOutletId),
					api.listOrders(selectedOutletId),
					api.listTables(selectedOutletId).catch(() => [] as PosTable[])
				]);
				categories = cats;
				menuItems = items;
				orders = ords;
				tables = tbls;
				restoreDraft();
			} else {
				categories = [];
				menuItems = [];
				orders = [];
				tables = [];
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Failed to load POS desk';
		} finally {
			loadingDesk = false;
		}
	}

	async function refreshOutbox() {
		if (!browser || !$activeTenant) {
			outboxItems = [];
			return;
		}
		outboxItems = await posOutbox.list($activeTenant.tenant_id);
	}

	async function syncOutbox() {
		if (!browser || syncingOutbox || !$activeTenant) return;
		const queued = await posOutbox.list($activeTenant.tenant_id);
		outboxItems = queued;
		if (queued.length === 0) return;

		syncingOutbox = true;
		outboxError = null;
		try {
			const res = await posOutbox.flush(async (item) => {
				await api.sendOutboxMutation(item.endpoint, item.payload, item.idempotency_key);
			}, $activeTenant.tenant_id);
			outboxItems = res.remaining;
			if (res.validationErrors.length > 0) {
				outboxError = res.validationErrors.map((e) => `${e.summary}: ${e.message}`).join(' · ');
			}
			if (res.synced > 0) {
				statusMsg = `Synced ${res.synced} offline order(s) to the server.`;
				await loadDesk();
			}
		} finally {
			syncingOutbox = false;
		}
	}

	async function discardOutboxItem(id: string) {
		await posOutbox.remove(id);
		outboxError = null;
		await refreshOutbox();
	}

	onMount(() => {
		isOnline = navigator.onLine;
		const handleOnline = () => {
			isOnline = true;
			void syncOutbox();
		};
		const handleOffline = () => {
			isOnline = false;
		};
		window.addEventListener('online', handleOnline);
		window.addEventListener('offline', handleOffline);

		return () => {
			window.removeEventListener('online', handleOnline);
			window.removeEventListener('offline', handleOffline);
		};
	});

	$effect(() => {
		const tid = $activeTenant?.tenant_id ?? '';
		if (!tid) {
			loadedTenantId = '';
			selectedOutletId = '';
			outlets = [];
			categories = [];
			menuItems = [];
			orders = [];
			tables = [];
			selectedOrder = null;
			return;
		}
		if (tid !== loadedTenantId) {
			loadedTenantId = tid;
			selectedOutletId = '';
			selectedOrder = null;
			void loadDesk();
			void refreshOutbox().then(() => {
				if (browser && navigator.onLine) {
					void syncOutbox();
				}
			});
		}
	});

	let filteredItems = $derived(
		activeCategoryId ? menuItems.filter((m) => m.category_id === activeCategoryId) : menuItems
	);

	// Preview integer-paise subtotal only (authoritative tax & total come from Go API)
	let cartPreviewSubtotalPaise = $derived(
		cart.reduce((acc, it) => acc + it.price_paise * it.quantity, 0)
	);

	let customPreviewPaise = $derived.by(() => {
		if (!customItem) return 0;
		let base = customItem.price_paise;
		if (customVariantCode && customItem.variants) {
			const v = customItem.variants.find((x) => x.code === customVariantCode);
			if (v) base = v.price_paise;
		}
		let delta = 0;
		if (customItem.modifier_groups) {
			for (const g of customItem.modifier_groups) {
				for (const opt of g.options) {
					if (customModCodes.includes(opt.code)) {
						delta += opt.price_delta_paise;
					}
				}
			}
		}
		return base + delta;
	});

	function handleMenuTileClick(item: MenuItem) {
		const hasVariants = (item.variants?.length ?? 0) > 0;
		const hasModifiers = (item.modifier_groups?.length ?? 0) > 0;
		if (!hasVariants && !hasModifiers) {
			pushCartLine({
				line_key: item.item_id,
				menu_item_id: item.item_id,
				name: item.name,
				price_paise: item.price_paise,
				quantity: 1
			});
			return;
		}
		customItem = item;
		customVariantCode = item.variants?.[0]?.code ?? '';
		customModCodes = [];
		customNote = '';
	}

	function toggleCustomModifier(code: string, groupMax: number, groupOptions: ModifierOption[]) {
		if (customModCodes.includes(code)) {
			customModCodes = customModCodes.filter((c) => c !== code);
			return;
		}
		if (groupMax > 0) {
			const groupCodes = new Set(groupOptions.map((o) => o.code));
			const currentInGroup = customModCodes.filter((c) => groupCodes.has(c)).length;
			if (currentInGroup >= groupMax) {
				errorMsg = `You can select at most ${groupMax} option(s) in this group.`;
				return;
			}
		}
		customModCodes = [...customModCodes, code];
	}

	function confirmCustomizeItem(e: Event) {
		e.preventDefault();
		if (!customItem) return;
		const item = customItem;
		let label = item.name;
		let selectedVar: MenuItemVariant | undefined;
		if (customVariantCode && item.variants) {
			selectedVar = item.variants.find((v) => v.code === customVariantCode);
			if (selectedVar) label += ` (${selectedVar.label})`;
		}
		const modLabels: string[] = [];
		const sortedMods = [...customModCodes].sort();
		if (item.modifier_groups) {
			for (const g of item.modifier_groups) {
				for (const opt of g.options) {
					if (sortedMods.includes(opt.code)) {
						modLabels.push(opt.label);
					}
				}
			}
		}
		if (modLabels.length > 0) {
			label += ` + ${modLabels.join(' + ')}`;
		}
		const key = `${item.item_id}|${customVariantCode}|${sortedMods.join(',')}`;
		pushCartLine({
			line_key: key,
			menu_item_id: item.item_id,
			name: label,
			price_paise: customPreviewPaise,
			quantity: 1,
			variant_code: customVariantCode || null,
			modifier_codes: sortedMods
		});
		customItem = null;
	}

	function pushCartLine(line: CartLine) {
		const idx = cart.findIndex((c) => c.line_key === line.line_key);
		if (idx >= 0) {
			cart[idx] = { ...cart[idx], quantity: cart[idx].quantity + 1 };
		} else {
			cart = [...cart, line];
		}
		saveDraft();
	}

	function adjustQty(lineKey: string, delta: number) {
		cart = cart
			.map((c) => (c.line_key === lineKey ? { ...c, quantity: c.quantity + delta } : c))
			.filter((c) => c.quantity > 0);
		saveDraft();
	}

	function selectFloorTable(tbl: PosTable) {
		errorMsg = null;
		statusMsg = null;
		orderType = 'dine_in';
		selectedTableId = tbl.table_id;
		tableLabel = tbl.table_code;
		if (tbl.active_order_id) {
			void inspectOrder(tbl.active_order_id);
		} else {
			selectedOrder = null;
		}
		saveDraft();
	}

	async function fireOrderAndKOT(e: Event) {
		e.preventDefault();
		if (!selectedOutletId || cart.length === 0 || !$activeTenant) return;
		busy = true;
		errorMsg = null;
		statusMsg = null;
		saveDraft();
		const idemKey = draftIdempotencyKey || (browser ? crypto.randomUUID() : '');
		const isAddKot = Boolean(selectedOrder && selectedOrder.status !== 'billed' && selectedOrder.status !== 'cancelled');
		const mappedItems = cart.map((c) => ({
			menu_item_id: c.menu_item_id,
			quantity: c.quantity,
			variant_code: c.variant_code || null,
			modifier_codes: c.modifier_codes ?? []
		}));

		try {
			const discountPaise = parseRupeesToPaise(discountRupees || '0');
			if (isAddKot && selectedOrder) {
				const kotPayload = {
					notes: notes || undefined,
					items: mappedItems
				};
				if (browser && !navigator.onLine) {
					await posOutbox.enqueue({
						idempotencyKey: idemKey,
						action: 'add_kot',
						endpoint: `/api/v1/pos/orders/${selectedOrder.order_id}/kots`,
						payload: kotPayload,
						tenantId: $activeTenant.tenant_id,
						outletId: selectedOutletId,
						summary: `Add KOT to ${selectedOrder.order_number} (${cart.length} item${cart.length === 1 ? '' : 's'})`
					});
					clearDraft();
					await refreshOutbox();
					isOnline = false;
					statusMsg = `Offline Mode — queued KOT for ${selectedOrder.order_number} (auto-syncs on reconnect).`;
					return;
				}
				const res = await api.addKOT(selectedOrder.order_id, kotPayload, idemKey);
				clearDraft();
				selectedOrder = await api.getOrder(res.order.order_id);
				printKot = res.kot;
				const [ords, tbls] = await Promise.all([
					api.listOrders(selectedOutletId),
					api.listTables(selectedOutletId).catch(() => [] as PosTable[])
				]);
				orders = ords;
				tables = tbls;
				trackEvent('pos_kot_fired', { order_type: selectedOrder.order_type, item_count: mappedItems.length });
				statusMsg = `Added KOT ${res.kot.kot_number} to ${res.order.order_number}.`;
			} else {
				const orderPayload = {
					outlet_id: selectedOutletId,
					order_type: orderType,
					table_id: orderType === 'dine_in' && selectedTableId ? selectedTableId : null,
					table_label: orderType === 'dine_in' ? tableLabel : null,
					customer_name: customerName || null,
					customer_mobile: customerMobile || null,
					discount_paise: discountPaise,
					notes: notes || null,
					items: mappedItems
				};
				const orderSummary =
					orderType === 'dine_in' && tableLabel
						? `New Dine-In Order (${tableLabel})`
						: `New ${orderType} Order`;
				if (browser && !navigator.onLine) {
					await posOutbox.enqueue({
						idempotencyKey: idemKey,
						action: 'create_order',
						endpoint: '/api/v1/pos/orders',
						payload: orderPayload,
						tenantId: $activeTenant.tenant_id,
						outletId: selectedOutletId,
						summary: `${orderSummary} (${cart.length} item${cart.length === 1 ? '' : 's'})`
					});
					clearDraft();
					await refreshOutbox();
					isOnline = false;
					statusMsg = `Offline Mode — queued ${orderSummary} (auto-syncs on reconnect).`;
					return;
				}
				const created = await api.createOrder(orderPayload, idemKey);
				clearDraft();
				selectedOrder = created;
				printKot = created.kots?.[0] ?? null;
				const [ords, tbls] = await Promise.all([
					api.listOrders(selectedOutletId),
					api.listTables(selectedOutletId).catch(() => [] as PosTable[])
				]);
				orders = ords;
				tables = tbls;
				trackEvent('pos_kot_fired', {
					order_type: orderType,
					item_count: created.items?.length ?? 0
				});
				statusMsg = `Order ${created.order_number} & KOT fired.`;
			}
		} catch (e) {
			if (isOfflineOrNetworkError(e)) {
				const discountPaise = parseRupeesToPaise(discountRupees || '0');
				if (isAddKot && selectedOrder) {
					await posOutbox.enqueue({
						idempotencyKey: idemKey,
						action: 'add_kot',
						endpoint: `/api/v1/pos/orders/${selectedOrder.order_id}/kots`,
						payload: { notes: notes || undefined, items: mappedItems },
						tenantId: $activeTenant.tenant_id,
						outletId: selectedOutletId,
						summary: `Add KOT to ${selectedOrder.order_number} (${cart.length} item${cart.length === 1 ? '' : 's'})`
					});
				} else {
					await posOutbox.enqueue({
						idempotencyKey: idemKey,
						action: 'create_order',
						endpoint: '/api/v1/pos/orders',
						payload: {
							outlet_id: selectedOutletId,
							order_type: orderType,
							table_id: orderType === 'dine_in' && selectedTableId ? selectedTableId : null,
							table_label: orderType === 'dine_in' ? tableLabel : null,
							customer_name: customerName || null,
							customer_mobile: customerMobile || null,
							discount_paise: discountPaise,
							notes: notes || null,
							items: mappedItems
						},
						tenantId: $activeTenant.tenant_id,
						outletId: selectedOutletId,
						summary:
							(orderType === 'dine_in' && tableLabel
								? `New Dine-In Order (${tableLabel})`
								: `New ${orderType} Order`) + ` (${cart.length} item${cart.length === 1 ? '' : 's'})`
					});
				}
				clearDraft();
				await refreshOutbox();
				statusMsg = 'Network unreachable — order queued in offline outbox with Idempotency-Key for auto-sync.';
			} else {
				errorMsg = `${e instanceof Error ? e.message : 'Order failed'} (Draft & Idempotency-Key preserved for safe retry)`;
			}
		} finally {
			busy = false;
		}
	}

	async function inspectOrder(orderId: string) {
		errorMsg = null;
		try {
			selectedOrder = await api.getOrder(orderId);
			printKot = selectedOrder.kots?.[selectedOrder.kots.length - 1] ?? null;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Failed to load order';
		}
	}

	async function setKotStatus(kotId: string, status: string) {
		errorMsg = null;
		try {
			await api.updateKOTStatus(kotId, status);
			if (selectedOrder) {
				selectedOrder = await api.getOrder(selectedOrder.order_id);
			}
			if (selectedOutletId) {
				tables = await api.listTables(selectedOutletId).catch(() => tables);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Failed to update KOT';
		}
	}

	async function finalizeBill() {
		if (!selectedOrder) return;
		busy = true;
		errorMsg = null;
		statusMsg = null;
		try {
			const inv = await api.createInvoice({
				outlet_id: selectedOrder.outlet_id,
				order_id: selectedOrder.order_id,
				customer_name: selectedOrder.customer_name || 'Walk-in Customer',
				customer_mobile: selectedOrder.customer_mobile || null,
				payments: [
					{
						payment_method: payMethod,
						amount_paise: selectedOrder.total_paise,
						reference_number: payRef || undefined
					}
				]
			});
			selectedOrder = await api.getOrder(selectedOrder.order_id);
			const [ords, tbls] = await Promise.all([
				api.listOrders(selectedOutletId),
				api.listTables(selectedOutletId).catch(() => [] as PosTable[])
			]);
			orders = ords;
			tables = tbls;
			selectedTableId = '';
			trackEvent('pos_invoice_finalized', {
				total_paise: inv.total_paise,
				payment_method: payMethod
			});
			trackEvent('pos_payment_recorded', {
				payment_method: payMethod,
				amount_paise: inv.total_paise
			});
			statusMsg = `Invoice ${inv.invoice_number} finalized (${formatPaise(inv.total_paise)}). View in Invoices & Print.`;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Billing failed';
		} finally {
			busy = false;
		}
	}
</script>

<div class="min-w-0 space-y-5">
	<div class="no-print">
		<PageHeader eyebrow={t('pos.eyebrow')} title={t('pos.title')} subtitle={t('pos.subtitle')}>
			{#snippet actions()}
				<div class="w-44">
					<Select bind:value={selectedOutletId} onchange={() => void loadDesk()} options={outlets.map((o) => ({ value: o.outlet_id, label: o.name }))} />
				</div>
				<Button href="/pos/invoices" variant="primary" size="md">
					{t('nav.invoicesAndPrint')}
				</Button>
			{/snippet}
		</PageHeader>
	</div>

	{#if statusMsg}
		<Card padding="default" class="no-print border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-ok)]">{statusMsg}</p>
		</Card>
	{/if}
	{#if loadingDesk && outlets.length === 0}
		<PageSkeleton variant="desk" />
	{/if}

	{#if errorMsg}
		<Card padding="default" class="no-print border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}
	{#if draftRestored}
		<Card padding="default" class="no-print flex flex-wrap items-center justify-between gap-2 border-[#f7d9a8] bg-[var(--dls-warn-soft)] text-[12px]">
			<span class="text-[var(--dls-warn)]">
				{t('pos.draftRecovered', { key: draftIdempotencyKey })}
			</span>
			<Button variant="ghost" size="sm" onclick={clearDraft}>{t('pos.discardDraft')}</Button>
		</Card>
	{/if}
	{#if !isOnline || outboxItems.length > 0}
		<Card padding="default" class="no-print space-y-2 border-[#f7d9a8] bg-[var(--dls-warn-soft)] text-[12px]">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<span class="font-semibold text-[var(--dls-warn)]">
					{outboxItems.length > 0
						? t('pos.offlineQueuedBanner', { count: outboxItems.length })
						: t('pos.offlineReadyBanner')}
				</span>
				{#if outboxItems.length > 0}
					<Button
						variant="primary"
						size="sm"
						disabled={syncingOutbox || !isOnline}
						onclick={() => void syncOutbox()}
					>
						{syncingOutbox ? t('pos.syncing') : t('pos.syncNow')}
					</Button>
				{/if}
			</div>
			{#if outboxError}
				<div class="rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] px-3 py-1.5 font-medium text-[var(--dls-danger)]">
					{outboxError}
				</div>
			{/if}
			{#if outboxItems.length > 0}
				<div class="space-y-1">
					{#each outboxItems as q (q.id)}
						<div class="flex flex-wrap items-center justify-between gap-2 rounded-none border border-[#f7d9a8] bg-white px-2.5 py-1.5">
							<div class="min-w-0">
								<span class="font-semibold text-[var(--dls-ink-primary)]">{q.summary}</span>
								<span class="ml-2 font-mono text-[10px] text-[var(--dls-ink-muted)]">
									{q.idempotency_key.slice(0, 8)}
								</span>
								{#if q.last_error}
									<span class="ml-2 font-semibold text-[var(--dls-danger)]">{q.last_error}</span>
								{/if}
							</div>
							<Button variant="ghost" size="sm" onclick={() => void discardOutboxItem(q.id)}>
								{t('pos.discard')}
							</Button>
						</div>
					{/each}
				</div>
			{/if}
		</Card>
	{/if}

	<!-- Floor & Tables Live Strip -->
	{#if tablesBySection.length > 0}
		<Card padding="default" class="no-print space-y-3">
			<div class="flex flex-wrap items-center justify-between gap-2">
				<div class="flex flex-wrap items-center gap-3">
					<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.floorTablesTitle')}</h2>
					<div class="flex flex-wrap items-center gap-1.5">
						<Badge tone="ok" dot>{t('pos.statusFree')}</Badge>
						<Badge tone="warn" dot>{t('pos.statusOccupied')}</Badge>
						<Badge tone="accent" dot>{t('pos.statusReady')}</Badge>
					</div>
				</div>
				<Button href="/pos/setup" variant="ghost" size="sm">{t('pos.manageTables')}</Button>
			</div>

			<div class="space-y-3">
				{#each tablesBySection as [sectionName, sectionTables]}
					<div class="space-y-1.5">
						<p class="dls-eyebrow">{sectionName}</p>
						<div class="grid grid-cols-3 gap-2 sm:grid-cols-5 lg:grid-cols-8">
							{#each sectionTables as tbl (tbl.table_id)}
								<button
									type="button"
									onclick={() => selectFloorTable(tbl)}
									class="tile-interactive rounded-none border p-2.5 text-left transition-colors {selectedTableId === tbl.table_id ? 'ring-2 ring-[var(--dls-ink-primary)]' : ''} {tbl.occupancy_status === 'ready'
										? 'border-[#f8cdb9] bg-[var(--dls-accent-soft)] text-[var(--dls-accent)]'
										: tbl.occupancy_status === 'occupied'
											? 'border-[#f7d9a8] bg-[var(--dls-warn-soft)] text-[var(--dls-warn)]'
											: 'border-[#b6e2d3] bg-[var(--dls-ok-soft)] text-[var(--dls-ok)]'}"
								>
									<div class="flex items-center justify-between gap-1">
										<span class="font-mono text-[13px] font-bold">{tbl.table_code}</span>
										<span class="text-[10px] opacity-80">
											{t('pos.tableCapacitySuffix', { cap: tbl.capacity })}
										</span>
									</div>
									{#if tbl.active_order_id}
										<p class="mt-1 font-mono text-[12px] font-bold tabular-nums">
											{formatPaise(tbl.running_total_paise)}
										</p>
										<p class="text-[10px] tabular-nums opacity-85">
											{tbl.occupancy_status === 'ready' ? t('pos.statusReady') : tableElapsed(tbl.occupied_since)}
										</p>
									{:else}
										<p class="mt-1 text-[11px] font-semibold">{t('pos.statusFree')}</p>
									{/if}
								</button>
							{/each}
						</div>
					</div>
				{/each}
			</div>
		</Card>
	{/if}

	<div class="no-print grid gap-5 lg:grid-cols-12">
		<!-- Menu Grid -->
		<Card padding="default" class="lg:col-span-5 space-y-3">
			<div class="flex flex-wrap gap-1.5">
				<Button
					variant={activeCategoryId === '' ? 'primary' : 'secondary'}
					size="sm"
					onclick={() => (activeCategoryId = '')}
				>
					{t('common.all')}
				</Button>
				{#each categories as c (c.category_id)}
					<Button
						variant={activeCategoryId === c.category_id ? 'primary' : 'secondary'}
						size="sm"
						onclick={() => (activeCategoryId = c.category_id)}
					>
						{c.name}
					</Button>
				{/each}
			</div>

			<div class="grid max-h-[500px] grid-cols-2 gap-2 overflow-y-auto pr-0.5">
				{#each filteredItems as it (it.item_id)}
					<button
						type="button"
						disabled={!it.is_available}
						onclick={() => handleMenuTileClick(it)}
						class="tile-interactive rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-3 text-left transition-colors hover:border-[var(--dls-border-strong)] disabled:opacity-40"
					>
						<div class="flex items-start justify-between gap-2">
							<span class="text-[13px] font-semibold leading-snug text-[var(--dls-ink-primary)]">
								{it.name}
							</span>
							<span
								class="mt-0.5 flex h-3 w-3 shrink-0 items-center justify-center rounded-[3px] border {it.is_veg
									? 'border-[var(--dls-ok)]'
									: 'border-[var(--dls-danger)]'}"
							>
								<span
									class="h-1.5 w-1.5 rounded-none {it.is_veg ? 'bg-[var(--dls-ok)]' : 'bg-[var(--dls-danger)]'}"
								></span>
							</span>
						</div>
						<div class="mt-2 flex items-center justify-between text-[11px] tabular-nums">
							<span class="font-mono font-bold text-[var(--dls-accent)]">{formatPaise(it.price_paise)}</span>
							<span class="text-[var(--dls-ink-muted)]">
								{(it.variants?.length ?? 0) > 0 || (it.modifier_groups?.length ?? 0) > 0
									? `${t('pos.customizableBadge')} · `
									: ''}{(it.tax_rate_bps / 100).toFixed(0)}% GST
							</span>
						</div>
					</button>
				{:else}
					<p class="col-span-2 dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">
						{t('pos.noMenuItems')}
					</p>
				{/each}
			</div>
		</Card>

		<!-- Draft Cart & Fire KOT -->
		<Card padding="default" class="lg:col-span-4 space-y-3">
			<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.currentTicketTitle')}</h2>
			<form onsubmit={fireOrderAndKOT} class="space-y-3 text-[13px]">
				<div class="grid grid-cols-2 gap-2">
					<Select bind:value={orderType} onchange={saveDraft} options={[{ value: 'dine_in', label: t('pos.dineIn') }, { value: 'takeaway', label: t('pos.takeaway') }, { value: 'delivery', label: t('pos.delivery') }]} />
					{#if orderType === 'dine_in'}
						<Input bind:value={tableLabel} oninput={saveDraft} placeholder={t('pos.tableLabelPlaceholder')} mono />
					{/if}
				</div>
				<div class="grid grid-cols-2 gap-2">
					<Input bind:value={customerName} oninput={saveDraft} placeholder={t('pos.customerNamePlaceholder')} />
					<Input bind:value={customerMobile} oninput={saveDraft} placeholder={t('pos.customerMobilePlaceholder')} />
				</div>

				<div class="max-h-52 divide-y divide-[var(--dls-border)] overflow-y-auto border-y border-[var(--dls-border)]">
					{#each cart as c (c.line_key)}
						<div class="flex items-center justify-between gap-2 py-2">
							<div class="min-w-0">
								<p class="truncate font-medium text-[var(--dls-ink-primary)]">{c.name}</p>
								<p class="text-[11px] text-[var(--dls-ink-muted)] tabular-nums">
									{formatPaise(c.price_paise)} {t('pos.eachSuffix')}
								</p>
							</div>
							<div class="flex items-center gap-1.5">
								<button
									type="button"
									onclick={() => adjustQty(c.line_key, -1)}
									class="btn-tactile h-7 w-7 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] font-bold text-[var(--dls-ink-primary)] hover:bg-[var(--dls-border)]"
								>
									-
								</button>
								<span class="w-5 text-center font-mono text-[12px] font-bold tabular-nums">{c.quantity}</span>
								<button
									type="button"
									onclick={() => adjustQty(c.line_key, 1)}
									class="btn-tactile h-7 w-7 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] font-bold text-[var(--dls-ink-primary)] hover:bg-[var(--dls-border)]"
								>
									+
								</button>
							</div>
						</div>
					{:else}
						<p class="dls-body-sm py-8 text-center text-[var(--dls-ink-muted)]">{t('pos.emptyCartHint')}</p>
					{/each}
				</div>

				<div class="grid grid-cols-2 items-center gap-2">
					<span class="text-[12px] font-medium text-[var(--dls-ink-secondary)]">
						{t('pos.discountRupeesLabel')}
					</span>
					<Input bind:value={discountRupees} oninput={saveDraft} mono class="text-right" />
				</div>

				<div class="flex justify-between font-bold text-[var(--dls-ink-primary)] tabular-nums">
					<span>{t('pos.itemsSubtotalPreTax')}</span>
					<span class="font-mono">{formatPaise(cartPreviewSubtotalPaise)}</span>
				</div>

				<Button
					type="submit"
					variant="primary"
					class="w-full"
					disabled={busy || cart.length === 0}
				>
					{busy
						? t('pos.sending')
						: selectedOrder && selectedOrder.status !== 'billed' && selectedOrder.status !== 'cancelled'
							? t('pos.addKotAction', { order: selectedOrder.order_number })
							: t('pos.fireOrderKotAction')}
				</Button>
			</form>
		</Card>

		<!-- Active Orders & Settle -->
		<Card padding="default" class="lg:col-span-3 space-y-3">
			<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.recentOrdersTitle')}</h2>
			<div class="max-h-60 space-y-2 overflow-y-auto">
				{#each orders as o (o.order_id)}
					<button
						type="button"
						onclick={() => void inspectOrder(o.order_id)}
						class="tile-interactive w-full rounded-none border p-2.5 text-left text-[12px] {selectedOrder?.order_id === o.order_id
							? 'border-[var(--dls-ink-primary)] bg-[var(--dls-bg-subtle)]'
							: 'border-[var(--dls-border)] bg-white'}"
					>
						<div class="flex items-center justify-between font-bold text-[var(--dls-ink-primary)]">
							<span class="font-mono">{o.order_number} {o.table_label ? `(${o.table_label})` : ''}</span>
							<Badge tone={o.status === 'billed' ? 'ok' : o.status === 'cancelled' ? 'danger' : 'neutral'}>
								{o.status}
							</Badge>
						</div>
						<div class="mt-1 flex justify-between text-[var(--dls-ink-secondary)] tabular-nums">
							<span class="capitalize">{o.order_type.replace('_', ' ')}</span>
							<span class="font-mono font-semibold text-[var(--dls-ink-primary)]">{formatPaise(o.total_paise)}</span>
						</div>
					</button>
				{:else}
					<p class="dls-body-sm py-4 text-center text-[var(--dls-ink-muted)]">{t('pos.noOrdersYet')}</p>
				{/each}
			</div>

			{#if selectedOrder}
				<div class="space-y-2.5 border-t border-[var(--dls-border)] pt-3 text-[12px] tabular-nums">
					<div class="font-bold text-[var(--dls-ink-primary)]">
						<span class="font-mono">{selectedOrder.order_number}</span> — {t('pos.total')}:
						<span class="font-mono">{formatPaise(selectedOrder.total_paise)}</span>
					</div>
					<div class="text-[var(--dls-ink-secondary)]">
						{t('pos.subtotalShort')} <span class="font-mono">{formatPaise(selectedOrder.subtotal_paise)}</span> /
						{t('pos.taxShort')} <span class="font-mono">{formatPaise(selectedOrder.tax_paise)}</span>
					</div>

					{#each selectedOrder.kots ?? [] as k (k.kot_id)}
						<div class="flex items-center justify-between gap-2 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-2.5">
							<div>
								<p class="font-mono font-bold text-[var(--dls-ink-primary)]">{k.kot_number}</p>
								<Badge tone="neutral">{k.status}</Badge>
							</div>
							<div class="flex gap-1">
								{#if k.status === 'pending'}
									<Button variant="secondary" size="sm" onclick={() => void setKotStatus(k.kot_id, 'preparing')}>
										{t('pos.prepAction')}
									</Button>
								{:else if k.status === 'preparing'}
									<Button variant="primary" size="sm" onclick={() => void setKotStatus(k.kot_id, 'ready')}>
										{t('pos.readyAction')}
									</Button>
								{/if}
								<Button
									variant="ghost"
									size="sm"
									onclick={() => {
										printKot = k;
										setTimeout(() => window.print(), 50);
									}}
								>
									{t('pos.printKotAction')}
								</Button>
							</div>
						</div>
					{/each}

					{#if selectedOrder.status !== 'billed' && selectedOrder.status !== 'cancelled'}
						<div class="space-y-2 border-t border-[var(--dls-border)] pt-2">
							<div class="grid grid-cols-2 gap-1.5">
								<Select bind:value={payMethod} options={[{ value: 'upi', label: t('pos.upiMethod') }, { value: 'cash', label: t('pos.cashMethod') }, { value: 'card', label: t('pos.cardMethod') }]} />
								<Input bind:value={payRef} placeholder={t('pos.refOptionalPlaceholder')} />
							</div>
							<Button type="button" variant="accent" size="sm" class="w-full" disabled={busy} onclick={() => void finalizeBill()}>
								{t('pos.finalizeGstAction')}
							</Button>
						</div>
					{/if}
				</div>
			{/if}
		</Card>
	</div>

	{#if printKot}
		<div class="hidden print:block">
			<ThermalReceipt width={printWidth} kot={printKot} tableLabel={selectedOrder?.table_label} />
		</div>
	{/if}

	<!-- Customize Variant & Modifier Modal -->
	<Modal
		open={Boolean(customItem)}
		title={customItem?.name ?? ''}
		subtitle={t('pos.customizeModalSubtitle')}
		onclose={() => (customItem = null)}
	>
		{#if customItem}
			<form onsubmit={confirmCustomizeItem} class="space-y-5">
				{#if (customItem.variants?.length ?? 0) > 0}
					<div class="space-y-2">
						<p class="dls-eyebrow">{t('pos.portionSection')}</p>
						<div class="grid grid-cols-2 gap-2">
							{#each customItem.variants ?? [] as v}
								<button
									type="button"
									onclick={() => (customVariantCode = v.code)}
									class="btn-tactile rounded-none border p-2.5 text-left text-[12px] {customVariantCode === v.code
										? 'border-[var(--dls-ink-primary)] bg-[var(--dls-ink-primary)] text-white'
										: 'border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] text-[var(--dls-ink-primary)]'}"
								>
									<div class="font-bold">{v.label}</div>
									<div class="mt-0.5 font-mono font-semibold opacity-85">{formatPaise(v.price_paise)}</div>
								</button>
							{/each}
						</div>
					</div>
				{/if}

				{#each customItem.modifier_groups ?? [] as grp}
					<div class="space-y-2">
						<div class="flex items-center justify-between text-[12px]">
							<span class="dls-eyebrow">{grp.name}</span>
							{#if grp.max_select > 0}
								<span class="text-[11px] text-[var(--dls-ink-muted)]">
									{t('pos.upToLimit', { max: grp.max_select })}
								</span>
							{/if}
						</div>
						<div class="space-y-1.5">
							{#each grp.options as opt}
								<label class="flex cursor-pointer items-center justify-between rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-3 py-2 text-[12px] hover:border-[var(--dls-border-strong)]">
									<span class="flex items-center gap-2 font-semibold text-[var(--dls-ink-primary)]">
										<input
											type="checkbox"
											checked={customModCodes.includes(opt.code)}
											onchange={() => toggleCustomModifier(opt.code, grp.max_select, grp.options)}
											class="h-4 w-4 accent-[var(--dls-ink-primary)]"
										/>
										{opt.label}
									</span>
									<span class="font-mono font-semibold text-[var(--dls-ink-secondary)]">
										{opt.price_delta_paise > 0 ? `+${formatPaise(opt.price_delta_paise)}` : t('pos.freeOption')}
									</span>
								</label>
							{/each}
						</div>
					</div>
				{/each}

				<Button type="submit" variant="primary" class="w-full">
					{t('pos.addToTicketAction', { price: formatPaise(customPreviewPaise) })}
				</Button>
			</form>
		{/if}
	</Modal>
</div>
