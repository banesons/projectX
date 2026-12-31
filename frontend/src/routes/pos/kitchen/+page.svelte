<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { KOT, Outlet } from '$lib/api/types';
	import { Badge, Button, Card, PageHeader, Select } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { activeTenant } from '$lib/stores/session';

	let outlets = $state<Outlet[]>([]);
	let selectedOutletId = $state('');
	let kots = $state<KOT[]>([]);
	let sseConnected = $state(false);
	let nowTick = $state(Date.now());
	let busyId = $state<string | null>(null);
	let errorMsg = $state<string | null>(null);

	let pendingKots = $derived(kots.filter((k) => k.status === 'pending'));
	let preparingKots = $derived(kots.filter((k) => k.status === 'preparing'));
	let readyKots = $derived(kots.filter((k) => k.status === 'ready'));

	async function loadKDS() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			if (outlets.length === 0) {
				outlets = await api.listOutlets();
				if (!selectedOutletId && outlets.length > 0) {
					selectedOutletId = outlets[0].outlet_id;
				}
			}
			if (selectedOutletId) {
				kots = await api.listActiveKOTs(selectedOutletId);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function connectStream() {
		const url = api.posKotStreamUrl();
		if (!url) return () => {};
		const es = new EventSource(url);
		const onEvent = () => {
			void loadKDS();
		};
		es.addEventListener('connected', () => {
			sseConnected = true;
		});
		es.addEventListener('kot_created', onEvent);
		es.addEventListener('kot_updated', onEvent);
		es.onerror = () => {
			sseConnected = false;
		};
		return () => {
			sseConnected = false;
			es.close();
		};
	}

	onMount(() => {
		void loadKDS();
		const disconnect = connectStream();
		const ticker = setInterval(() => {
			nowTick = Date.now();
		}, 15000);
		const fallbackPoll = setInterval(() => {
			if (!sseConnected) void loadKDS();
		}, 12000);
		return () => {
			disconnect();
			clearInterval(ticker);
			clearInterval(fallbackPoll);
		};
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			outlets = [];
			selectedOutletId = '';
			void loadKDS();
		}
	});

	async function advanceStatus(kotId: string, nextStatus: 'preparing' | 'ready' | 'served') {
		busyId = kotId;
		errorMsg = null;
		try {
			await api.updateKOTStatus(kotId, nextStatus);
			await loadKDS();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			busyId = null;
		}
	}

	function elapsedLabel(iso: string): string {
		const mins = Math.max(0, Math.floor((nowTick - new Date(iso).getTime()) / 60000));
		if (mins < 60) return `${mins}m`;
		return `${Math.floor(mins / 60)}h ${mins % 60}m`;
	}

	function ticketHeader(k: KOT): string {
		return k.table_label
			? `${t('pos.tableLabelPrefix')} ${k.table_label}`
			: (k.order_type ?? 'Order').replace('_', ' ');
	}
</script>

