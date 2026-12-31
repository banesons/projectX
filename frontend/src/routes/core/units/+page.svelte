<script lang="ts">
	import { api } from '$lib/api/client';
	import type { BulkUnitItem, BulkUnitsResponse, Unit, UnitMembership } from '$lib/api/types';
	import UnitInvitePanel from '$lib/components/UnitInvitePanel.svelte';
	import {
		Badge,
		Button,
		Card,
		DataTable,
		Drawer,
		EmptyState,
		Input,
		Modal,
		PageHeader,
		PageSkeleton,
		Select,
		Tabs
	} from '$lib/dls';
	import { t } from '$lib/i18n';
	import { activeTenant } from '$lib/stores/session';

	let units = $state<Unit[]>([]);
	let loading = $state(false);
	let errorMsg = $state('');
	let feedback = $state('');
	let loadedTenantId = $state('');

	// Filters
	let search = $state('');
	let towerFilter = $state('');
	let floorFilter = $state('');
	let occupancyFilter = $state('');

	// Unit detail drawer
	let drawerOpen = $state(false);
	let selectedUnit = $state<Unit | null>(null);
	let unitMembers = $state<UnitMembership[]>([]);
	let loadingMembers = $state(false);
	let memberName = $state('');
	let memberMobile = $state('');
	let memberEmail = $state('');
	let memberRole = $state('member_admin');
	let canApprove = $state(true);
	let notifyEnabled = $state(true);
	let savingMember = $state(false);

	// Bulk modal
	let bulkOpen = $state(false);
	let bulkTab = $state('stepper');
	let stepIndex = $state(1);
	let towersInput = $state('A, B');
	let floorFrom = $state(1);
	let floorTo = $state(5);
	let unitsPerFloor = $state(4);
	let namingPattern = $state('{tower}-{floor}{unit:02}');
	let defaultUnitType = $state('flat');
	let defaultOccupancy = $state('owner');
	let previewResult = $state<BulkUnitsResponse | null>(null);
	let runningBulk = $state(false);
	let selectedFile = $state<File | null>(null);

	let uniqueTowers = $derived(
		Array.from(new Set(units.map((u) => u.block_tower))).sort((a, b) => a.localeCompare(b))
	);
	let uniqueFloors = $derived(
		Array.from(new Set(units.map((u) => u.floor))).sort((a, b) => {
			const na = Number.parseInt(a.replace(/\D+/g, ''), 10);
			const nb = Number.parseInt(b.replace(/\D+/g, ''), 10);
			if (!Number.isNaN(na) && !Number.isNaN(nb) && na !== nb) return na - nb;
			return a.localeCompare(b);
		})
	);

	function occupancyTone(mode: string): 'ok' | 'accent' | 'neutral' {
		if (mode === 'owner') return 'ok';
		if (mode === 'tenant') return 'accent';
		return 'neutral';
	}

	async function loadUnits() {
		if (!$activeTenant) return;
		loading = true;
		errorMsg = '';
		try {
			units = await api.listUnits({
				block_tower: towerFilter || undefined,
				floor: floorFilter || undefined,
				occupancy_mode: occupancyFilter || undefined,
				search: search.trim() || undefined
			});
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loading = false;
		}
	}

	async function openUnitDrawer(unit: Unit) {
		selectedUnit = unit;
		drawerOpen = true;
		await refreshUnitMembers(unit.unit_id);
	}

	async function refreshUnitMembers(unitId: string) {
		loadingMembers = true;
		try {
			unitMembers = await api.listUnitMemberships(unitId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loadingMembers = false;
		}
	}

	async function setOccupancy(mode: 'owner' | 'tenant' | 'vacant') {
		if (!selectedUnit) return;
		errorMsg = '';
		feedback = '';
		try {
			const updated = await api.updateUnit(selectedUnit.unit_id, { occupancy_mode: mode });
			selectedUnit = { ...selectedUnit, ...updated };
			await loadUnits();
			feedback = t('units.occupancyUpdatedMsg', { code: updated.unit_code, mode });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function saveUnitMember(e: Event) {
		e.preventDefault();
		if (!selectedUnit) return;
		savingMember = true;
		errorMsg = '';
		feedback = '';
		try {
			await api.upsertUnitMembership(selectedUnit.unit_id, {
				user_name: memberName.trim(),
				user_mobile: memberMobile.trim() || null,
				user_email: memberEmail.trim() || null,
				role: memberRole,
				can_approve: canApprove,
				notify_enabled: notifyEnabled,
				is_active: true
			});
			memberName = '';
			memberMobile = '';
			memberEmail = '';
			await Promise.all([refreshUnitMembers(selectedUnit.unit_id), loadUnits()]);
			feedback = t('units.memberSavedMsg', { code: selectedUnit.unit_code });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			savingMember = false;
		}
	}

	async function removeUnitMember(userId: string) {
		if (!selectedUnit) return;
		errorMsg = '';
		try {
			await api.deleteUnitMembership(selectedUnit.unit_id, userId);
			await Promise.all([refreshUnitMembers(selectedUnit.unit_id), loadUnits()]);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function buildPatternPayload(): BulkUnitItem[] {
		const towers = towersInput
			.split(',')
			.map((s) => s.trim())
			.filter(Boolean);
		const out: BulkUnitItem[] = [];
		for (const tw of towers) {
			for (let f = Number(floorFrom); f <= Number(floorTo); f++) {
				for (let u = 1; u <= Number(unitsPerFloor); u++) {
					const code = namingPattern
						.replaceAll('{tower}', tw)
						.replaceAll('{floor}', String(f))
						.replaceAll('{unit:02}', String(u).padStart(2, '0'))
						.replaceAll('{unit}', String(u));
					out.push({
						block_tower: tw,
						floor: String(f),
						unit_code: code,
						name: code,
						unit_type: defaultUnitType,
						occupancy_mode: defaultOccupancy
					});
				}
			}
		}
		return out;
	}

	async function runStepperBulk(dryRun: boolean) {
		runningBulk = true;
		errorMsg = '';
		try {
			const payload = buildPatternPayload();
			const res = await api.bulkUnits({ dryRun, units: payload });
			previewResult = res;
			stepIndex = 4;
			if (!dryRun) {
				feedback = t('units.bulkResultMsg', { count: res.upserted });
				bulkOpen = false;
				await loadUnits();
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			runningBulk = false;
		}
	}

	async function runFileImport(dryRun: boolean) {
		if (!selectedFile) return;
		runningBulk = true;
		errorMsg = '';
		try {
			const res = await api.importUnitsFile(selectedFile, dryRun);
			previewResult = res;
			if (!dryRun && res.error_count === 0) {
				feedback = t('units.bulkResultMsg', { count: res.upserted });
				bulkOpen = false;
				await loadUnits();
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			runningBulk = false;
		}
	}

	$effect(() => {
		const tid = $activeTenant?.tenant_id ?? '';
		if (tid && tid !== loadedTenantId) {
			loadedTenantId = tid;
			void loadUnits();
		}
	});
</script>

<div class="space-y-10">
	<PageHeader eyebrow={t('units.eyebrow')} title={t('units.title')} subtitle={t('units.subtitle')}>
		{#snippet actions()}
			<Button
				variant="primary"
				onclick={() => {
					previewResult = null;
					stepIndex = 1;
					bulkOpen = true;
				}}
				disabled={!$activeTenant}
			>
				{t('units.bulkCreateAction')}
			</Button>
		{/snippet}
	</PageHeader>

	{#if feedback}
		<Card padding="default" class="border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-ok)]">{feedback}</p>
		</Card>
	{/if}
	{#if errorMsg}
		<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	{#if !$activeTenant}
		<Card padding="default">
			<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{t('units.noActiveTenantWarning')}</p>
		</Card>
	{:else}
		<!-- Filter Bar -->
		<Card padding="default" surface="subtle">
			<div class="flex flex-wrap items-end gap-3">
				<div class="min-w-[220px] flex-1">
					<Input
						placeholder={t('units.searchPlaceholder')}
						bind:value={search}
						oninput={() => void loadUnits()}
					/>
				</div>
				<div class="w-40">
					<Select bind:value={towerFilter} onchange={() => void loadUnits()} options={[{ value: '', label: t('units.allTowers') }, ...uniqueTowers.map((tw) => ({ value: tw, label: t('units.towerOption', { tower: tw }) }))]} />
				</div>
				<div class="w-36">
					<Select bind:value={floorFilter} onchange={() => void loadUnits()} options={[{ value: '', label: t('units.allFloors') }, ...uniqueFloors.map((fl) => ({ value: String(fl), label: t('units.floorOption', { floor: fl }) }))]} />
				</div>
				<div class="w-40">
					<Select bind:value={occupancyFilter} onchange={() => void loadUnits()} options={[{ value: '', label: t('units.allOccupancy') }, { value: 'owner', label: t('units.occupancyOwner') }, { value: 'tenant', label: t('units.occupancyTenant') }, { value: 'vacant', label: t('units.occupancyVacant') }]} />
				</div>
				<Button variant="secondary" size="md" onclick={loadUnits} disabled={loading}>
					{t('common.refresh')}
				</Button>
			</div>
		</Card>

		{#if loading && units.length === 0}
			<PageSkeleton variant="table" />
		{:else if units.length === 0}
			<EmptyState title={t('units.emptyUnitsTitle')} description={t('units.emptyUnitsDesc')}>
				{#snippet actions()}
					<Button variant="primary" onclick={() => (bulkOpen = true)}>{t('units.bulkCreateAction')}</Button>
				{/snippet}
			</EmptyState>
		{:else}
			<div class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
				{#each units as unit (unit.unit_id)}
					<button
						type="button"
						onclick={() => openUnitDrawer(unit)}
						class="group text-left transition-transform duration-150 active:scale-[0.99]"
					>
						<Card padding="default" class="h-full transition-colors group-hover:border-[var(--dls-border-strong)]">
							<div class="flex items-start justify-between gap-3">
								<div>
									<p class="font-mono text-[11px] uppercase tracking-[0.06em] text-[var(--dls-ink-muted)]">
										{t('units.unitMeta', { tower: unit.block_tower, floor: unit.floor })} · {unit.unit_type}
									</p>
									<h3 class="dls-h2 mt-1 text-[var(--dls-ink-primary)]">{unit.unit_code}</h3>
								</div>
								<Badge tone={occupancyTone(unit.occupancy_mode)} dot>{unit.occupancy_mode}</Badge>
							</div>

							<div class="mt-4 border-t border-[var(--dls-border)] pt-3">
								{#if unit.primary_contact_name}
									<p class="text-[13px] font-medium text-[var(--dls-ink-primary)]">
										{unit.primary_contact_name}
										<span class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
											· {unit.primary_contact_role ?? 'member'}
											{#if (unit.member_count ?? 0) > 1}
												(+{(unit.member_count ?? 1) - 1})
											{/if}
										</span>
									</p>
								{:else}
									<p class="text-[12px] text-[var(--dls-ink-muted)]">{t('units.noMembersYet')}</p>
								{/if}
								<p class="mt-2 text-[12px] font-medium text-[var(--dls-accent)] group-hover:underline">
									{t('units.manageMembers')} →
								</p>
							</div>
						</Card>
					</button>
				{/each}
			</div>
		{/if}
	{/if}
</div>

<!-- Unit Detail Drawer -->
<Drawer
	bind:open={drawerOpen}
	title={selectedUnit?.unit_code ?? ''}
	subtitle={selectedUnit
		? t('units.drawerSubtitle', {
				tower: selectedUnit.block_tower,
				floor: selectedUnit.floor,
				type: selectedUnit.unit_type
			})
		: ''}
>
	{#if selectedUnit}
		<div class="space-y-8">
			<!-- Occupancy Routing -->
			<div class="space-y-2.5">
				<p class="dls-eyebrow">{t('units.occupancyRoutingLabel')}</p>
				<div class="flex flex-wrap gap-2">
					{#each ['owner', 'tenant', 'vacant'] as const as mode}
						<Button
							variant={selectedUnit.occupancy_mode === mode ? 'primary' : 'secondary'}
							size="sm"
							onclick={() => setOccupancy(mode)}
						>
							{mode}
						</Button>
					{/each}
				</div>
				<p class="text-[12px] text-[var(--dls-ink-muted)]">{t('units.occupancyHelp')}</p>
			</div>

			<!-- Add Member -->
			<form onsubmit={saveUnitMember} class="space-y-3 border-t border-[var(--dls-border)] pt-6">
				<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{t('units.addMemberHeading')}</h3>
				<Input placeholder={t('units.memberNamePlaceholder')} bind:value={memberName} required />
				<div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
					<Input placeholder={t('units.memberMobilePlaceholder')} bind:value={memberMobile} />
					<Input placeholder={t('units.memberEmailPlaceholder')} type="email" bind:value={memberEmail} />
				</div>
				<Select label={t('units.roleLabel')} bind:value={memberRole} options={['member_admin', 'member', 'tenant_admin', 'tenant'].map((r) => ({ value: r, label: r }))} />
				<div class="flex flex-wrap gap-5 text-[13px] text-[var(--dls-ink-primary)]">
					<label class="flex items-center gap-2">
						<input type="checkbox" bind:checked={canApprove} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
						{t('units.canApproveLabel')}
					</label>
					<label class="flex items-center gap-2">
						<input type="checkbox" bind:checked={notifyEnabled} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
						{t('units.notifyEnabledLabel')}
					</label>
				</div>
				<Button type="submit" variant="primary" size="sm" disabled={savingMember}>
					{savingMember ? t('common.saving') : t('units.addMemberAction')}
				</Button>
			</form>

			<!-- Members List -->
			<div class="space-y-3 border-t border-[var(--dls-border)] pt-6">
				<h3 class="dls-h3 text-[var(--dls-ink-primary)]">
					{t('units.currentMembersHeading', { count: unitMembers.length })}
				</h3>
				{#if loadingMembers}
					<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('common.loading')}</p>
				{:else if unitMembers.length === 0}
					<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('units.noMembersAssigned')}</p>
				{:else}
					<div class="space-y-2">
						{#each unitMembers as m (m.unit_membership_id)}
							<Card padding="default" surface="subtle" class="flex items-center justify-between gap-3">
								<div>
									<p class="text-[13px] font-semibold text-[var(--dls-ink-primary)]">
										{m.user?.user_name ?? m.user_id}
									</p>
									<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
										{m.role} · {m.user?.user_mobile || m.user?.user_email || '—'}
									</p>
								</div>
								<Button variant="ghost" size="sm" onclick={() => removeUnitMember(m.user_id)}>
									{t('units.removeAction')}
								</Button>
							</Card>
						{/each}
					</div>
				{/if}
			</div>

			<!-- Self-Onboarding Invites -->
			<div class="border-t border-[var(--dls-border)] pt-6">
				<UnitInvitePanel unitId={selectedUnit.unit_id} unitCode={selectedUnit.unit_code} />
			</div>
		</div>
	{/if}
</Drawer>

<!-- Bulk Units Modal -->
<Modal bind:open={bulkOpen} title={t('units.bulkModalTitle')} subtitle={t('units.bulkModalSubtitle')} maxWidth="max-w-3xl">
	<div class="space-y-6">
		<Tabs
			items={[
				{ id: 'stepper', label: t('units.tabStepper') },
				{ id: 'excel', label: t('units.tabExcel') }
			]}
			bind:active={bulkTab}
		/>

		{#if bulkTab === 'stepper'}
			<div class="flex flex-wrap gap-2">
				{#each [
					{ id: 1, label: t('units.stepTowers') },
					{ id: 2, label: t('units.stepFloors') },
					{ id: 3, label: t('units.stepPattern') },
					{ id: 4, label: t('units.stepPreview') }
				] as st}
					<Button
						variant={stepIndex === st.id ? 'primary' : 'secondary'}
						size="sm"
						onclick={() => (stepIndex = st.id)}
					>
						{st.label}
					</Button>
				{/each}
			</div>

			{#if stepIndex === 1}
				<div class="space-y-4">
					<Input
						label={t('units.towersInputLabel')}
						bind:value={towersInput}
						placeholder={t('units.towersInputPlaceholder')}
					/>
					<Button variant="primary" size="sm" onclick={() => (stepIndex = 2)}>{t('units.nextFloors')}</Button>
				</div>
			{:else if stepIndex === 2}
				<div class="space-y-4">
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-3">
						<Input label={t('units.floorFromLabel')} type="number" bind:value={floorFrom} min="0" />
						<Input label={t('units.floorToLabel')} type="number" bind:value={floorTo} min="0" />
						<Input label={t('units.unitsPerFloorLabel')} type="number" bind:value={unitsPerFloor} min="1" />
					</div>
					<Button variant="primary" size="sm" onclick={() => (stepIndex = 3)}>{t('units.nextNamingPattern')}</Button>
				</div>
			{:else if stepIndex === 3}
				<div class="space-y-4">
					<Input
						label={t('units.namingPatternLabel')}
						bind:value={namingPattern}
						helper={`${t('units.namingPatternTokens')} {tower}, {floor}, {unit}, {unit:02}`}
						mono
					/>
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
						<Select label={t('units.unitTypeLabel')} bind:value={defaultUnitType} options={['flat', 'villa', 'shop', 'office', 'dock', 'other'].map((ut) => ({ value: ut, label: ut }))} />
						<Select label={t('units.defaultOccupancyLabel')} bind:value={defaultOccupancy} options={[{ value: 'owner', label: t('units.occupancyOwner') }, { value: 'tenant', label: t('units.occupancyTenant') }, { value: 'vacant', label: t('units.occupancyVacant') }]} />
					</div>
					<Button variant="primary" onclick={() => runStepperBulk(true)} disabled={runningBulk}>
						{t('units.previewUnitsDryRun')}
					</Button>
				</div>
			{:else if stepIndex === 4}
				{#if previewResult}
					<p class="dls-body-sm font-medium text-[var(--dls-ink-primary)]">
						{t('units.previewSummary', {
							valid: previewResult.valid_count,
							errors: previewResult.error_count,
							total: previewResult.total
						})}
					</p>
					{#if previewResult.preview && previewResult.preview.length > 0}
						<div class="max-h-64 overflow-y-auto rounded-none border border-[var(--dls-border)]">
							<DataTable
								headers={[
									{ key: 'action', label: t('units.actionCol') },
									{ key: 'code', label: t('units.unitCol') },
									{ key: 'tower', label: t('units.towerCol') },
									{ key: 'floor', label: t('units.floorCol') },
									{ key: 'occ', label: t('units.occupancyCol') }
								]}
							>
								{#each previewResult.preview.slice(0, 50) as row}
									<tr>
										<td class="px-3 py-1.5"><Badge tone="neutral">{row.action}</Badge></td>
										<td class="px-3 py-1.5 font-mono text-[12px]">{row.unit_code}</td>
										<td class="px-3 py-1.5 text-[12px]">{row.block_tower}</td>
										<td class="px-3 py-1.5 text-[12px]">{row.floor}</td>
										<td class="px-3 py-1.5 text-[12px]">{row.occupancy_mode}</td>
									</tr>
								{/each}
							</DataTable>
						</div>
					{/if}
					<Button
						variant="accent"
						onclick={() => runStepperBulk(false)}
						disabled={runningBulk || previewResult.error_count > 0}
					>
						{t('units.confirmImportUnits', { count: previewResult.valid_count })}
					</Button>
				{/if}
			{/if}
		{:else}
			<div class="space-y-4">
				<div class="flex flex-wrap gap-2">
					<Button variant="secondary" size="sm" onclick={() => api.downloadUnitsTemplate('xlsx')}>
						{t('units.downloadTemplateXlsx')}
					</Button>
					<Button variant="secondary" size="sm" onclick={() => api.downloadUnitsTemplate('csv')}>
						{t('units.downloadTemplateCsv')}
					</Button>
				</div>

				<div class="space-y-1.5">
					<label for="units-sheet-upload" class="text-[12px] font-semibold text-[var(--dls-ink-primary)]">
						{t('units.uploadSheetLabel')}
					</label>
					<input
						id="units-sheet-upload"
						type="file"
						accept=".xlsx,.csv"
						onchange={(e) => {
							const input = e.currentTarget as HTMLInputElement;
							selectedFile = input.files?.[0] ?? null;
						}}
						class="block w-full text-[13px] text-[var(--dls-ink-secondary)]"
					/>
					{#if selectedFile}
						<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
							{t('units.fileSelectedMsg', { name: selectedFile.name })}
						</p>
					{/if}
				</div>

				<div class="flex flex-wrap gap-2">
					<Button variant="secondary" onclick={() => runFileImport(true)} disabled={!selectedFile || runningBulk}>
						{t('units.previewUploadDryRun')}
					</Button>
					<Button variant="primary" onclick={() => runFileImport(false)} disabled={!selectedFile || runningBulk}>
						{t('units.confirmSheetImport')}
					</Button>
				</div>

				{#if previewResult && previewResult.errors.length > 0}
					<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
						<p class="mb-2 text-[12px] font-semibold text-[var(--dls-danger)]">
							{t('units.validationErrorsHeading', { count: previewResult.errors.length })}
						</p>
						<ul class="space-y-1 font-mono text-[11px] text-[var(--dls-danger)]">
							{#each previewResult.errors.slice(0, 15) as err}
								<li>Row {err.row} ({err.unit_code || err.field || '—'}): {err.message}</li>
							{/each}
						</ul>
					</Card>
				{/if}
			</div>
		{/if}
	</div>
</Modal>
