<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { Destination, Gate, Site } from '$lib/api/types';
	import { Badge, Button, Card, Input, PageHeader, Select } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { formatTenantAddress, parseCoordinates } from '$lib/location';
	import { activeTenant } from '$lib/stores/session';

	let sites = $state<Site[]>([]);
	let selectedSiteId = $state('');
	let gates = $state<Gate[]>([]);
	let destinations = $state<Destination[]>([]);
	let errorMsg = $state<string | null>(null);
	let statusMsg = $state<string | null>(null);

	let siteName = $state('');
	let siteCode = $state('');
	let siteAddress = $state('');
	let siteLat = $state('');
	let siteLng = $state('');
	let siteRadius = $state(200);
	let siteCoordsPaste = $state('');

	function prefillSiteFromTenant() {
		if (!$activeTenant) return;
		siteAddress = formatTenantAddress($activeTenant);
		siteLat = $activeTenant.latitude != null ? String($activeTenant.latitude) : '';
		siteLng = $activeTenant.longitude != null ? String($activeTenant.longitude) : '';
		siteRadius = $activeTenant.geofence_radius_m || 200;
		siteCoordsPaste = '';
	}

	let editSiteName = $state('');
	let editSiteAddress = $state('');
	let editSiteLat = $state('');
	let editSiteLng = $state('');
	let editSiteRadius = $state(200);
	let geoStatus = $state<string | null>(null);

	let gateName = $state('');
	let gateCode = $state('');
	let gateType = $state('mixed');
	let qrMode = $state('both');
	let staticRequiresPin = $state(false);

	let destName = $state('');
	let destCode = $state('');
	let destType = $state('flat');

	function syncSiteEditor(s: Site) {
		editSiteName = s.name;
		editSiteAddress = s.address ?? '';
		editSiteLat = s.latitude != null ? String(s.latitude) : '';
		editSiteLng = s.longitude != null ? String(s.longitude) : '';
		editSiteRadius = s.geofence_radius_m || 200;
	}

	async function loadSiteChildren(siteId: string) {
		try {
			const [g, d] = await Promise.all([api.listGates(siteId), api.listDestinations(siteId)]);
			gates = g;
			destinations = d;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function loadSites() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			sites = await api.listSites();
			if (!selectedSiteId && sites.length > 0) {
				selectedSiteId = sites[0].site_id;
			}
			const activeSite = sites.find((s) => s.site_id === selectedSiteId);
			if (activeSite) {
				syncSiteEditor(activeSite);
				await loadSiteChildren(activeSite.site_id);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	function parseCoordsInput(raw: string) {
		siteCoordsPaste = raw;
		const parsed = parseCoordinates(raw);
		if (parsed) {
			siteLat = parsed.latitude.toFixed(6);
			siteLng = parsed.longitude.toFixed(6);
			geoStatus = t('location.parsedCoords', { lat: siteLat, lng: siteLng });
		}
	}

	function captureBrowserLocation(target: 'create' | 'edit') {
		geoStatus = null;
		errorMsg = null;
		if (typeof navigator === 'undefined' || !navigator.geolocation) {
			errorMsg = t('errors.generic');
			return;
		}
		geoStatus = t('location.locating');
		navigator.geolocation.getCurrentPosition(
			(pos) => {
				const lat = pos.coords.latitude.toFixed(6);
				const lng = pos.coords.longitude.toFixed(6);
				if (target === 'create') {
					siteLat = lat;
					siteLng = lng;
				} else {
					editSiteLat = lat;
					editSiteLng = lng;
				}
				geoStatus = t('location.capturedLocation', {
					lat,
					lng,
					accuracy: Math.round(pos.coords.accuracy)
				});
			},
			(err) => {
				geoStatus = null;
				errorMsg = err.message;
			},
			{ enableHighAccuracy: true, timeout: 10000 }
		);
	}

	async function handleCreateSite(e: Event) {
		e.preventDefault();
		errorMsg = null;
		statusMsg = null;
		try {
			const lat = siteLat.trim() ? Number(siteLat.trim()) : null;
			const lng = siteLng.trim() ? Number(siteLng.trim()) : null;
			const created = await api.createSite({
				name: siteName.trim(),
				code: siteCode.trim().toUpperCase(),
				address: siteAddress.trim() || undefined,
				latitude: lat,
				longitude: lng,
				geofence_radius_m: Number(siteRadius) || 200
			});
			siteName = '';
			siteCode = '';
			selectedSiteId = created.site_id;
			statusMsg = created.name;
			await loadSites();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleUpdateSelectedSite(e: Event) {
		e.preventDefault();
		if (!selectedSiteId) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const lat = editSiteLat.trim() ? Number(editSiteLat.trim()) : null;
			const lng = editSiteLng.trim() ? Number(editSiteLng.trim()) : null;
			const updated = await api.updateSite(selectedSiteId, {
				name: editSiteName.trim(),
				address: editSiteAddress.trim() || null,
				latitude: lat,
				longitude: lng,
				clear_location: lat === null && lng === null,
				geofence_radius_m: Number(editSiteRadius) || 200
			});
			statusMsg = updated.name;
			await loadSites();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateGate(e: Event) {
		e.preventDefault();
		if (!selectedSiteId) return;
		errorMsg = null;
		statusMsg = null;
		try {
			await api.createGate({
				site_id: selectedSiteId,
				name: gateName.trim(),
				code: gateCode.trim().toUpperCase(),
				gate_type: gateType,
				qr_mode: qrMode,
				static_requires_pin: staticRequiresPin
			});
			gateName = '';
			gateCode = '';
			await loadSiteChildren(selectedSiteId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleCreateDestination(e: Event) {
		e.preventDefault();
		if (!selectedSiteId) return;
		errorMsg = null;
		statusMsg = null;
		try {
			await api.createDestination({
				site_id: selectedSiteId,
				name: destName.trim(),
				code: destCode.trim().toUpperCase(),
				destination_type: destType.trim() || 'flat'
			});
			destName = '';
			destCode = '';
			await loadSiteChildren(selectedSiteId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	onMount(() => {
		prefillSiteFromTenant();
		void loadSites();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			selectedSiteId = '';
			prefillSiteFromTenant();
			void loadSites();
		}
	});
</script>

<div class="min-w-0 space-y-10">
	<PageHeader eyebrow={t('gate.setupEyebrow')} title={t('gate.setupTitle')} subtitle={t('gate.setupSubtitle')}>
		{#snippet actions()}
			<Button href="/gate/guard" variant="secondary" size="sm">{t('nav.guardDesk')}</Button>
			<Button variant="ghost" size="sm" onclick={loadSites}>{t('common.refresh')}</Button>
		{/snippet}
	</PageHeader>

	{#if geoStatus}
		<Card padding="default" class="border-[#f8cdb9] bg-[var(--dls-accent-soft)]">
			<p class="text-[12px] font-medium text-[var(--dls-accent)]">{geoStatus}</p>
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

	<div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
		<!-- 1. Sites & Geofence -->
		<Card padding="spacious" class="space-y-5">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('gate.sitesSectionTitle')}</h2>
			<form onsubmit={handleCreateSite} class="space-y-3">
				<Input required bind:value={siteName} placeholder={t('gate.siteNamePlaceholder')} />
				<Input required bind:value={siteCode} placeholder={t('gate.siteCodePlaceholder')} mono />
				<Input bind:value={siteAddress} placeholder={t('gate.siteAddressPlaceholder')} />
				<Input
					value={siteCoordsPaste}
					oninput={(e) => parseCoordsInput((e.currentTarget as HTMLInputElement).value)}
					placeholder={t('gate.siteCoordsPastePlaceholder')}
				/>
				<div class="grid grid-cols-2 gap-2.5">
					<Input bind:value={siteLat} placeholder={t('gate.siteLatPlaceholder')} mono />
					<Input bind:value={siteLng} placeholder={t('gate.siteLngPlaceholder')} mono />
				</div>
				<div class="flex items-end gap-2">
					<div class="flex-1">
						<Input label={t('gate.radiusLabel')} type="number" min="50" max="5000" bind:value={siteRadius} />
					</div>
					<Button variant="secondary" size="sm" onclick={() => captureBrowserLocation('create')}>
						{t('gate.useMyLocation')}
					</Button>
				</div>
				<Button type="submit" variant="primary" class="w-full">{t('gate.addSiteAction')}</Button>
			</form>

			<div class="divide-y divide-[var(--dls-border)] border-t border-[var(--dls-border)] pt-3">
				{#each sites as s (s.site_id)}
					<button
						type="button"
						onclick={() => {
							selectedSiteId = s.site_id;
							syncSiteEditor(s);
							void loadSiteChildren(s.site_id);
						}}
						class="flex w-full items-center justify-between gap-2 py-2.5 text-left transition-colors hover:text-[var(--dls-accent)]"
					>
						<div>
							<p class="text-[13px] font-semibold text-[var(--dls-ink-primary)]">{s.name}</p>
							<p class="font-mono text-[11px] text-[var(--dls-ink-muted)]">
								{s.latitude != null ? `${s.latitude.toFixed(4)}, ${s.longitude?.toFixed(4)} (${s.geofence_radius_m}m)` : t('gate.noGeofence')}
							</p>
						</div>
						<Badge tone={selectedSiteId === s.site_id ? 'accent' : 'neutral'}>{s.code}</Badge>
					</button>
				{:else}
					<p class="dls-body-sm py-4 text-[var(--dls-ink-muted)]">{t('gate.noSitesListYet')}</p>
				{/each}
			</div>

			{#if selectedSiteId}
				<form onsubmit={handleUpdateSelectedSite} class="space-y-3 border-t border-[var(--dls-border)] pt-4">
					<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{t('gate.editSelectedSite')}</h3>
					<Input bind:value={editSiteName} required />
					<Input bind:value={editSiteAddress} placeholder={t('gate.siteAddressPlaceholder')} />
					<div class="grid grid-cols-2 gap-2.5">
						<Input bind:value={editSiteLat} placeholder={t('gate.siteLatPlaceholder')} mono />
						<Input bind:value={editSiteLng} placeholder={t('gate.siteLngPlaceholder')} mono />
					</div>
					<div class="flex items-end gap-2">
						<div class="flex-1">
							<Input label={t('gate.radiusLabel')} type="number" min="50" max="5000" bind:value={editSiteRadius} />
						</div>
						<Button variant="secondary" size="sm" onclick={() => captureBrowserLocation('edit')}>
							{t('gate.useMyLocation')}
						</Button>
					</div>
					<Button type="submit" variant="secondary" size="sm" class="w-full">{t('gate.saveSiteGeofence')}</Button>
				</form>
			{/if}
		</Card>

		<!-- 2. Gates -->
		<Card padding="spacious" class="space-y-5">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('gate.gatesSectionTitle')}</h2>
			<form onsubmit={handleCreateGate} class="space-y-3">
				<Input required bind:value={gateName} placeholder={t('gate.gateNamePlaceholder')} />
				<Input required bind:value={gateCode} placeholder={t('gate.gateCodePlaceholder')} mono />
				<Select bind:value={qrMode} options={[{ value: 'both', label: t('gate.qrModeBoth') }, { value: 'dynamic', label: t('gate.qrModeDynamic') }, { value: 'static', label: t('gate.qrModeStatic') }]} />
				<label class="flex items-center gap-2 text-[12px] font-medium text-[var(--dls-ink-primary)]">
					<input type="checkbox" bind:checked={staticRequiresPin} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
					{t('gate.staticPinLabel')}
				</label>
				<Button type="submit" variant="primary" class="w-full" disabled={!selectedSiteId}>
					{t('gate.addGateAction')}
				</Button>
			</form>

			<div class="divide-y divide-[var(--dls-border)] border-t border-[var(--dls-border)] pt-3">
				{#each gates as g (g.gate_id)}
					<div class="flex items-center justify-between gap-2 py-2.5">
						<div>
							<p class="text-[13px] font-semibold text-[var(--dls-ink-primary)]">
								{g.name} <span class="font-mono text-[11px] text-[var(--dls-ink-muted)]">({g.code})</span>
							</p>
							<Badge tone="neutral" class="mt-1">{g.gate_type} · {g.qr_mode ?? 'both'}</Badge>
						</div>
						<Button href="/gate/guard" variant="ghost" size="sm">{t('gate.gateQrBadge')}</Button>
					</div>
				{:else}
					<p class="dls-body-sm py-4 text-[var(--dls-ink-muted)]">{t('gate.noGatesYet')}</p>
				{/each}
			</div>
		</Card>

		<!-- 3. Legacy Destinations -->
		<Card padding="spacious" class="space-y-5">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('gate.destinationsSectionTitle')}</h2>
			<form onsubmit={handleCreateDestination} class="space-y-3">
				<Input required bind:value={destName} placeholder={t('gate.destNamePlaceholder')} />
				<Input required bind:value={destCode} placeholder={t('gate.destCodePlaceholder')} mono />
				<Input bind:value={destType} placeholder="flat / office / dock" />
				<Button type="submit" variant="primary" class="w-full" disabled={!selectedSiteId}>
					{t('gate.addDestAction')}
				</Button>
			</form>

			<div class="divide-y divide-[var(--dls-border)] border-t border-[var(--dls-border)] pt-3">
				{#each destinations as d (d.destination_id)}
					<div class="flex items-center justify-between gap-2 py-2.5">
						<span class="text-[13px] font-medium text-[var(--dls-ink-primary)]">{d.name}</span>
						<span class="font-mono text-[12px] text-[var(--dls-ink-muted)]">{d.code}</span>
					</div>
				{:else}
					<p class="dls-body-sm py-4 text-[var(--dls-ink-muted)]">{t('gate.noDestinationsYet')}</p>
				{/each}
			</div>
		</Card>
	</div>
</div>
