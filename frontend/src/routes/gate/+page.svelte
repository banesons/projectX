<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { DataExportRequest, Destination, Pass, Site, Unit } from '$lib/api/types';
	import {
		Badge,
		Button,
		Card,
		EmptyState,
		Input,
		PageHeader,
		Section,
		Select,
		Textarea
	} from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import { activeTenant, isSuperAdmin } from '$lib/stores/session';

	let sites = $state<Site[]>([]);
	let units = $state<Unit[]>([]);
	let destinations = $state<Destination[]>([]);
	let passes = $state<Pass[]>([]);
	let statusFilter = $state('');
	let loadedOnce = $state(false);
	let errorMsg = $state<string | null>(null);
	let statusMsg = $state<string | null>(null);

	let siteId = $state('');
	let unitSearch = $state('');
	let selectedUnitId = $state('');
	let destinationId = $state('');
	let visitorName = $state('');
	let visitorMobile = $state('');
	let passType = $state('visitor');
	let purpose = $state('');
	let vehicleNumber = $state('');
	let preApprove = $state(false);

	// Society Admin Privacy & Data Export Requests (non-Super Admin)
	let isSocietyAdminRestricted = $derived(
		!$isSuperAdmin && ['owner', 'admin', 'manager'].includes($activeTenant?.member_role ?? '')
	);
	let exportRequests = $state<DataExportRequest[]>([]);
	let exportFrom = $state(new Date(Date.now() - 6 * 86400_000).toISOString().slice(0, 10));
	let exportTo = $state(new Date().toISOString().slice(0, 10));
	let exportUnitId = $state('');
	let exportReason = $state('');
	let exportSubmitting = $state(false);

	let filteredUnits = $derived.by(() => {
		const q = unitSearch.trim().toLowerCase();
		const active = units.filter((u) => u.is_active);
		if (!q) return active;
		return active.filter(
			(u) =>
				u.unit_code.toLowerCase().includes(q) ||
				u.name.toLowerCase().includes(q) ||
				u.block_tower.toLowerCase().includes(q) ||
				(u.primary_contact_name?.toLowerCase().includes(q) ?? false)
		);
	});

	let unitById = $derived(new Map(units.map((u) => [u.unit_id, u])));

	function getLinkedUnit(unitId?: string | null): Unit | undefined {
		return unitId ? unitById.get(unitId) : undefined;
	}

	async function handleExportSubmit(e: SubmitEvent) {
		e.preventDefault();
		if (!exportReason.trim()) return;
		exportSubmitting = true;
		errorMsg = null;
		statusMsg = null;
		try {
			await api.submitExportRequest({
				from_date: exportFrom,
				to_date: exportTo,
				unit_id: exportUnitId || undefined,
				reason: exportReason.trim()
			});
			exportReason = '';
			statusMsg = t('gate.exportSubmittedMsg');
			exportRequests = await api.listTenantExportRequests();
		} catch (err) {
			errorMsg = err instanceof Error ? err.message : t('errors.generic');
		} finally {
			exportSubmitting = false;
		}
	}

	async function loadAll() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			const [siteRows, unitRows] = await Promise.all([
				api.listSites(),
				api.listUnits().catch(() => [] as Unit[])
			]);
			sites = siteRows;
			units = unitRows;

			if (isSocietyAdminRestricted) {
				passes = [];
				exportRequests = await api.listTenantExportRequests().catch(() => [] as DataExportRequest[]);
			} else {
				exportRequests = [];
				passes = await api.listPasses({ status: statusFilter || undefined });
			}

			const hasValidSite = sites.some((s) => s.site_id === siteId);
			if (!hasValidSite && sites.length > 0) {
				const firstActive = sites.find((s) => s.is_active) ?? sites[0];
				siteId = firstActive.site_id;
			}
			if (siteId) {
				destinations = await api.listDestinations(siteId);
			} else {
				destinations = [];
			}
			loadedOnce = true;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	onMount(() => {
		void loadAll();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			siteId = '';
			selectedUnitId = '';
			void loadAll();
		}
	});

	async function handleCreatePass(e: Event) {
		e.preventDefault();
		errorMsg = null;
		statusMsg = null;
		try {
			const created = await api.createPass({
				site_id: siteId,
				unit_id: selectedUnitId || null,
				destination_id: destinationId || null,
				visitor_name: visitorName,
				visitor_mobile: visitorMobile || null,
				pass_type: passType,
				purpose: purpose || null,
				vehicle_number: vehicleNumber || null,
				pre_approve: preApprove
			});
			visitorName = '';
			visitorMobile = '';
			purpose = '';
			vehicleNumber = '';
			selectedUnitId = '';
			destinationId = '';
			statusMsg = t('gate.passCreatedMsg', { code: `${created.pass_code} (${created.status})` });
			await loadAll();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function decide(passId: string, action: 'approve' | 'reject' | 'cancel') {
		errorMsg = null;
		try {
			if (action === 'approve') await api.approvePass(passId, 'Approved via dashboard');
			if (action === 'reject') await api.rejectPass(passId, 'Rejected via dashboard');
			if (action === 'cancel') await api.cancelPass(passId, 'Cancelled via dashboard');
			trackEvent('gate_pass_decided', { decision: action, channel: 'dashboard' });
			await loadAll();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function statusTone(status: string): 'ok' | 'accent' | 'danger' | 'warn' | 'neutral' {
		if (status === 'approved') return 'ok';
		if (status === 'checked_in') return 'accent';
		if (status === 'rejected' || status === 'cancelled') return 'danger';
		if (status === 'timed_out' || status === 'pending') return 'warn';
		return 'neutral';
	}

	function unitDisplayForPass(p: Pass): string {
		const u = getLinkedUnit(p.unit_id);
		return u ? `${u.unit_code} (${u.occupancy_mode})` : '';
	}
</script>

<div class="min-w-0 space-y-10">
	<PageHeader eyebrow={t('gate.eyebrow')} title={t('gate.title')} subtitle={t('gate.subtitle')}>
		{#snippet actions()}
			<Button href="/gate/guard" variant="secondary" size="sm">{t('nav.guardDesk')}</Button>
			<Button href="/gate/resident" variant="secondary" size="sm">{t('nav.residentPortal')}</Button>
			<Button variant="ghost" size="sm" onclick={loadAll}>{t('common.refresh')}</Button>
		{/snippet}
	</PageHeader>

	{#if statusMsg}
		<Card padding="default" class="border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-ok)]">{statusMsg}</p>
		</Card>
	{/if}
	{#if errorMsg}
		<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	{#if loadedOnce && sites.length === 0}
		<EmptyState title={t('gate.noSitesTitle')} description={t('gate.noSitesBody')}>
			{#snippet actions()}
				<Button href="/gate/setup" variant="primary">{t('gate.goToSetup')}</Button>
			{/snippet}
		</EmptyState>
	{:else}
		<div class="grid grid-cols-1 gap-8 lg:grid-cols-3">
			<!-- New Pass Form -->
			<Card padding="spacious" class="h-fit space-y-4">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('gate.newPassTitle')}</h2>
				<form onsubmit={handleCreatePass} class="space-y-4">
					<Select label={t('gate.siteLabel')} bind:value={siteId} onchange={() => loadAll()} required options={sites.map((s) => ({ value: s.site_id, label: s.name }))} />

					<div class="space-y-2">
						<Input
							label={t('gate.unitFlatLabel')}
							bind:value={unitSearch}
							placeholder={t('gate.filterUnitsPlaceholder')}
						/>
						<Select bind:value={selectedUnitId} searchable options={[{ value: '', label: t('gate.selectUnitRecommended') }, ...filteredUnits.map((u) => ({ value: u.unit_id, label: `${u.unit_code} · ${u.occupancy_mode}${u.primary_contact_name ? ` (${u.primary_contact_name})` : ''}` }))]} />
					</div>

					{#if destinations.length > 0}
						<Select label={t('gate.legacyDestLabel')} bind:value={destinationId} options={[{ value: '', label: t('common.none') }, ...destinations.map((d) => ({ value: d.destination_id, label: `${d.name} (${d.code})` }))]} />
					{/if}

					<Input placeholder={t('gate.visitorNamePlaceholder')} bind:value={visitorName} required />
					<Input placeholder={t('gate.visitorMobilePlaceholder')} bind:value={visitorMobile} required />

					<div class="grid grid-cols-2 gap-3">
						<Select bind:value={passType} options={[{ value: 'visitor', label: t('gate.passTypeVisitor') }, { value: 'delivery', label: t('gate.passTypeDelivery') }, { value: 'cab', label: t('gate.passTypeCab') }, { value: 'staff', label: t('gate.passTypeStaff') }, { value: 'contractor', label: t('gate.passTypeContractor') }]} />
						<Input placeholder={t('gate.vehiclePlaceholder')} bind:value={vehicleNumber} mono />
					</div>

					<Input placeholder={t('gate.purposePlaceholder')} bind:value={purpose} />

					<label class="flex items-center gap-2 text-[13px] font-medium text-[var(--dls-ink-primary)]">
						<input type="checkbox" bind:checked={preApprove} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
						{t('gate.preApproveLabel')}
					</label>

					<Button type="submit" variant="primary" class="w-full" disabled={!siteId}>
						{t('gate.createPassAction')}
					</Button>
				</form>
			</Card>

			<!-- Right Column: Privacy Notice + Export Requests OR Live Passes Queue -->
			<div class="lg:col-span-2 space-y-6">
				{#if isSocietyAdminRestricted}
					<Card padding="spacious" class="space-y-6">
						<div class="rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] p-4 space-y-1.5">
							<h3 class="dls-h3 text-[var(--dls-warn)]">{t('gate.privacyTitle')}</h3>
							<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{t('gate.privacyBody')}</p>
						</div>

						<form onsubmit={handleExportSubmit} class="space-y-4">
							<h3 class="dls-h2 text-[var(--dls-ink-primary)]">{t('gate.exportFormTitle')}</h3>
							<div class="grid grid-cols-1 gap-3 sm:grid-cols-3">
								<Input label={t('gate.fromDate')} type="date" bind:value={exportFrom} required />
								<Input label={t('gate.toDate')} type="date" bind:value={exportTo} required />
								<Select label={t('gate.unitOptional')} bind:value={exportUnitId} searchable options={[{ value: '', label: t('gate.allUnits') }, ...units.map((u) => ({ value: u.unit_id, label: u.unit_code }))]} />
							</div>
							<Textarea
								label={t('gate.auditReason')}
								bind:value={exportReason}
								placeholder={t('gate.auditReasonPlaceholder')}
								rows={2}
								required
							/>
							<Button type="submit" variant="primary" disabled={exportSubmitting}>
								{exportSubmitting ? t('common.submitting') : t('gate.submitExportAction')}
							</Button>
						</form>
					</Card>

					<Section title={t('gate.myExportsTitle', { count: exportRequests.length })}>
						{#if exportRequests.length === 0}
							<Card padding="default">
								<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('gate.noExportsYet')}</p>
							</Card>
						{:else}
							<div class="space-y-3">
								{#each exportRequests as req (req.request_id)}
									<Card padding="default" class="flex flex-wrap items-center justify-between gap-3">
										<div>
											<p class="font-mono text-[12px] font-semibold text-[var(--dls-ink-primary)]">
												{req.from_date} → {req.to_date}
												{#if req.unit_code} · {req.unit_code}{/if}
											</p>
											<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">{req.reason}</p>
										</div>
										<Badge tone={statusTone(req.status)}>{req.status}</Badge>
									</Card>
								{/each}
							</div>
						{/if}
					</Section>
				{:else}
					<div class="flex flex-wrap items-center justify-between gap-3">
						<h2 class="dls-h2 text-[var(--dls-ink-primary)]">
							{t('gate.passesQueueTitle', { count: passes.length })}
						</h2>
						<div class="w-44">
							<Select bind:value={statusFilter} onchange={() => loadAll()} options={[{ value: '', label: t('gate.allStatuses') }, ...['pending', 'timed_out', 'approved', 'checked_in', 'checked_out', 'rejected'].map((st) => ({ value: st, label: st }))]} />
						</div>
					</div>

					{#if passes.length === 0}
						<Card padding="spacious" class="text-center">
							<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('gate.emptyPasses')}</p>
						</Card>
					{:else}
						<div class="space-y-3">
							{#each passes as p (p.pass_id)}
								<Card padding="default" class="space-y-3">
									<div class="flex flex-wrap items-start justify-between gap-3">
										<div class="flex items-start gap-3">
											{#if p.visitor_photo_url}
												<img
													src={p.visitor_photo_url}
													alt={p.visitor_name}
													class="h-12 w-12 shrink-0 rounded-none border border-[var(--dls-border)] object-cover"
												/>
											{/if}
											<div>
												<div class="flex flex-wrap items-center gap-2">
													<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{p.visitor_name}</h3>
													<Badge tone={statusTone(p.status)} dot>{p.status}</Badge>
													<span class="font-mono text-[12px] font-semibold text-[var(--dls-ink-secondary)]">
														{p.pass_code}
													</span>
												</div>
												<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">
													{p.visitor_mobile ?? t('gate.noMobile')} · {p.pass_type}
													{#if unitDisplayForPass(p)} · {unitDisplayForPass(p)}{/if}
													{#if p.purpose} — {p.purpose}{/if}
												</p>
											</div>
										</div>

										<Button href={`/pass/${p.pass_id}`} variant="ghost" size="sm">
											{t('gate.openMobileQrPass')}
										</Button>
									</div>

									<div class="flex flex-wrap items-center gap-2 border-t border-[var(--dls-border)] pt-3">
										{#if p.status === 'pending' || p.status === 'timed_out'}
											{#if p.can_decide}
												<Button variant="primary" size="sm" onclick={() => decide(p.pass_id, 'approve')}>
													{t('gate.approve')}
												</Button>
												<Button variant="danger" size="sm" onclick={() => decide(p.pass_id, 'reject')}>
													{t('gate.reject')}
												</Button>
											{:else}
												<Badge tone="neutral">{t('gate.readOnlyOccupantOnly')}</Badge>
											{/if}
										{/if}
										{#if p.status === 'approved' || p.status === 'pending'}
											<Button variant="ghost" size="sm" onclick={() => decide(p.pass_id, 'cancel')}>
												{t('gate.cancelAction')}
											</Button>
										{/if}
									</div>
								</Card>
							{/each}
						</div>
					{/if}
				{/if}
			</div>
		</div>
	{/if}
</div>
