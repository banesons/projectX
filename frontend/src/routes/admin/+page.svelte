<script lang="ts">
	import { api } from '$lib/api/client';
	import type { DataExportRequest, PlatformAdmin, TenantWithModules } from '$lib/api/types';
	import TenantLocationFields from '$lib/components/TenantLocationFields.svelte';
	import UserStatusBadge from '$lib/components/UserStatusBadge.svelte';
	import { Badge, Button, Card, EmptyState, Input, PageHeader, Section } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { appSession, bootstrapSession, isSuperAdmin, selectTenant } from '$lib/stores/session';

	let tenants = $state<TenantWithModules[]>([]);
	let platformAdmins = $state<PlatformAdmin[]>([]);
	let exportRequests = $state<DataExportRequest[]>([]);
	let loading = $state(false);
	let errorMsg = $state('');
	let feedback = $state('');
	let loadedOnce = $state(false);

	// Create tenant
	let tenantName = $state('');
	let tenantSlug = $state('');
	let enableGate = $state(true);
	let enablePos = $state(true);
	let addressLine1 = $state('');
	let addressLine2 = $state('');
	let city = $state('');
	let stateName = $state('');
	let pincode = $state('');
	let latitude = $state('');
	let longitude = $state('');
	let geofenceRadius = $state(200);
	let creatingTenant = $state(false);

	// Edit existing tenant location
	let editingTenantId = $state<string | null>(null);
	let editName = $state('');
	let editAddress1 = $state('');
	let editAddress2 = $state('');
	let editCity = $state('');
	let editState = $state('');
	let editPincode = $state('');
	let editLat = $state('');
	let editLng = $state('');
	let editRadius = $state(200);
	let savingEdit = $state(false);

	// Platform admin grant
	let adminEmail = $state('');
	let adminNotes = $state('');
	let grantingAdmin = $state(false);
	let reviewNotesById = $state<Record<string, string>>({});

	function parsePair(latStr: string, lngStr: string) {
		const a = latStr.trim();
		const b = lngStr.trim();
		if (!a && !b) return { lat: null, lng: null };
		const lat = Number(a);
		const lng = Number(b);
		if (!a || !b || !Number.isFinite(lat) || !Number.isFinite(lng)) {
			throw new Error(t('core.coordsPairError'));
		}
		return { lat, lng };
	}

	async function loadAll() {
		if (!$isSuperAdmin) return;
		loading = true;
		errorMsg = '';
		try {
			const [ts, pas, exps] = await Promise.all([
				api.adminListTenants(),
				api.listPlatformAdmins(),
				api.adminListExportRequests()
			]);
			tenants = ts;
			platformAdmins = pas;
			exportRequests = exps;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loading = false;
		}
	}

	async function createTenant(e: Event) {
		e.preventDefault();
		creatingTenant = true;
		feedback = '';
		errorMsg = '';
		try {
			const pair = parsePair(latitude, longitude);
			const created = await api.adminCreateTenant({
				name: tenantName.trim(),
				slug: tenantSlug.trim() || undefined,
				address_line1: addressLine1.trim() || null,
				address_line2: addressLine2.trim() || null,
				city: city.trim() || null,
				state: stateName.trim() || null,
				pincode: pincode.trim() || null,
				latitude: pair.lat,
				longitude: pair.lng,
				geofence_radius_m: Number(geofenceRadius) || 200,
				modules: [...(enableGate ? ['gate'] : []), ...(enablePos ? ['pos'] : [])]
			});
			tenantName = '';
			tenantSlug = '';
			addressLine1 = '';
			addressLine2 = '';
			city = '';
			stateName = '';
			pincode = '';
			latitude = '';
			longitude = '';
			await Promise.all([bootstrapSession($appSession.authSession), loadAll()]);
			feedback = t('admin.createdTenantMsg', { name: created.name });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			creatingTenant = false;
		}
	}

	function startEditTenant(tnt: TenantWithModules) {
		if (editingTenantId === tnt.tenant_id) {
			editingTenantId = null;
			return;
		}
		editingTenantId = tnt.tenant_id;
		editName = tnt.name;
		editAddress1 = tnt.address_line1 ?? '';
		editAddress2 = tnt.address_line2 ?? '';
		editCity = tnt.city ?? '';
		editState = tnt.state ?? '';
		editPincode = tnt.pincode ?? '';
		editLat = tnt.latitude != null ? String(tnt.latitude) : '';
		editLng = tnt.longitude != null ? String(tnt.longitude) : '';
		editRadius = tnt.geofence_radius_m ?? 200;
	}

	function isTenantModEnabled(tnt: TenantWithModules, modKey: string): boolean {
		return tnt.modules?.some((m) => m.module_key === modKey && m.is_enabled) ?? false;
	}

	async function saveEditTenant(tenantId: string) {
		savingEdit = true;
		feedback = '';
		errorMsg = '';
		try {
			const pair = parsePair(editLat, editLng);
			const updated = await api.adminUpdateTenant(tenantId, {
				name: editName.trim(),
				address_line1: editAddress1.trim() || null,
				address_line2: editAddress2.trim() || null,
				city: editCity.trim() || null,
				state: editState.trim() || null,
				pincode: editPincode.trim() || null,
				latitude: pair.lat,
				longitude: pair.lng,
				clear_location: pair.lat === null && pair.lng === null,
				geofence_radius_m: Number(editRadius) || 200
			});
			editingTenantId = null;
			await Promise.all([bootstrapSession($appSession.authSession), loadAll()]);
			feedback = t('admin.saveSuccessTenant', { name: updated.name });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			savingEdit = false;
		}
	}

	async function toggleActive(tnt: TenantWithModules) {
		errorMsg = '';
		try {
			await api.adminUpdateTenant(tnt.tenant_id, { is_active: !tnt.is_active });
			await loadAll();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function toggleModule(tnt: TenantWithModules, modKey: string, enabled: boolean) {
		errorMsg = '';
		try {
			await api.adminUpsertModule(tnt.tenant_id, modKey, !enabled);
			await Promise.all([bootstrapSession($appSession.authSession), loadAll()]);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function grantAdmin(e: Event) {
		e.preventDefault();
		grantingAdmin = true;
		feedback = '';
		errorMsg = '';
		try {
			await api.grantPlatformAdmin({
				user_email: adminEmail.trim(),
				notes: adminNotes.trim() || undefined
			});
			adminEmail = '';
			adminNotes = '';
			await loadAll();
			feedback = t('admin.grantedAdminMsg');
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			grantingAdmin = false;
		}
	}

	async function revokeAdmin(userId: string) {
		errorMsg = '';
		try {
			await api.revokePlatformAdmin(userId);
			await loadAll();
			feedback = t('admin.revokedAdminMsg');
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function decideExport(requestId: string, decision: 'approve' | 'reject') {
		errorMsg = '';
		try {
			const updated = await api.adminDecideExportRequest(
				requestId,
				decision,
				reviewNotesById[requestId]
			);
			await loadAll();
			feedback = t('admin.exportDecidedMsg', { status: updated.status });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function downloadExport(requestId: string) {
		errorMsg = '';
		try {
			await api.adminDownloadExportCsv(requestId);
			await loadAll();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	$effect(() => {
		if ($isSuperAdmin && !loadedOnce) {
			loadedOnce = true;
			void loadAll();
		}
	});
</script>

{#if !$isSuperAdmin}
	<EmptyState
		eyebrow={t('admin.eyebrow')}
		title={t('admin.accessRequiredTitle')}
		description={t('admin.accessRequiredBody')}
	/>
{:else}
	<div class="space-y-12">
		<PageHeader eyebrow={t('admin.eyebrow')} title={t('admin.title')} subtitle={t('admin.subtitle')}>
			{#snippet actions()}
				<Badge tone="accent" size="md" dot>{t('admin.badgeLabel')}</Badge>
				<Button variant="secondary" size="md" onclick={loadAll} disabled={loading}>
					{t('common.refresh')}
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

		<!-- Create Tenant & Platform Admins -->
		<div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
			<Card padding="spacious" class="lg:col-span-2">
				<h2 class="dls-h2 mb-5 text-[var(--dls-ink-primary)]">{t('admin.createTenantTitle')}</h2>
				<form onsubmit={createTenant} class="space-y-4">
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
						<Input
							label={t('admin.tenantNameLabel')}
							bind:value={tenantName}
							placeholder={t('admin.tenantNamePlaceholder')}
							required
						/>
						<Input
							label={t('admin.slugLabel')}
							bind:value={tenantSlug}
							placeholder={t('admin.slugPlaceholder')}
							mono
						/>
					</div>
					<div class="flex flex-wrap gap-6 text-[13px] text-[var(--dls-ink-primary)]">
						<label class="flex items-center gap-2 font-medium">
							<input type="checkbox" bind:checked={enableGate} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
							{t('core.enableGateLabel')}
						</label>
						<label class="flex items-center gap-2 font-medium">
							<input type="checkbox" bind:checked={enablePos} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
							{t('core.enablePosLabel')}
						</label>
					</div>
					<TenantLocationFields
						bind:addressLine1={addressLine1}
						bind:addressLine2={addressLine2}
						bind:city={city}
						bind:stateName={stateName}
						bind:pincode={pincode}
						bind:latitude={latitude}
						bind:longitude={longitude}
						bind:geofenceRadiusM={geofenceRadius}
						showAddressLine2
					/>
					<Button type="submit" variant="primary" disabled={creatingTenant}>
						{creatingTenant ? t('common.saving') : t('admin.createTenantAction')}
					</Button>
				</form>
			</Card>

			<Card padding="spacious" class="space-y-5">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('admin.platformAdminsTitle')}</h2>
				<form onsubmit={grantAdmin} class="space-y-3">
					<Input
						placeholder={t('admin.adminEmailPlaceholder')}
						type="email"
						bind:value={adminEmail}
						required
					/>
					<Input placeholder={t('admin.adminNotesPlaceholder')} bind:value={adminNotes} />
					<Button type="submit" variant="primary" size="sm" disabled={grantingAdmin}>
						{t('admin.grantAction')}
					</Button>
				</form>

				<div class="space-y-2 border-t border-[var(--dls-border)] pt-4">
					{#each platformAdmins as pa (pa.user_id)}
						<Card padding="default" surface="subtle" class="flex items-center justify-between gap-2">
							<div class="min-w-0">
								<p class="truncate text-[13px] font-semibold text-[var(--dls-ink-primary)]">
									{pa.user?.user_name ?? pa.user_id}
								</p>
								<p class="truncate font-mono text-[11px] text-[var(--dls-ink-muted)]">
									{pa.user?.user_email ?? '—'}
								</p>
							</div>
							{#if pa.is_active}
								<Button variant="ghost" size="sm" onclick={() => revokeAdmin(pa.user_id)}>
									{t('common.revoke')}
								</Button>
							{:else}
								<Badge tone="neutral">{t('common.inactive')}</Badge>
							{/if}
						</Card>
					{/each}
				</div>
			</Card>
		</div>

		<!-- All Tenants -->
		<Section title={t('admin.allTenantsTitle', { count: tenants.length })}>
			{#if tenants.length === 0}
				<Card padding="default">
					<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('admin.noTenantsYet')}</p>
				</Card>
			{:else}
				<div class="space-y-4">
					{#each tenants as tnt (tnt.tenant_id)}
						<Card padding="default" class="space-y-4">
							<div class="flex flex-wrap items-center justify-between gap-4">
								<div>
									<div class="flex flex-wrap items-center gap-2">
										<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{tnt.name}</h3>
										<Badge tone={tnt.is_active ? 'ok' : 'danger'} dot>
											{tnt.is_active ? t('common.active') : t('common.suspended')}
										</Badge>
									</div>
									<p class="mt-1 font-mono text-[12px] text-[var(--dls-ink-muted)]">
										/{tnt.slug}
										{#if tnt.city} · {tnt.city}{/if}
										{#if tnt.latitude != null && tnt.longitude != null}
											· {tnt.latitude.toFixed(5)}, {tnt.longitude.toFixed(5)} ({tnt.geofence_radius_m ?? 200}m)
										{/if}
									</p>
								</div>

								<div class="flex flex-wrap items-center gap-2">
									{#each ['gate', 'pos'] as modKey}
										<Button
											variant={isTenantModEnabled(tnt, modKey) ? 'primary' : 'secondary'}
											size="sm"
											onclick={() => toggleModule(tnt, modKey, isTenantModEnabled(tnt, modKey))}
										>
											{modKey.toUpperCase()} · {isTenantModEnabled(tnt, modKey) ? t('common.active') : t('common.inactive')}
										</Button>
									{/each}
									<Button variant="secondary" size="sm" onclick={() => selectTenant(tnt.tenant_id)}>
										{t('admin.switchInto')}
									</Button>
									<Button variant="ghost" size="sm" onclick={() => startEditTenant(tnt)}>
										{t('admin.editDetails')}
									</Button>
									<Button
										variant={tnt.is_active ? 'danger' : 'primary'}
										size="sm"
										onclick={() => toggleActive(tnt)}
									>
										{tnt.is_active ? t('admin.suspend') : t('admin.activate')}
									</Button>
								</div>
							</div>

							{#if editingTenantId === tnt.tenant_id}
								<div class="space-y-4 border-t border-[var(--dls-border)] pt-4">
									<Input label={t('admin.workspaceNameLabel')} bind:value={editName} />
									<TenantLocationFields
										bind:addressLine1={editAddress1}
										bind:addressLine2={editAddress2}
										bind:city={editCity}
										bind:stateName={editState}
										bind:pincode={editPincode}
										bind:latitude={editLat}
										bind:longitude={editLng}
										bind:geofenceRadiusM={editRadius}
										showAddressLine2
									/>
									<div class="flex gap-2">
										<Button variant="primary" size="sm" onclick={() => saveEditTenant(tnt.tenant_id)} disabled={savingEdit}>
											{savingEdit ? t('common.saving') : t('admin.saveWorkspace')}
										</Button>
										<Button variant="ghost" size="sm" onclick={() => (editingTenantId = null)}>
											{t('common.cancel')}
										</Button>
									</div>
								</div>
							{/if}
						</Card>
					{/each}
				</div>
			{/if}
		</Section>

		<!-- Export Requests -->
		<Section
			title={t('admin.exportRequestsTitle', { count: exportRequests.length })}
			subtitle={t('admin.exportRequestsSubtitle')}
		>
			{#if exportRequests.length === 0}
				<Card padding="default">
					<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('admin.noExportsYet')}</p>
				</Card>
			{:else}
				<div class="space-y-3">
					{#each exportRequests as req (req.request_id)}
						<Card padding="default" class="space-y-3">
							<div class="flex flex-wrap items-start justify-between gap-3">
								<div>
									<div class="flex flex-wrap items-center gap-2">
										<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{req.tenant_name ?? req.tenant_id}</h3>
										<Badge tone={req.status === 'fulfilled' || req.status === 'approved' ? 'ok' : req.status === 'rejected' ? 'danger' : 'warn'}>
											{req.status}
										</Badge>
									</div>
									<p class="mt-1 font-mono text-[12px] text-[var(--dls-ink-secondary)]">
										{t('admin.dateRangeLabel', { from: req.from_date, to: req.to_date })}
										{#if req.unit_code} · {req.unit_code}{/if}
									</p>
									<p class="mt-1 text-[13px] text-[var(--dls-ink-secondary)]">{req.reason}</p>
									<p class="mt-1 text-[11px] text-[var(--dls-ink-muted)]">
										{t('admin.requestedByPrefix')}: {req.requested_by_name ?? req.requested_by_user_id}
									</p>
								</div>

								<div class="flex flex-wrap items-center gap-2">
									{#if req.status === 'pending'}
										<Input
											placeholder={t('admin.reviewNotesPlaceholder')}
											bind:value={reviewNotesById[req.request_id]}
											class="w-48"
										/>
										<Button variant="primary" size="sm" onclick={() => decideExport(req.request_id, 'approve')}>
											{t('admin.approveAction')}
										</Button>
										<Button variant="danger" size="sm" onclick={() => decideExport(req.request_id, 'reject')}>
											{t('admin.rejectAction')}
										</Button>
									{/if}
									{#if req.status === 'approved' || req.status === 'fulfilled'}
										<Button variant="accent" size="sm" onclick={() => downloadExport(req.request_id)}>
											{req.status === 'fulfilled' ? t('admin.downloadAgain') : t('admin.downloadFulfill')}
										</Button>
									{/if}
								</div>
							</div>
						</Card>
					{/each}
				</div>
			{/if}
		</Section>
	</div>
{/if}
