<script lang="ts">
	import { onMount } from 'svelte';
	import QRCode from 'qrcode';
	import { api } from '$lib/api/client';
	import type { Gate, GateEvent, GateQRTokenResponse, Pass, Site, SiteSummaryResponse } from '$lib/api/types';
	import { Badge, Button, Card, Input, MetricGrid, PageHeader, Select, StatMetric } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import { activeTenant } from '$lib/stores/session';
	import { buildGateScanUrl } from '$lib/url';

	let sites = $state<Site[]>([]);
	let selectedSiteId = $state('');
	let gates = $state<Gate[]>([]);
	let selectedGateId = $state('');
	let passes = $state<Pass[]>([]);
	let events = $state<GateEvent[]>([]);
	let siteSummary = $state<SiteSummaryResponse | null>(null);
	let showCurrentlyInside = $state(false);

	let qrInfo = $state<GateQRTokenResponse | null>(null);
	let dynamicScanUrl = $state('');
	let staticScanUrl = $state('');
	let dynamicQrDataUrl = $state('');
	let staticQrDataUrl = $state('');
	let qrCountdown = $state(60);

	let sixDigitInput = $state('');
	let scanCode = $state('');
	let scannedPass = $state<Pass | null>(null);
	let errorMsg = $state<string | null>(null);
	let statusMsg = $state<string | null>(null);
	let sseConnected = $state(false);

	let activeGate = $derived(gates.find((g) => g.gate_id === selectedGateId) ?? null);
	let activeSite = $derived(sites.find((s) => s.site_id === selectedSiteId) ?? null);

	async function loadDesk() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			sites = await api.listSites();
			if (!selectedSiteId && sites.length > 0) {
				selectedSiteId = sites[0].site_id;
			}
			if (selectedSiteId) {
				gates = await api.listGates(selectedSiteId);
				if (!selectedGateId && gates.length > 0) {
					selectedGateId = gates[0].gate_id;
				}
			}
			const [p, ev, summary] = await Promise.all([
				api.listPasses(),
				api.listGateEvents(),
				selectedSiteId ? api.getSiteSummary(selectedSiteId).catch(() => null) : Promise.resolve(null)
			]);
			passes = p.filter(
				(x) =>
					x.status === 'pending' ||
					x.status === 'timed_out' ||
					x.status === 'approved' ||
					x.status === 'checked_in'
			);
			events = ev;
			siteSummary = summary;
			if (selectedGateId) {
				await refreshGateQR();
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function refreshGateQR() {
		if (!selectedGateId) {
			qrInfo = null;
			dynamicScanUrl = '';
			staticScanUrl = '';
			dynamicQrDataUrl = '';
			staticQrDataUrl = '';
			return;
		}
		try {
			const res = await api.getGateQRToken(selectedGateId);
			qrInfo = res;
			qrCountdown = Math.max(1, res.ttl_seconds);
			dynamicScanUrl =
				res.dynamic_token || res.dynamic_qr_path
					? buildGateScanUrl(res.dynamic_token, res.dynamic_qr_path)
					: '';
			staticScanUrl =
				res.static_qr_token || res.static_qr_path
					? buildGateScanUrl(res.static_qr_token, res.static_qr_path)
					: '';

			dynamicQrDataUrl = dynamicScanUrl
				? await QRCode.toDataURL(dynamicScanUrl, { width: 240, margin: 1 })
				: '';
			staticQrDataUrl = staticScanUrl
				? await QRCode.toDataURL(staticScanUrl, { width: 360, margin: 2 })
				: '';
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function formatElapsed(iso?: string | null): string {
		if (!iso) return '—';
		const mins = Math.max(0, Math.floor((Date.now() - new Date(iso).getTime()) / 60000));
		if (mins < 60) return `${mins}m`;
		const hrs = Math.floor(mins / 60);
		const rem = mins % 60;
		return `${hrs}h ${rem}m`;
	}

	function statusTone(status: string): 'ok' | 'accent' | 'warn' | 'neutral' {
		if (status === 'approved') return 'ok';
		if (status === 'checked_in') return 'accent';
		if (status === 'timed_out' || status === 'pending') return 'warn';
		return 'neutral';
	}

	onMount(() => {
		void loadDesk();

		const timer = setInterval(() => {
			if (qrInfo) {
				if (qrCountdown <= 1) {
					void refreshGateQR();
				} else {
					qrCountdown -= 1;
				}
			}
		}, 1000);

		let es: EventSource | null = null;
		const streamUrl = api.gateNotificationStreamUrl();
		if (streamUrl) {
			es = new EventSource(streamUrl);
			es.addEventListener('connected', () => {
				sseConnected = true;
			});
			for (const evtName of ['visitor_request', 'pass_decided', 'pass_checked_in', 'frequent_staff_entry']) {
				es.addEventListener(evtName, () => {
					void loadDesk();
				});
			}
			es.onerror = () => {
				sseConnected = false;
			};
		}

		return () => {
			clearInterval(timer);
			es?.close();
		};
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			selectedSiteId = '';
			selectedGateId = '';
			void loadDesk();
		}
	});

	function appendDigit(d: string) {
		if (sixDigitInput.length < 6) {
			sixDigitInput += d;
		}
	}

	async function submitSixDigitCode(checkIn = true) {
		if (!selectedSiteId || sixDigitInput.trim().length < 4) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const res = await api.verifyCodeGuard({
				site_id: selectedSiteId,
				gate_id: selectedGateId || null,
				code: sixDigitInput.trim(),
				check_in: checkIn
			});
			scannedPass = res.pass;
			if (checkIn) {
				trackEvent('gate_code_redeemed', {
					channel: 'guard_keypad',
					entry_mode: res.pass.entry_mode ?? 'preapproved_code'
				});
			}
			statusMsg = `${res.pass.visitor_name} (${res.pass.pass_code}) — ${res.pass.status}`;
			sixDigitInput = '';
			await loadDesk();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function lookupByCode(e: Event) {
		e.preventDefault();
		errorMsg = null;
		scannedPass = null;
		try {
			scannedPass = await api.getPassByCode(scanCode);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function doCheckIn(passId: string) {
		errorMsg = null;
		statusMsg = null;
		try {
			const res = await api.checkInPass(passId, selectedGateId || null, 'Checked in at Guard Desk');
			statusMsg = `${res.pass.visitor_name} (${res.pass.pass_code}) — checked_in`;
			scannedPass = res.pass;
			await loadDesk();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function doCheckOut(passId: string) {
		errorMsg = null;
		statusMsg = null;
		try {
			const res = await api.checkOutPass(passId, selectedGateId || null, 'Checked out at Guard Desk');
			statusMsg = `${res.pass.visitor_name} (${res.pass.pass_code}) — checked_out`;
			scannedPass = res.pass;
			await loadDesk();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function printStaticPoster() {
		window.print();
	}
</script>

<!-- A4 Printable Static Gate Poster (Print Only) -->
{#if staticQrDataUrl && activeGate && activeSite}
	<div class="print-only mx-auto max-w-xl p-10 text-center text-black space-y-6">
		<div class="text-sm font-semibold uppercase tracking-[0.2em] text-neutral-600">
			{$activeTenant?.name ?? t('common.appName')}
		</div>
		<h1 class="text-4xl font-bold tracking-tight">
			{activeSite.name} — {activeGate.name} {t('guard.posterHeadlineSuffix')}
		</h1>
		<p class="text-base text-neutral-700">{t('guard.posterSubhead')}</p>
		<div class="inline-block rounded-none border-2 border-black p-6">
			<img src={staticQrDataUrl} alt={activeGate.name} class="mx-auto h-72 w-72" />
		</div>
		{#if qrInfo?.static_requires_pin}
			<p class="rounded-none border border-black px-4 py-2 text-sm font-semibold">
				{t('guard.posterPinNote')}
			</p>
		{/if}
		<p class="font-mono text-xs text-neutral-500">{staticScanUrl}</p>
		<p class="text-xs text-neutral-500">{t('guard.posterFooter')}</p>
	</div>
{/if}

<div class="no-print min-w-0 space-y-12">
	<PageHeader
		eyebrow={t('guard.eyebrow')}
		title={t('guard.title')}
		subtitle={t('guard.subtitle')}
	>
		{#snippet actions()}
			<Badge tone={sseConnected ? 'ok' : 'warn'} size="md" dot pulse={sseConnected}>
				{sseConnected ? t('guard.liveSse') : t('guard.polling')}
			</Badge>
			<div class="w-44">
				<Select bind:value={selectedSiteId} onchange={() => { selectedGateId = ''; void loadDesk(); }} options={sites.map((s) => ({ value: s.site_id, label: s.name }))} />
			</div>
			<div class="w-44">
				<Select bind:value={selectedGateId} onchange={() => void refreshGateQR()} options={[{ value: '', label: t('guard.allGates') }, ...gates.map((g) => ({ value: g.gate_id, label: g.name }))]} />
			</div>
			<Button variant="secondary" size="md" onclick={loadDesk}>{t('common.refresh')}</Button>
		{/snippet}
	</PageHeader>

	{#if statusMsg}
		<Card padding="default" class="border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-ok)]">{statusMsg}</p>
		</Card>
	{/if}
	{#if errorMsg}
		<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	<!-- Shift Handover Strip -->
	{#if siteSummary}
		<Card padding="default" surface="subtle" class="space-y-5">
			<div class="flex flex-wrap items-center justify-between gap-3">
				<span class="dls-eyebrow">{t('guard.shiftHandoverTitle')}</span>
				<Button variant="secondary" size="md" onclick={() => (showCurrentlyInside = !showCurrentlyInside)}>
					{showCurrentlyInside
						? t('guard.hideInside')
						: t('guard.showInside', { count: siteSummary.currently_inside_count })}
				</Button>
			</div>

			<MetricGrid cols={4}>
				<StatMetric variant="inverted" eyebrow={t('guard.insideNow')} value={siteSummary.currently_inside_count} />
				<StatMetric variant="cell" eyebrow={t('guard.pendingApproval')} value={siteSummary.pending_approvals_count} tone="warn" />
				<StatMetric variant="cell" eyebrow={t('guard.checkInsToday')} value={siteSummary.today_checkins_count} tone="ok" />
				<StatMetric variant="cell" eyebrow={t('guard.autoCheckouts')} value={siteSummary.auto_checkouts_today} />
			</MetricGrid>

			{#if showCurrentlyInside}
				<div class="border-t border-[var(--dls-border)] pt-3">
					{#if siteSummary.currently_inside.length === 0}
						<p class="text-[12px] text-[var(--dls-ink-muted)]">{t('guard.noVisitorsInside')}</p>
					{:else}
						<div class="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
							{#each siteSummary.currently_inside as item (item.pass_id)}
								<Card padding="default" class="flex items-center justify-between gap-2">
									<div class="flex min-w-0 items-center gap-2">
										{#if item.visitor_photo_url}
											<img
												src={item.visitor_photo_url}
												alt={item.visitor_name}
												class="h-9 w-9 shrink-0 rounded-none border border-[var(--dls-border)] object-cover"
											/>
										{/if}
										<div class="min-w-0">
											<p class="truncate text-[13px] font-semibold text-[var(--dls-ink-primary)]">
												{item.visitor_name}
											</p>
											<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
												{item.unit_code} · {t('guard.insideFor')} {formatElapsed(item.checked_in_at)}
											</p>
										</div>
									</div>
									<Button variant="secondary" size="sm" onclick={() => void doCheckOut(item.pass_id)}>
										{t('gate.checkOut')}
									</Button>
								</Card>
							{/each}
						</div>
					{/if}
				</div>
			{/if}
		</Card>
	{/if}

	<!-- Main 3-Column Operational Console -->
	<div class="grid grid-cols-1 gap-5 lg:grid-cols-3">
		<!-- Column 1: Dual Gate Visitor QR -->
		<Card padding="default" class="space-y-4">
			<div class="flex items-center justify-between gap-2">
				<div>
					<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('guard.visitorQrTitle')}</h2>
					<p class="text-[11px] text-[var(--dls-ink-muted)]">{t('guard.rotatesEvery60s')}</p>
				</div>
				{#if qrInfo}
					<Badge tone="accent" dot>{qrCountdown}s</Badge>
				{/if}
			</div>

			{#if !selectedGateId}
				<p class="dls-body-sm py-8 text-center text-[var(--dls-ink-muted)]">{t('guard.selectGatePrompt')}</p>
			{:else if dynamicQrDataUrl}
				<div class="flex flex-col items-center gap-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-4">
					<img src={dynamicQrDataUrl} alt={t('guard.visitorQrTitle')} class="h-44 w-44 rounded-none bg-white p-1.5" />
					<div class="flex flex-wrap justify-center gap-2">
						<Button href={dynamicScanUrl} variant="primary" size="sm" target="_blank">
							{t('guard.openVisitorScan')}
						</Button>
						<Button variant="secondary" size="sm" onclick={() => void refreshGateQR()}>
							{t('guard.rotateQr')}
						</Button>
					</div>
				</div>
			{:else if staticQrDataUrl}
				<div class="flex flex-col items-center gap-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-4">
					<img src={staticQrDataUrl} alt={t('guard.visitorQrTitle')} class="h-44 w-44 rounded-none bg-white p-1.5" />
					<Button href={staticScanUrl} variant="primary" size="sm" target="_blank">
						{t('guard.openStaticScan')}
					</Button>
				</div>
			{:else}
				<p class="dls-body-sm py-8 text-center text-[var(--dls-ink-muted)]">{t('guard.qrUnavailable')}</p>
			{/if}

			{#if qrInfo?.static_requires_pin && qrInfo?.rotating_pin}
				<div class="flex items-center justify-between rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] px-3 py-2">
					<div>
						<p class="text-[11px] font-semibold text-[var(--dls-warn)]">{t('guard.staticGatePin')}</p>
						<p class="text-[10px] text-[var(--dls-ink-muted)]">{t('guard.staticGatePinHint')}</p>
					</div>
					<span class="font-mono text-xl font-bold tracking-[0.2em] text-[var(--dls-ink-primary)] tabular-nums">
						{qrInfo.rotating_pin}
					</span>
				</div>
			{/if}

			{#if staticQrDataUrl}
				<Button variant="secondary" size="sm" class="w-full" onclick={printStaticPoster}>
					{t('guard.printA4Poster')}
				</Button>
			{/if}
		</Card>

		<!-- Column 2: 6-Digit Numeric Keypad -->
		<Card padding="default" class="space-y-3">
			<div>
				<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('guard.keypadTitle')}</h2>
				<p class="text-[11px] text-[var(--dls-ink-muted)]">{t('guard.keypadSubtitle')}</p>
			</div>

			<div class="grid grid-cols-6 gap-1.5 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-2 text-center">
				{#each [0, 1, 2, 3, 4, 5] as idx}
					<div class="flex h-10 items-center justify-center rounded-none border border-[var(--dls-border)] bg-white font-mono text-lg font-bold text-[var(--dls-ink-primary)] tabular-nums">
						{sixDigitInput[idx] ?? '·'}
					</div>
				{/each}
			</div>

			<div class="grid grid-cols-3 gap-1.5">
				{#each ['1', '2', '3', '4', '5', '6', '7', '8', '9'] as digit}
					<button
						type="button"
						onclick={() => appendDigit(digit)}
						class="btn-tactile rounded-none border border-[var(--dls-border)] bg-white py-2.5 text-base font-bold text-[var(--dls-ink-primary)] hover:bg-[var(--dls-bg-subtle)] tabular-nums"
					>
						{digit}
					</button>
				{/each}
				<button
					type="button"
					onclick={() => (sixDigitInput = '')}
					class="btn-tactile rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] py-2.5 text-[11px] font-bold uppercase text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-border)]"
				>
					{t('guard.clear')}
				</button>
				<button
					type="button"
					onclick={() => appendDigit('0')}
					class="btn-tactile rounded-none border border-[var(--dls-border)] bg-white py-2.5 text-base font-bold text-[var(--dls-ink-primary)] hover:bg-[var(--dls-bg-subtle)] tabular-nums"
				>
					0
				</button>
				<button
					type="button"
					onclick={() => (sixDigitInput = sixDigitInput.slice(0, -1))}
					aria-label={t('guard.backspace')}
					class="btn-tactile rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] py-2.5 text-[11px] font-bold uppercase text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-border)]"
				>
					{t('guard.backspace')}
				</button>
			</div>

			<Button
				variant="primary"
				class="w-full"
				disabled={sixDigitInput.length < 4 || !selectedSiteId}
				onclick={() => void submitSixDigitCode(true)}
			>
				{t('guard.verifyAndCheckIn')}
			</Button>

			<form onsubmit={lookupByCode} class="flex gap-2 border-t border-[var(--dls-border)] pt-3">
				<div class="flex-1">
					<Input
						bind:value={scanCode}
						placeholder={t('guard.legacyCodePlaceholder')}
						mono
						required
					/>
				</div>
				<Button type="submit" variant="secondary" size="sm">{t('guard.findAction')}</Button>
			</form>
		</Card>

		<!-- Column 3: Live Gate Queue -->
		<Card padding="default" class="space-y-3">
			<h2 class="dls-h3 text-[var(--dls-ink-primary)]">
				{t('guard.incomingQueueTitle', { count: passes.length })}
			</h2>

			{#if scannedPass}
				<Card padding="default" surface="subtle" class="space-y-2 border-[#f8cdb9]">
					<div class="flex items-center justify-between gap-2">
						<span class="font-mono text-[12px] font-bold text-[var(--dls-accent)]">{scannedPass.pass_code}</span>
						<Badge tone={statusTone(scannedPass.status)}>{scannedPass.status}</Badge>
					</div>
					<div class="flex items-center gap-2.5">
						{#if scannedPass.visitor_photo_url}
							<img
								src={scannedPass.visitor_photo_url}
								alt={scannedPass.visitor_name}
								class="h-11 w-11 shrink-0 rounded-none border border-[var(--dls-border)] object-cover"
							/>
						{/if}
						<p class="text-[13px] font-semibold text-[var(--dls-ink-primary)]">{scannedPass.visitor_name}</p>
					</div>
					{#if scannedPass.status === 'approved'}
						<Button variant="primary" size="sm" class="w-full" onclick={() => void doCheckIn(scannedPass!.pass_id)}>
							{t('guard.checkInBtn')}
						</Button>
					{:else if scannedPass.status === 'checked_in'}
						<Button variant="accent" size="sm" class="w-full" onclick={() => void doCheckOut(scannedPass!.pass_id)}>
							{t('guard.checkOutBtn')}
						</Button>
					{/if}
				</Card>
			{/if}

			<div class="max-h-[420px] space-y-2 overflow-y-auto">
				{#each passes as p (p.pass_id)}
					<div class="flex items-center justify-between gap-2 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-2.5">
						<div class="flex min-w-0 items-center gap-2.5">
							{#if p.visitor_photo_url}
								<img
									src={p.visitor_photo_url}
									alt={p.visitor_name}
									class="h-10 w-10 shrink-0 rounded-none border border-[var(--dls-border)] object-cover"
								/>
							{/if}
							<div class="min-w-0">
								<div class="flex items-center gap-1.5">
									<span class="font-mono text-[11px] font-bold text-[var(--dls-ink-primary)] tabular-nums">
										{p.pass_code}
									</span>
									<Badge tone={statusTone(p.status)}>{p.status}</Badge>
								</div>
								<p class="mt-0.5 truncate text-[13px] font-semibold text-[var(--dls-ink-primary)]">
									{p.visitor_name}
								</p>
								<p class="text-[11px] capitalize text-[var(--dls-ink-muted)]">
									{p.pass_type} ({p.entry_mode ?? 'pass'})
								</p>
							</div>
						</div>
						{#if p.status === 'approved' || (p.entry_mode === 'frequent_staff' && p.status === 'checked_out')}
							<Button variant="primary" size="sm" onclick={() => void doCheckIn(p.pass_id)}>
								{t('gate.checkIn')}
							</Button>
						{:else if p.status === 'checked_in'}
							<Button variant="secondary" size="sm" onclick={() => void doCheckOut(p.pass_id)}>
								{t('gate.checkOut')}
							</Button>
						{/if}
					</div>
				{:else}
					<p class="dls-body-sm py-8 text-center text-[var(--dls-ink-muted)]">{t('guard.emptyQueue')}</p>
				{/each}
			</div>
		</Card>
	</div>

	<!-- Live Gate Event Log -->
	<Card padding="default" class="space-y-3">
		<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('guard.eventsTitle')}</h2>
		<div class="max-h-64 divide-y divide-[var(--dls-border)] overflow-y-auto text-[13px]">
			{#each events as ev (ev.event_id)}
				<div class="flex flex-wrap items-center justify-between gap-3 py-2">
					<div class="flex flex-wrap items-center gap-2">
						<span class="font-semibold text-[var(--dls-ink-primary)]">{ev.visitor_name}</span>
						<Badge tone="neutral">{ev.event_type}</Badge>
						{#if ev.notes}
							<span class="text-[12px] text-[var(--dls-ink-secondary)]">{ev.notes}</span>
						{/if}
					</div>
					<span class="font-mono text-[11px] text-[var(--dls-ink-muted)] tabular-nums">
						{new Date(ev.occurred_at).toLocaleTimeString('en-IN')}
					</span>
				</div>
			{:else}
				<p class="dls-body-sm py-6 text-center text-[var(--dls-ink-muted)]">{t('guard.noEventsYet')}</p>
			{/each}
		</div>
	</Card>
</div>
