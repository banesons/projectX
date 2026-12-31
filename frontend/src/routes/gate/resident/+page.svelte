<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { Pass, Site, Unit, UnitMembership } from '$lib/api/types';
	import UnitInvitePanel from '$lib/components/UnitInvitePanel.svelte';
	import { Badge, Button, Card, Input, Modal, PageHeader, Select, Tabs } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import {
		checkNotificationState,
		disablePushSubscription,
		enableNotifications,
		isPushSubscribed,
		notificationPermission,
		sendTestNotification
	} from '$lib/notifications';
	import { activeTenant, isSuperAdmin } from '$lib/stores/session';

	let myMemberships = $state<UnitMembership[]>([]);
	let allUnits = $state<Unit[]>([]);
	let sites = $state<Site[]>([]);
	let passes = $state<Pass[]>([]);
	let activeTab = $state('approvals');
	let showInvitePanel = $state(false);
	let inviteUnitId = $state('');

	let selectedSiteId = $state('');
	let selectedUnitId = $state('');
	let errorMsg = $state<string | null>(null);
	let statusMsg = $state<string | null>(null);
	let sseConnected = $state(false);
	let liveToast = $state<string | null>(null);

	// Quick 6-digit Pre-Approved Pass Modal
	let showPassModal = $state(false);
	let preVisitorName = $state('');
	let preVisitorMobile = $state('');
	let prePassType = $state('delivery');
	let prePurpose = $state('');
	let preTtlMinutes = $state('240');
	let createdPrePass = $state<Pass | null>(null);

	// Frequent Staff Form
	let staffName = $state('');
	let staffMobile = $state('');
	let staffType = $state('staff');
	let staffPurpose = $state('Househelp / Maid');
	let staffStart = $state('07:00');
	let staffEnd = $state('20:00');
	let staffSelectedUnitIds = $state<string[]>([]);

	let availableUnits = $derived.by(() => {
		if (myMemberships.length > 0) {
			return myMemberships.filter((m) => m.unit).map((m) => m.unit!);
		}
		return allUnits;
	});

	let invitableUnits = $derived.by(() => {
		const isWorkspaceAdmin =
			$isSuperAdmin || $activeTenant?.member_role === 'owner' || $activeTenant?.member_role === 'admin';
		if (isWorkspaceAdmin) {
			return availableUnits.map((u) => ({
				unit: u,
				roles: ['member_admin', 'member', 'tenant_admin', 'tenant']
			}));
		}
		return myMemberships
			.filter((m) => m.unit && m.is_active && (m.role === 'member_admin' || m.role === 'tenant_admin'))
			.map((m) => ({
				unit: m.unit!,
				roles: m.role === 'member_admin' ? ['member', 'tenant_admin'] : ['tenant']
			}));
	});

	let activeInviteTarget = $derived(
		invitableUnits.find((i) => i.unit.unit_id === inviteUnitId) ?? invitableUnits[0] ?? null
	);

	$effect(() => {
		if (invitableUnits.length > 0 && !invitableUnits.some((item) => item.unit.unit_id === inviteUnitId)) {
			inviteUnitId = invitableUnits[0].unit.unit_id;
		}
	});

	let incomingRequests = $derived(passes.filter((p) => p.status === 'pending' || p.status === 'timed_out'));
	let activePreApproved = $derived(
		passes.filter((p) => p.entry_mode === 'preapproved_code' && p.status === 'approved')
	);
	let frequentStaffPasses = $derived(passes.filter((p) => p.entry_mode === 'frequent_staff'));

	async function loadPortal() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			const [mine, unitsList, siteList, myP] = await Promise.all([
				api.listMyUnits().catch(() => [] as UnitMembership[]),
				api.listUnits().catch(() => [] as Unit[]),
				api.listSites(),
				api.listMyPasses().catch(() => [] as Pass[])
			]);
			myMemberships = mine;
			allUnits = unitsList;
			sites = siteList;
			if (!selectedSiteId && siteList.length > 0) {
				selectedSiteId = siteList[0].site_id;
			}
			const units = mine.length > 0 ? mine.filter((m) => m.unit).map((m) => m.unit!) : unitsList;
			if (!selectedUnitId && units.length > 0) {
				selectedUnitId = units[0].unit_id;
				staffSelectedUnitIds = [units[0].unit_id];
			}

			if (mine.length === 0 && $isSuperAdmin) {
				passes = await api.listPasses();
			} else {
				passes = myP;
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	onMount(() => {
		void loadPortal();
		void checkNotificationState();

		let es: EventSource | null = null;
		const streamUrl = api.gateNotificationStreamUrl();
		if (streamUrl) {
			es = new EventSource(streamUrl);
			es.addEventListener('connected', () => {
				sseConnected = true;
			});
			for (const evtName of ['visitor_request', 'pass_decided', 'frequent_staff_entry', 'test_notification']) {
				es.addEventListener(evtName, (e: MessageEvent) => {
					try {
						const data = JSON.parse(e.data);
						liveToast = `${data.title}: ${data.body}`;
						setTimeout(() => (liveToast = null), 6000);
					} catch {
						// ignore
					}
					void loadPortal();
				});
			}
			es.onerror = () => {
				sseConnected = false;
			};
		}

		return () => es?.close();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			selectedSiteId = '';
			selectedUnitId = '';
			void loadPortal();
		}
	});

	async function decide(passId: string, decision: 'approve' | 'reject') {
		errorMsg = null;
		statusMsg = null;
		try {
			await api.decidePass(passId, decision);
			trackEvent('gate_pass_decided', { decision, channel: 'resident_portal' });
			await loadPortal();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreatePrePass(e: Event) {
		e.preventDefault();
		if (!selectedSiteId || !preVisitorName.trim()) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const created = await api.preApprovePass({
				site_id: selectedSiteId,
				unit_id: selectedUnitId || null,
				visitor_name: preVisitorName.trim(),
				visitor_mobile: preVisitorMobile.trim() || null,
				pass_type: prePassType,
				purpose: prePurpose.trim() || null,
				ttl_minutes: Number(preTtlMinutes) || 240,
				max_uses: 1
			});
			createdPrePass = created;
			preVisitorName = '';
			preVisitorMobile = '';
			prePurpose = '';
			await loadPortal();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function toggleStaffUnit(unitId: string) {
		if (staffSelectedUnitIds.includes(unitId)) {
			staffSelectedUnitIds = staffSelectedUnitIds.filter((id) => id !== unitId);
		} else {
			staffSelectedUnitIds = [...staffSelectedUnitIds, unitId];
		}
	}

	async function handleCreateStaff(e: Event) {
		e.preventDefault();
		if (!selectedSiteId || staffSelectedUnitIds.length === 0) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const res = await api.createFrequentStaffPass({
				site_id: selectedSiteId,
				unit_ids: staffSelectedUnitIds,
				visitor_name: staffName.trim(),
				visitor_mobile: staffMobile.trim() || null,
				pass_type: staffType,
				purpose: staffPurpose.trim() || null,
				schedule: { days: [0, 1, 2, 3, 4, 5, 6], start: staffStart, end: staffEnd }
			});
			staffName = '';
			staffMobile = '';
			statusMsg = `${res.pass.visitor_name} (${res.pass.pass_code})`;
			await loadPortal();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function copyShareText(p: Pass) {
		const text = `${p.visitor_name} — ${p.pass_code} (${$activeTenant?.name ?? t('common.appName')})`;
		await navigator.clipboard.writeText(text);
		statusMsg = t('common.copied');
	}
</script>

<div class="min-w-0 space-y-10">
	<PageHeader eyebrow={t('resident.eyebrow')} title={t('resident.title')} subtitle={t('resident.subtitle')}>
		{#snippet actions()}
			<Badge tone={sseConnected ? 'ok' : 'warn'} dot>
				{sseConnected ? t('resident.liveAlerts') : t('resident.connecting')}
			</Badge>

			{#if $isPushSubscribed}
				<Button variant="secondary" size="sm" onclick={() => void disablePushSubscription()}>
					{t('resident.pushAlertsOn')}
				</Button>
			{:else if $notificationPermission === 'granted'}
				<Button variant="secondary" size="sm" onclick={() => void enableNotifications()}>
					{t('resident.browserAlertsOn')}
				</Button>
			{:else}
				<Button variant="secondary" size="sm" onclick={() => void enableNotifications()}>
					{t('notifications.enableAction')}
				</Button>
			{/if}

			<Button variant="ghost" size="sm" onclick={() => void sendTestNotification()}>
				{t('resident.sendTestAlert')}
			</Button>

			{#if invitableUnits.length > 0}
				<Button variant="secondary" size="sm" onclick={() => (showInvitePanel = !showInvitePanel)}>
					{showInvitePanel ? t('resident.hideInvitePanel') : t('resident.showInvitePanel')}
				</Button>
			{/if}

			<Button
				variant="primary"
				size="sm"
				onclick={() => {
					createdPrePass = null;
					showPassModal = true;
				}}
			>
				{t('resident.create6DigitPass')}
			</Button>
		{/snippet}
	</PageHeader>

	{#if liveToast}
		<Card padding="default" class="border-[#f8cdb9] bg-[var(--dls-accent-soft)]">
			<p class="text-[13px] font-semibold text-[var(--dls-accent)]">{liveToast}</p>
		</Card>
	{/if}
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

	{#if showInvitePanel && activeInviteTarget}
		<Card padding="default" surface="subtle" class="space-y-4">
			{#if invitableUnits.length > 1}
				<div class="flex items-center gap-3">
					<span class="text-[12px] font-semibold text-[var(--dls-ink-secondary)]">
						{t('resident.selectUnitLabel')}
					</span>
					<div class="w-40">
						<Select bind:value={inviteUnitId} options={invitableUnits.map((item) => ({ value: item.unit.unit_id, label: item.unit.unit_code }))} />
					</div>
				</div>
			{/if}
			<UnitInvitePanel
				unitId={activeInviteTarget.unit.unit_id}
				unitCode={activeInviteTarget.unit.unit_code}
				allowedRoles={activeInviteTarget.roles}
			/>
		</Card>
	{/if}

	<Tabs
		items={[
			{ id: 'approvals', label: t('resident.tabApprovals', { count: incomingRequests.length }) },
			{ id: 'staff', label: t('resident.tabStaff', { count: frequentStaffPasses.length }) }
		]}
		bind:active={activeTab}
	/>

	{#if activeTab === 'approvals'}
		<div class="grid gap-6 lg:grid-cols-2">
			<!-- Incoming Requests -->
			<Card padding="spacious" class="space-y-4">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('resident.waitingAtGate')}</h2>
				{#each incomingRequests as req (req.pass_id)}
					<div
						class="motion-reveal space-y-4 rounded-none border p-4 {req.status === 'timed_out'
							? 'border-[#f7d9a8] bg-[var(--dls-warn-soft)]'
							: 'border-[var(--dls-border-strong)] bg-[var(--dls-bg-subtle)]'}"
					>
						<div class="flex items-start gap-3">
							{#if req.visitor_photo_url}
								<img
									src={req.visitor_photo_url}
									alt={req.visitor_name}
									class="h-14 w-14 shrink-0 rounded-none border border-[var(--dls-border)] object-cover"
								/>
							{/if}
							<div class="min-w-0 flex-1">
								<div class="flex flex-wrap items-center gap-2">
									<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{req.visitor_name}</h3>
									<Badge tone={req.status === 'timed_out' ? 'warn' : 'accent'} dot>
										{req.status === 'timed_out' ? t('resident.timedOutBadge') : t('resident.waitingBadge')}
									</Badge>
								</div>
								<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">
									{req.visitor_mobile ?? t('gate.noMobile')} · <span class="capitalize">{req.pass_type}</span>
									{req.purpose ? ` — ${req.purpose}` : ''}
								</p>
							</div>
						</div>

						{#if req.status === 'timed_out'}
							<p class="text-[12px] font-medium text-[var(--dls-warn)]">{t('resident.timedOutCallBanner')}</p>
						{/if}

						{#if req.can_decide !== false}
							<div class="grid grid-cols-2 gap-2.5">
								<Button variant="primary" onclick={() => void decide(req.pass_id, 'approve')}>
									{t('resident.approveEntryAction')}
								</Button>
								<Button variant="danger" onclick={() => void decide(req.pass_id, 'reject')}>
									{t('resident.declineAction')}
								</Button>
							</div>
						{:else}
							<p class="text-[12px] text-[var(--dls-ink-muted)]">{t('gate.readOnlyOccupantOnly')}</p>
						{/if}
					</div>
				{:else}
					<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('resident.noPendingApprovals')}</p>
				{/each}
			</Card>

			<!-- Active Pre-Approved Codes -->
			<Card padding="spacious" class="space-y-4">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('resident.activeInviteCodesTitle')}</h2>
				{#each activePreApproved as p (p.pass_id)}
					<div class="flex items-center justify-between gap-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-4">
						<div>
							<p class="font-mono text-2xl font-bold tracking-[0.2em] text-[var(--dls-accent)] tabular-nums">
								{p.pass_code}
							</p>
							<p class="mt-0.5 text-[14px] font-semibold text-[var(--dls-ink-primary)]">
								{p.visitor_name}
								<span class="ml-1 text-[12px] font-normal capitalize text-[var(--dls-ink-secondary)]">
									({p.pass_type})
								</span>
							</p>
							<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
								{t('passCard.validUntil')}: {new Date(p.valid_until).toLocaleTimeString('en-IN')}
							</p>
						</div>
						<Button variant="secondary" size="sm" onclick={() => void copyShareText(p)}>
							{t('resident.copyInviteAction')}
						</Button>
					</div>
				{:else}
					<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('gate.emptyPasses')}</p>
				{/each}
			</Card>
		</div>
	{:else}
		<div class="grid gap-6 lg:grid-cols-3">
			<Card padding="spacious" class="space-y-4">
				<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('resident.addStaffTitle')}</h2>
				<form onsubmit={handleCreateStaff} class="space-y-3">
					<Select bind:value={selectedSiteId} options={sites.map((s) => ({ value: s.site_id, label: s.name }))} />
					<Input required bind:value={staffName} placeholder={t('resident.staffNamePlaceholder')} />
					<Input required bind:value={staffMobile} placeholder={t('resident.staffMobilePlaceholder')} />
					<div class="grid grid-cols-2 gap-2.5">
						<Select bind:value={staffType} options={[{ value: 'staff', label: t('gate.passTypeStaff') }, { value: 'contractor', label: t('gate.passTypeContractor') }]} />
						<Input bind:value={staffPurpose} placeholder={t('resident.staffPurposePlaceholder')} />
					</div>
					<div class="grid grid-cols-2 gap-2.5">
						<Input label={t('resident.windowStartLabel')} type="time" bind:value={staffStart} />
						<Input label={t('resident.windowEndLabel')} type="time" bind:value={staffEnd} />
					</div>
					<div class="space-y-1.5">
						<p class="text-[12px] font-semibold text-[var(--dls-ink-primary)]">{t('resident.linkToUnitsLabel')}</p>
						<div class="max-h-36 space-y-1.5 overflow-y-auto rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-2.5">
							{#each availableUnits as u}
								<label class="flex cursor-pointer items-center gap-2 text-[12px] text-[var(--dls-ink-primary)]">
									<input
										type="checkbox"
										checked={staffSelectedUnitIds.includes(u.unit_id)}
										onchange={() => toggleStaffUnit(u.unit_id)}
										class="h-4 w-4 accent-[var(--dls-ink-primary)]"
									/>
									<span class="font-mono font-semibold">{u.unit_code}</span>
									<span class="text-[var(--dls-ink-muted)]">({u.name})</span>
								</label>
							{/each}
						</div>
					</div>
					<Button type="submit" variant="primary" class="w-full" disabled={!selectedSiteId || staffSelectedUnitIds.length === 0}>
						{t('resident.createStaffBadge')}
					</Button>
				</form>
			</Card>

			<Card padding="spacious" class="lg:col-span-2 space-y-4">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">
					{t('resident.frequentStaffTitle', { count: frequentStaffPasses.length })}
				</h2>
				<div class="divide-y divide-[var(--dls-border)]">
					{#each frequentStaffPasses as sp (sp.pass_id)}
						<div class="flex flex-wrap items-center justify-between gap-3 py-3.5">
							<div>
								<div class="flex flex-wrap items-center gap-2">
									<span class="font-mono text-lg font-bold tracking-wider text-[var(--dls-accent)] tabular-nums">
										{sp.pass_code}
									</span>
									<span class="font-semibold text-[var(--dls-ink-primary)]">{sp.visitor_name}</span>
									<Badge tone="ok" dot>{sp.status}</Badge>
								</div>
								<p class="mt-0.5 text-[12px] text-[var(--dls-ink-secondary)] tabular-nums">
									{sp.visitor_mobile ?? t('gate.noMobile')} · {sp.purpose ?? sp.pass_type} · {t('common.uses')}: {sp.used_count ?? 0}
									{#if sp.schedule?.start} · {sp.schedule.start}–{sp.schedule.end}{/if}
								</p>
							</div>
							<Button variant="secondary" size="sm" onclick={() => void copyShareText(sp)}>
								{t('resident.copyShareCode')}
							</Button>
						</div>
					{:else}
						<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('resident.noStaffPasses')}</p>
					{/each}
				</div>
			</Card>
		</div>
	{/if}
</div>

<Modal
	bind:open={showPassModal}
	title={t('resident.preApproveModalTitle')}
	subtitle={t('resident.preApproveModalSubtitle')}
>
	{#if createdPrePass}
		<div class="motion-reveal space-y-4 rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] p-6 text-center">
			<p class="text-[12px] font-semibold text-[var(--dls-ok)]">{t('resident.passReadyLabel')}</p>
			<p class="font-mono text-4xl font-bold tracking-[0.25em] text-[var(--dls-ink-primary)] tabular-nums">
				{createdPrePass.pass_code}
			</p>
			<p class="text-[14px] font-semibold text-[var(--dls-ink-primary)]">
				{createdPrePass.visitor_name} ({createdPrePass.pass_type})
			</p>
			<div class="flex justify-center gap-2 pt-2">
				<Button variant="primary" size="sm" onclick={() => void copyShareText(createdPrePass!)}>
					{t('resident.copyShareCode')}
				</Button>
				<Button variant="secondary" size="sm" onclick={() => (createdPrePass = null)}>
					{t('resident.createAnotherAction')}
				</Button>
			</div>
		</div>
	{:else}
		<form onsubmit={handleCreatePrePass} class="space-y-4">
			<Select label={t('gate.siteLabel')} bind:value={selectedSiteId} options={sites.map((s) => ({ value: s.site_id, label: s.name }))} />
			{#if availableUnits.length > 0}
				<Select label={t('gate.unitFlatLabel')} bind:value={selectedUnitId} searchable options={availableUnits.map((u) => ({ value: u.unit_id, label: `${u.unit_code} — ${u.name}` }))} />
			{/if}
			<Input required bind:value={preVisitorName} placeholder={t('resident.visitorNamePlaceholder')} />
			<Input bind:value={preVisitorMobile} placeholder={t('resident.visitorMobilePlaceholder')} />
			<div class="grid grid-cols-2 gap-3">
				<Select bind:value={prePassType} options={[{ value: 'visitor', label: t('gate.passTypeVisitor') }, { value: 'delivery', label: t('gate.passTypeDelivery') }, { value: 'cab', label: t('gate.passTypeCab') }, { value: 'contractor', label: t('gate.passTypeContractor') }]} />
				<Select bind:value={preTtlMinutes} options={[{ value: '60', label: t('resident.validOneHour') }, { value: '240', label: t('resident.validFourHours') }, { value: '720', label: t('resident.validTwelveHours') }, { value: '1440', label: t('resident.validTwentyFourHours') }]} />
			</div>
			<Input bind:value={prePurpose} placeholder={t('resident.purposePlaceholder')} />
			<Button type="submit" variant="primary" class="w-full" disabled={!selectedSiteId}>
				{t('resident.generateCodeAction')}
			</Button>
		</form>
	{/if}
</Modal>