<div class="min-w-0 space-y-5">
	<PageHeader
		eyebrow={t('pos.kdsEyebrow')}
		title={t('pos.kdsTitle')}
		subtitle={t('pos.kdsSubtitle')}
	>
		{#snippet actions()}
			<Badge tone={sseConnected ? 'ok' : 'warn'} size="md" dot pulse={sseConnected}>
				{sseConnected ? t('guard.liveSse') : t('pos.autoSync')}
			</Badge>
			<div class="w-44">
				<Select bind:value={selectedOutletId} onchange={() => void loadKDS()} options={outlets.map((o) => ({ value: o.outlet_id, label: o.name }))} />
			</div>
			<Button variant="secondary" size="sm" onclick={loadKDS}>{t('common.refresh')}</Button>
		{/snippet}
	</PageHeader>

	{#if errorMsg}
		<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	<div class="grid grid-cols-1 gap-4 lg:grid-cols-3">
		<!-- Column 1: Pending -->
		<Card padding="default" class="space-y-3 border-t-4 border-t-[var(--dls-warn)]">
			<div class="flex items-center justify-between">
				<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.pendingCol')}</h2>
				<Badge tone="warn">{pendingKots.length}</Badge>
			</div>
			<div class="space-y-3">
				{#each pendingKots as k (k.kot_id)}
					<article class="space-y-2.5 rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] p-3.5">
						<div class="flex items-center justify-between gap-2">
							<div class="flex flex-wrap items-center gap-1.5">
								<Badge tone="warn">{ticketHeader(k)}</Badge>
								<span class="font-mono text-[11px] font-semibold text-[var(--dls-ink-secondary)]">
									{k.kot_number}
								</span>
							</div>
							<span class="font-mono text-[11px] font-bold text-[var(--dls-warn)] tabular-nums">
								{elapsedLabel(k.created_at)}
							</span>
						</div>

						{#if k.notes}
							<p class="text-[12px] font-medium text-[var(--dls-ink-primary)]">
								{t('pos.ticketNotePrefix')} {k.notes}
							</p>
						{/if}

						<ul class="divide-y divide-[#f7d9a8]/40 border-y border-[#f7d9a8]/40 py-1 text-[13px]">
							{#each k.items ?? [] as it}
								<li class="py-1.5">
									<div class="flex items-baseline justify-between gap-2">
										<span class="font-semibold text-[var(--dls-ink-primary)]">
											{it.item_name ?? it.name}
										</span>
										<span class="font-mono font-bold text-[var(--dls-ink-primary)] tabular-nums">
											×{it.quantity ?? it.qty ?? 1}
										</span>
									</div>
									{#if it.variant_label || (it.modifiers && it.modifiers.length > 0) || it.notes}
										<p class="mt-0.5 text-[11px] text-[var(--dls-ink-secondary)]">
											{[it.variant_label, ...(it.modifiers ?? [])].filter(Boolean).join(' · ')}
											{#if it.notes} · {t('pos.itemNotePrefix')} {it.notes}{/if}
										</p>
									{/if}
								</li>
							{/each}
						</ul>

						<Button
							variant="primary"
							size="sm"
							class="w-full"
							disabled={busyId === k.kot_id}
							onclick={() => void advanceStatus(k.kot_id, 'preparing')}
						>
							{t('pos.startPreparing')}
						</Button>
					</article>
				{:else}
					<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('pos.noPendingKots')}</p>
				{/each}
			</div>
		</Card>

		<!-- Column 2: Preparing -->
		<Card padding="default" class="space-y-3 border-t-4 border-t-[var(--dls-accent)]">
			<div class="flex items-center justify-between">
				<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.preparingCol')}</h2>
				<Badge tone="accent">{preparingKots.length}</Badge>
			</div>
			<div class="space-y-3">
				{#each preparingKots as k (k.kot_id)}
					<article class="space-y-2.5 rounded-none border border-[#f8cdb9] bg-[var(--dls-accent-soft)] p-3.5">
						<div class="flex items-center justify-between gap-2">
							<div class="flex flex-wrap items-center gap-1.5">
								<Badge tone="accent">{ticketHeader(k)}</Badge>
								<span class="font-mono text-[11px] font-semibold text-[var(--dls-ink-secondary)]">
									{k.kot_number}
								</span>
							</div>
							<span class="font-mono text-[11px] font-bold text-[var(--dls-accent)] tabular-nums">
								{elapsedLabel(k.created_at)}
							</span>
						</div>

						{#if k.notes}
							<p class="text-[12px] font-medium text-[var(--dls-ink-primary)]">
								{t('pos.ticketNotePrefix')} {k.notes}
							</p>
						{/if}

						<ul class="divide-y divide-[#f8cdb9]/40 border-y border-[#f8cdb9]/40 py-1 text-[13px]">
							{#each k.items ?? [] as it}
								<li class="py-1.5">
									<div class="flex items-baseline justify-between gap-2">
										<span class="font-semibold text-[var(--dls-ink-primary)]">
											{it.item_name ?? it.name}
										</span>
										<span class="font-mono font-bold text-[var(--dls-ink-primary)] tabular-nums">
											×{it.quantity ?? it.qty ?? 1}
										</span>
									</div>
									{#if it.variant_label || (it.modifiers && it.modifiers.length > 0) || it.notes}
										<p class="mt-0.5 text-[11px] text-[var(--dls-ink-secondary)]">
											{[it.variant_label, ...(it.modifiers ?? [])].filter(Boolean).join(' · ')}
											{#if it.notes} · {t('pos.itemNotePrefix')} {it.notes}{/if}
										</p>
									{/if}
								</li>
							{/each}
						</ul>

						<Button
							variant="accent"
							size="sm"
							class="w-full"
							disabled={busyId === k.kot_id}
							onclick={() => void advanceStatus(k.kot_id, 'ready')}
						>
							{t('pos.markReady')}
						</Button>
					</article>
				{:else}
					<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('pos.nothingCooking')}</p>
				{/each}
			</div>
		</Card>

		<!-- Column 3: Ready -->
		<Card padding="default" class="space-y-3 border-t-4 border-t-[var(--dls-ok)]">
			<div class="flex items-center justify-between">
				<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.readyCol')}</h2>
				<Badge tone="ok">{readyKots.length}</Badge>
			</div>
			<div class="space-y-3">
				{#each readyKots as k (k.kot_id)}
					<article class="space-y-2.5 rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] p-3.5">
						<div class="flex items-center justify-between gap-2">
							<div class="flex flex-wrap items-center gap-1.5">
								<Badge tone="ok">{ticketHeader(k)}</Badge>
								<span class="font-mono text-[11px] font-semibold text-[var(--dls-ink-secondary)]">
									{k.kot_number}
								</span>
							</div>
							<span class="font-mono text-[11px] font-bold text-[var(--dls-ok)] tabular-nums">
								{elapsedLabel(k.created_at)}
							</span>
						</div>

						<ul class="divide-y divide-[#b6e2d3]/40 border-y border-[#b6e2d3]/40 py-1 text-[13px]">
							{#each k.items ?? [] as it}
								<li class="py-1.5 flex items-baseline justify-between gap-2">
									<span class="font-semibold text-[var(--dls-ink-primary)]">{it.item_name ?? it.name}</span>
									<span class="font-mono font-bold text-[var(--dls-ok)] tabular-nums">
										×{it.quantity ?? it.qty ?? 1}
									</span>
								</li>
							{/each}
						</ul>

						<Button
							variant="primary"
							size="sm"
							class="w-full"
							disabled={busyId === k.kot_id}
							onclick={() => void advanceStatus(k.kot_id, 'served')}
						>
							{t('pos.markServed')}
						</Button>
					</article>
				{:else}
					<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('pos.noReadyKots')}</p>
				{/each}
			</div>
		</Card>
	</div>
</div>
