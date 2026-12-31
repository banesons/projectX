<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { AuditLog, TenantMembership, TenantModule, User } from '$lib/api/types';
	import TenantLocationFields from '$lib/components/TenantLocationFields.svelte';
	import UserStatusBadge from '$lib/components/UserStatusBadge.svelte';
	import {
		Badge,
		Button,
		Card,
		DataTable,
		Input,
		PageHeader,
		Section,
		Select
	} from '$lib/dls';
	import { getFcmWebToken, getFirebaseInstallationId, onForegroundFcmMessage } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import {
		disablePushSubscription,
		enableNotifications,
		isPushSubscribed,
		notificationState,
		sendTestNotification,
		vapidEnabled
	} from '$lib/notifications';
	import {
		activeTenant,
		appSession,
		bootstrapSession,
		enabledModules,
		isSuperAdmin,
		selectTenant
	} from '$lib/stores/session';

	let profileName = $state('');
	let profileMobile = $state('');
	let profileEmail = $state('');
	let profileSaving = $state(false);

	// New tenant form
	let tenantName = $state('');
	let tenantSlug = $state('');
	let slugManuallyEdited = $state(false);
	let tenantGstin = $state('');
	let tenantStateCode = $state('27');
	let enableGate = $state(true);
	let enablePos = $state(true);
	let newAddressLine1 = $state('');
	let newAddressLine2 = $state('');
	let newCity = $state('');
	let newState = $state('');
	let newPincode = $state('');
	let newLatitude = $state('');
	let newLongitude = $state('');
	let newGeofenceRadius = $state(200);
	let creatingTenant = $state(false);

	// Active workspace location edit
	let editAddressLine1 = $state('');
	let editAddressLine2 = $state('');
	let editCity = $state('');
	let editState = $state('');
	let editPincode = $state('');
	let editLatitude = $state('');
	let editLongitude = $state('');
	let editGeofenceRadius = $state(200);
	let savingWorkspaceLoc = $state(false);
	let syncedTenantId = $state('');

	// Tenant staff / lookup / modules / audit
	let memberships = $state<TenantMembership[]>([]);
	let modules = $state<TenantModule[]>([]);
	let auditLogs = $state<AuditLog[]>([]);
	let memberName = $state('');
	let memberMobile = $state('');
	let memberEmail = $state('');
	let memberRole = $state('guard');
	let savingMember = $state(false);

	let lookupMode = $state<'mobile' | 'email'>('mobile');
	let lookupQuery = $state('');
	let lookupResult = $state<User | null>(null);
	let lookingUp = $state(false);

	// Push & FCM diagnostics
	let fcmToken = $state<string | null>(null);
	let fid = $state<string | null>(null);
	let loadingFcm = $state(false);
	let foregroundFcmToast = $state<string | null>(null);
	let unsubFcm: (() => void) | null = null;
	let testingPush = $state(false);

	let feedback = $state('');
	let errorMsg = $state('');

	function slugify(val: string): string {
		return val
			.toLowerCase()
			.trim()
			.replace(/[^a-z0-9]+/g, '-')
			.replace(/^-+|-+$/g, '')
			.slice(0, 64);
	}

	function parseOptionalPair(latStr: string, lngStr: string): { lat: number | null; lng: number | null } {
		const a = latStr.trim();
		const b = lngStr.trim();
		if (!a && !b) return { lat: null, lng: null };
		if (!a || !b) throw new Error(t('core.coordsPairError'));
		const lat = Number(a);
		const lng = Number(b);
		if (!Number.isFinite(lat) || !Number.isFinite(lng)) {
			throw new Error(t('core.coordsPairError'));
		}
		return { lat, lng };
	}

	async function loadTenantScopedData() {
		if (!$activeTenant) {
			memberships = [];
			modules = [];
			auditLogs = [];
			return;
		}
		try {
			const [m, mods, logs] = await Promise.all([
				api.listMemberships().catch(() => [] as TenantMembership[]),
				api.listModules().catch(() => [] as TenantModule[]),
				api.listAuditLogs().catch(() => [] as AuditLog[])
			]);
			memberships = m;
			modules = mods;
			auditLogs = logs;
		} catch {
			// Ignore scoped partial errors
		}
	}

	async function saveProfile(e: Event) {
		e.preventDefault();
		profileSaving = true;
		feedback = '';
		errorMsg = '';
		try {
			await api.updateMe({
				user_name: profileName.trim(),
				user_mobile: profileMobile.trim() || null,
				user_email: profileEmail.trim() || null
			});
			await bootstrapSession($appSession.authSession);
			feedback = t('core.profileSaved');
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			profileSaving = false;
		}
	}

	async function createTenant(e: Event) {
		e.preventDefault();
		creatingTenant = true;
		feedback = '';
		errorMsg = '';
		try {
			const pair = parseOptionalPair(newLatitude, newLongitude);
			const chosenModules = [
				...(enableGate ? ['gate'] : []),
				...(enablePos ? ['pos'] : [])
			];
			const created = await api.createTenant({
				name: tenantName.trim(),
				slug: tenantSlug.trim() || slugify(tenantName),
				gstin: tenantGstin.trim() || null,
				state_code: tenantStateCode.trim() || '27',
				address_line1: newAddressLine1.trim() || null,
				address_line2: newAddressLine2.trim() || null,
				city: newCity.trim() || null,
				state: newState.trim() || null,
				pincode: newPincode.trim() || null,
				latitude: pair.lat,
				longitude: pair.lng,
				geofence_radius_m: Number(newGeofenceRadius) || 200,
				modules: chosenModules
			});
			await bootstrapSession($appSession.authSession);
			selectTenant(created.tenant_id);
			tenantName = '';
			tenantSlug = '';
			slugManuallyEdited = false;
			tenantGstin = '';
			newAddressLine1 = '';
			newAddressLine2 = '';
			newCity = '';
			newState = '';
			newPincode = '';
			newLatitude = '';
			newLongitude = '';
			feedback = t('core.createdWorkspaceMsg', { name: created.name });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			creatingTenant = false;
		}
	}

	async function saveWorkspaceLocation(e: Event) {
		e.preventDefault();
		if (!$activeTenant) return;
		savingWorkspaceLoc = true;
		feedback = '';
		errorMsg = '';
		try {
			const pair = parseOptionalPair(editLatitude, editLongitude);
			const updated = await api.updateCurrentTenant({
				address_line1: editAddressLine1.trim() || null,
				address_line2: editAddressLine2.trim() || null,
				city: editCity.trim() || null,
				state: editState.trim() || null,
				pincode: editPincode.trim() || null,
				latitude: pair.lat,
				longitude: pair.lng,
				clear_location: pair.lat === null && pair.lng === null,
				geofence_radius_m: Number(editGeofenceRadius) || 200
			});
			await bootstrapSession($appSession.authSession);
			feedback = t('core.updatedWorkspaceMsg', { name: updated.name });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			savingWorkspaceLoc = false;
		}
	}

	async function toggleModule(moduleKey: string, currentEnabled: boolean) {
		feedback = '';
		errorMsg = '';
		try {
			await api.upsertModule({
				module_key: moduleKey,
				is_enabled: !currentEnabled
			});
			await bootstrapSession($appSession.authSession);
			await loadTenantScopedData();
			feedback = !currentEnabled
				? t('core.moduleEnabledMsg', { mod: moduleKey })
				: t('core.moduleDisabledMsg', { mod: moduleKey });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function saveMembership(e: Event) {
		e.preventDefault();
		savingMember = true;
		feedback = '';
		errorMsg = '';
		try {
			await api.upsertMembership({
				user_name: memberName.trim(),
				user_mobile: memberMobile.trim() || null,
				user_email: memberEmail.trim() || null,
				role: memberRole,
				is_active: true
			});
			memberName = '';
			memberMobile = '';
			memberEmail = '';
			await loadTenantScopedData();
			feedback = t('core.memberSavedMsg');
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			savingMember = false;
		}
	}

	async function runLookup(e: Event) {
		e.preventDefault();
		lookingUp = true;
		errorMsg = '';
		lookupResult = null;
		try {
			lookupResult = await api.lookupUser(
				lookupMode === 'mobile' ? { mobile: lookupQuery.trim() } : { email: lookupQuery.trim() }
			);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			lookingUp = false;
		}
	}

	async function refreshFcmDiagnostics() {
		loadingFcm = true;
		try {
			const [tokenRes, fidRes] = await Promise.all([
				getFcmWebToken(),
				getFirebaseInstallationId()
			]);
			fcmToken = tokenRes;
			fid = fidRes;
		} finally {
			loadingFcm = false;
		}
	}

	async function triggerTestPush() {
		testingPush = true;
		feedback = '';
		errorMsg = '';
		try {
			const res = await api.testPushNotification();
			await sendTestNotification();
			feedback = t('core.testPushSent', {
				sse: res.sseDelivered ? t('common.yes') : t('common.no'),
				sent: res.sent,
				failed: res.failed
			});
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			testingPush = false;
		}
	}

	let enabledModuleSet = $derived($enabledModules);

	let userInitials = $derived.by(() => {
		const raw = ($appSession.user?.user_name || $appSession.user?.user_email || 'PX').trim();
		const parts = raw.split(/\s+/).filter(Boolean);
		if (parts.length >= 2) return `${parts[0][0]}${parts[1][0]}`.toUpperCase();
		return raw.slice(0, 2).toUpperCase();
	});

	function isModEnabled(modKey: string): boolean {
		const mod = modules.find((m) => m.module_key === modKey);
		if (mod) return mod.is_enabled;
		return enabledModuleSet.has(modKey);
	}

	async function copyText(val: string | null) {
		if (!val) return;
		await navigator.clipboard.writeText(val);
		feedback = t('common.copied');
	}

	$effect(() => {
		const u = $appSession.user;
		if (u && !profileName && !profileEmail && !profileMobile) {
			profileName = u.user_name ?? '';
			profileMobile = u.user_mobile ?? '';
			profileEmail = u.user_email ?? '';
		}
	});

	$effect(() => {
		const tnt = $activeTenant;
		if (tnt && tnt.tenant_id !== syncedTenantId) {
			syncedTenantId = tnt.tenant_id;
			editAddressLine1 = tnt.address_line1 ?? '';
			editAddressLine2 = tnt.address_line2 ?? '';
			editCity = tnt.city ?? '';
			editState = tnt.state ?? '';
			editPincode = tnt.pincode ?? '';
			editLatitude = tnt.latitude != null ? String(tnt.latitude) : '';
			editLongitude = tnt.longitude != null ? String(tnt.longitude) : '';
			editGeofenceRadius = tnt.geofence_radius_m ?? 200;
			void loadTenantScopedData();
		}
	});

	onMount(() => {
		if ($notificationState.permission === 'granted') {
			void refreshFcmDiagnostics();
		}
		unsubFcm = onForegroundFcmMessage((payload) => {
			foregroundFcmToast = `${payload.title ?? 'FCM'}: ${payload.body ?? ''}`;
		});
	});

	onDestroy(() => {
		unsubFcm?.();
	});
</script>

<div class="space-y-12">
	<PageHeader
		eyebrow={t('core.eyebrow')}
		title={t('core.title')}
		subtitle={t('core.subtitle')}
	>
		{#snippet actions()}
			{#if $activeTenant}
				<Badge tone="neutral" size="md">{t('core.activeWorkspaceBadge')} {$activeTenant.name}</Badge>
			{/if}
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

	<!-- Monumental Profile Hero Band -->
	{#if $appSession.user}
		<section class="dls-enter dls-bg-grid-nodes dls-hero-wash border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] grid grid-cols-1 lg:grid-cols-12 min-w-0">
			<div class="lg:col-span-7 p-8 sm:p-10 lg:p-12 flex flex-col sm:flex-row sm:items-center gap-6 border-b lg:border-b-0 lg:border-r border-[var(--dls-border)] min-w-0">
				<div class="h-16 w-16 shrink-0 rounded-none bg-[var(--dls-action-bg)] text-white font-mono text-xl font-bold flex items-center justify-center">
					{userInitials}
				</div>
				<div class="space-y-3 min-w-0">
					<h2 class="dls-h1 break-words">{$appSession.user.user_name || $appSession.user.user_email || t('common.appName')}</h2>
					<div class="flex flex-wrap items-center gap-2">
						<UserStatusBadge user={$appSession.user} />
						{#if $activeTenant?.member_role}
							<Badge tone="neutral">{$activeTenant.member_role}</Badge>
						{/if}
						{#if $isSuperAdmin}
							<Badge tone="accent" dot>{t('nav.superAdminRole')}</Badge>
						{/if}
					</div>
				</div>
			</div>

			<div class="lg:col-span-5 divide-y divide-[var(--dls-border)] min-w-0 flex flex-col justify-center">
				<div class="px-8 py-5 flex items-baseline justify-between gap-4 min-w-0">
					<span class="dls-eyebrow shrink-0">{t('core.profileContactLabel')}</span>
					<span class="font-mono text-xs sm:text-[13px] text-[var(--dls-ink-primary)] truncate">
						{$appSession.user.user_email || $appSession.user.user_mobile || '—'}
					</span>
				</div>
				<div class="px-8 py-5 flex items-baseline justify-between gap-4 min-w-0">
					<span class="dls-eyebrow shrink-0">{t('core.profileAccountTypeLabel')}</span>
					<span class="font-mono text-xs sm:text-[13px] text-[var(--dls-ink-primary)] uppercase tracking-wide truncate">
						{$appSession.user.accountType || 'standard'}
					</span>
				</div>
				<div class="px-8 py-5 flex items-baseline justify-between gap-4 min-w-0">
					<span class="dls-eyebrow shrink-0">{t('core.profileWorkspaceLabel')}</span>
					<span class="font-mono text-xs sm:text-[13px] text-[var(--dls-ink-primary)] truncate">
						{$activeTenant ? `/${$activeTenant.slug}` : t('core.profileNoWorkspace')}
					</span>
				</div>
			</div>
		</section>
	{/if}

	<!-- Profile & Notifications -->
	<div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
		<Card padding="spacious">
			<div class="mb-5 flex flex-wrap items-center justify-between gap-2">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.masterProfileTitle')}</h2>
				{#if $appSession.user}
					<UserStatusBadge user={$appSession.user} />
				{/if}
			</div>

			<form onsubmit={saveProfile} class="space-y-4">
				<Input label={t('core.displayNameLabel')} bind:value={profileName} required />
				<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
					<Input
						label={t('core.mobileLabel')}
						bind:value={profileMobile}
						placeholder={t('core.mobilePlaceholder')}
					/>
					<Input label={t('core.emailLabel')} type="email" bind:value={profileEmail} />
				</div>
				<Button type="submit" variant="primary" disabled={profileSaving}>
					{profileSaving ? t('common.saving') : t('core.saveProfile')}
				</Button>
			</form>
		</Card>

		<Card padding="spacious" class="space-y-5">
			<div>
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.pushTitle')}</h2>
				<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">{t('core.pushSubtitle')}</p>
			</div>

			<div class="flex flex-wrap items-center gap-2">
				<Badge tone={$notificationState.permission === 'granted' ? 'ok' : 'warn'} dot>
					{$notificationState.permission}
				</Badge>
				<Badge tone={$isPushSubscribed ? 'ok' : 'neutral'}>
					{$isPushSubscribed ? t('resident.pushAlertsOn') : t('notifications.pendingTitle')}
				</Badge>
				{#if $vapidEnabled}
					<Badge tone="neutral">VAPID</Badge>
				{/if}
			</div>

			<div class="flex flex-wrap gap-2">
				{#if $notificationState.permission !== 'granted'}
					<Button variant="primary" size="sm" onclick={enableNotifications}>
						{t('notifications.enableAction')}
					</Button>
				{:else if !$isPushSubscribed}
					<Button variant="primary" size="sm" onclick={enableNotifications}>
						{t('notifications.registerWebPush')}
					</Button>
				{:else}
					<Button variant="secondary" size="sm" onclick={disablePushSubscription}>
						{t('common.revoke')}
					</Button>
				{/if}
				<Button variant="accent" size="sm" onclick={triggerTestPush} disabled={testingPush}>
					{t('core.sendTestPush')}
				</Button>
			</div>

			{#if foregroundFcmToast}
				<Card padding="default" class="border-[#f8cdb9] bg-[var(--dls-accent-soft)]">
					<p class="text-[12px] font-medium text-[var(--dls-accent)]">{foregroundFcmToast}</p>
				</Card>
			{/if}

			{#if $notificationState.permission === 'granted'}
				<div class="space-y-3 border-t border-[var(--dls-border)] pt-4">
					<div class="flex items-center justify-between gap-2">
						<span class="dls-eyebrow">{t('core.fcmTokenLabel')}</span>
						<Button variant="ghost" size="sm" onclick={refreshFcmDiagnostics} disabled={loadingFcm}>
							{loadingFcm ? t('core.fcmLoading') : t('core.refreshFcmToken')}
						</Button>
					</div>
					<div class="flex items-center justify-between gap-2 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-3 py-2">
						<code class="truncate font-mono text-[11px] text-[var(--dls-ink-secondary)]">
							{fcmToken ?? t('core.fcmUnavailable')}
						</code>
						{#if fcmToken}
							<Button variant="ghost" size="sm" onclick={() => copyText(fcmToken)}>{t('common.copy')}</Button>
						{/if}
					</div>
					<div class="flex items-center justify-between gap-2 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-3 py-2">
						<span class="text-[11px] font-medium text-[var(--dls-ink-muted)]">{t('core.fidLabel')}:</span>
						<code class="truncate font-mono text-[11px] text-[var(--dls-ink-secondary)]">
							{fid ?? t('core.fidUnavailable')}
						</code>
						{#if fid}
							<Button variant="ghost" size="sm" onclick={() => copyText(fid)}>{t('common.copy')}</Button>
						{/if}
					</div>
				</div>
			{:else}
				<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('core.notificationsNotGranted')}</p>
			{/if}
		</Card>
	</div>

	<!-- Active Workspace Location & Modules -->
	{#if $activeTenant}
		<div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
			<Card padding="spacious" class="lg:col-span-2">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.activeWorkspaceTitle')}</h2>
				<p class="dls-body-sm mt-1 mb-5 text-[var(--dls-ink-secondary)]">{t('core.activeWorkspaceHint')}</p>

				<form onsubmit={saveWorkspaceLocation} class="space-y-4">
					<TenantLocationFields
						bind:addressLine1={editAddressLine1}
						bind:addressLine2={editAddressLine2}
						bind:city={editCity}
						bind:stateName={editState}
						bind:pincode={editPincode}
						bind:latitude={editLatitude}
						bind:longitude={editLongitude}
						bind:geofenceRadiusM={editGeofenceRadius}
						showAddressLine2
					/>
					<Button type="submit" variant="primary" disabled={savingWorkspaceLoc}>
						{savingWorkspaceLoc ? t('common.saving') : t('core.saveWorkspaceLocation')}
					</Button>
				</form>
			</Card>

			<Card padding="spacious" class="space-y-5">
				<div>
					<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.modulesTitle')}</h2>
					<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">{t('core.modulesSubtitle')}</p>
				</div>

				<div class="space-y-3">
					{#each ['gate', 'pos'] as modKey}
						<div class="flex items-center justify-between gap-3 rounded-none border border-[var(--dls-border)] p-3.5">
							<div>
								<p class="text-[14px] font-semibold uppercase tracking-wide text-[var(--dls-ink-primary)]">{modKey}</p>
								<Badge tone={isModEnabled(modKey) ? 'ok' : 'neutral'} dot class="mt-1">
									{isModEnabled(modKey) ? t('common.active') : t('common.inactive')}
								</Badge>
							</div>
							<Button
								variant={isModEnabled(modKey) ? 'secondary' : 'primary'}
								size="sm"
								onclick={() => toggleModule(modKey, isModEnabled(modKey))}
							>
								{isModEnabled(modKey) ? t('admin.suspend') : t('admin.activate')}
							</Button>
						</div>
					{/each}
				</div>
			</Card>
		</div>
	{/if}

	<!-- Create New Workspace -->
	<Section title={t('core.createTenantTitle')}>
		<Card padding="spacious">
			<form onsubmit={createTenant} class="space-y-5">
				<div class="grid grid-cols-1 gap-4 md:grid-cols-4">
					<Input
						label={t('core.workspaceNameLabel')}
						value={tenantName}
						oninput={(e) => {
							tenantName = (e.currentTarget as HTMLInputElement).value;
							if (!slugManuallyEdited) tenantSlug = slugify(tenantName);
						}}
						placeholder={t('core.workspaceNamePlaceholder')}
						required
					/>
					<div class="space-y-1.5">
						<div class="flex items-center justify-between">
							<label for="core-slug" class="text-[12px] font-semibold text-[var(--dls-ink-primary)]">
								{t('core.slugLabel')}
							</label>
							{#if slugManuallyEdited}
								<button
									type="button"
									class="text-[11px] font-medium text-[var(--dls-accent)] hover:underline"
									onclick={() => {
										slugManuallyEdited = false;
										tenantSlug = slugify(tenantName);
									}}
								>
									{t('core.slugReset')}
								</button>
							{/if}
						</div>
						<input
							id="core-slug"
							type="text"
							value={tenantSlug}
							oninput={(e) => {
								slugManuallyEdited = true;
								tenantSlug = (e.currentTarget as HTMLInputElement).value;
							}}
							placeholder={t('core.slugPlaceholder')}
							class="w-full rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] px-3 py-2 font-mono text-[13px] text-[var(--dls-ink-primary)] focus:border-[var(--dls-ink-primary)] focus:outline-none"
						/>
						<p class="text-[11px] text-[var(--dls-ink-muted)]">{t('core.slugHint')}</p>
					</div>
					<Input
						label={t('core.gstinOptionalLabel')}
						bind:value={tenantGstin}
						placeholder={t('core.gstinPlaceholder')}
						mono
					/>
					<Input
						label={t('core.stateCodeLabel')}
						bind:value={tenantStateCode}
						placeholder={t('core.stateCodePlaceholder')}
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
					bind:addressLine1={newAddressLine1}
					bind:addressLine2={newAddressLine2}
					bind:city={newCity}
					bind:stateName={newState}
					bind:pincode={newPincode}
					bind:latitude={newLatitude}
					bind:longitude={newLongitude}
					bind:geofenceRadiusM={newGeofenceRadius}
					showAddressLine2
				/>

				<Button type="submit" variant="primary" disabled={creatingTenant}>
					{creatingTenant ? t('common.saving') : t('core.createWorkspaceAction')}
				</Button>
			</form>
		</Card>
	</Section>

	<!-- Staff & Lookup -->
	<div class="grid grid-cols-1 gap-6 lg:grid-cols-3">
		<Card padding="spacious" class="lg:col-span-2 space-y-5">
			<div>
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.staffRolesTitle')}</h2>
				<p class="dls-body-sm mt-1 text-[var(--dls-ink-secondary)]">{t('core.staffRolesSubtitle')}</p>
			</div>

			<form onsubmit={saveMembership} class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
				<Input placeholder={t('core.staffNamePlaceholder')} bind:value={memberName} required />
				<Input placeholder={t('core.staffMobilePlaceholder')} bind:value={memberMobile} />
				<Input placeholder={t('core.emailOptionalPlaceholder')} type="email" bind:value={memberEmail} />
				<Select bind:value={memberRole} options={['owner', 'admin', 'manager', 'guard', 'cashier', 'kitchen', 'host', 'viewer'].map((r) => ({ value: r, label: r }))} />
				<div class="sm:col-span-2 lg:col-span-4">
					<Button type="submit" variant="primary" size="sm" disabled={savingMember || !$activeTenant}>
						{savingMember ? t('common.saving') : t('core.saveMemberAction')}
					</Button>
				</div>
			</form>

			{#if memberships.length === 0}
				<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('core.noMembershipsYet')}</p>
			{:else}
				<DataTable
					headers={[
						{ key: 'member', label: t('core.tableHeaderMember') },
						{ key: 'contact', label: t('core.tableHeaderContact') },
						{ key: 'role', label: t('core.tableHeaderRole') },
						{ key: 'status', label: t('core.tableHeaderStatus') }
					]}
				>
					{#each memberships as m}
						<tr>
							<td class="px-3 py-2.5 font-medium text-[var(--dls-ink-primary)]">
								{m.user?.user_name ?? m.user_id}
							</td>
							<td class="px-3 py-2.5 font-mono text-[12px] text-[var(--dls-ink-secondary)]">
								{m.user?.user_mobile || m.user?.user_email || '—'}
							</td>
							<td class="px-3 py-2.5">
								<Badge tone="neutral">{m.role}</Badge>
							</td>
							<td class="px-3 py-2.5">
								<Badge tone={m.is_active ? 'ok' : 'neutral'} dot>
									{m.is_active ? t('common.active') : t('common.inactive')}
								</Badge>
							</td>
						</tr>
					{/each}
				</DataTable>
			{/if}
		</Card>

		<Card padding="spacious" class="space-y-4">
			<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('core.lookupTitle')}</h2>
			<form onsubmit={runLookup} class="space-y-3">
				<div class="flex gap-2">
					<Button
						variant={lookupMode === 'mobile' ? 'primary' : 'secondary'}
						size="sm"
						onclick={() => (lookupMode = 'mobile')}
					>
						{t('core.lookupByMobile')}
					</Button>
					<Button
						variant={lookupMode === 'email' ? 'primary' : 'secondary'}
						size="sm"
						onclick={() => (lookupMode = 'email')}
					>
						{t('core.lookupByEmail')}
					</Button>
				</div>
				<Input
					bind:value={lookupQuery}
					placeholder={lookupMode === 'mobile' ? t('core.staffMobilePlaceholder') : t('core.emailLabel')}
					required
				/>
				<Button type="submit" variant="primary" size="sm" disabled={lookingUp || !$activeTenant}>
					{t('core.lookupAction')}
				</Button>
			</form>

			{#if lookupResult}
				<Card padding="default" surface="subtle" class="space-y-2">
					<div class="flex items-center justify-between gap-2">
						<p class="font-semibold text-[var(--dls-ink-primary)]">{lookupResult.user_name}</p>
						<UserStatusBadge user={lookupResult} />
					</div>
					<p class="font-mono text-[12px] text-[var(--dls-ink-secondary)]">
						{lookupResult.user_mobile || lookupResult.user_email || '—'}
					</p>
				</Card>
			{/if}
		</Card>
	</div>

	<!-- Audit Logs -->
	<Section title={t('core.auditLogsTitle', { count: auditLogs.length })}>
		{#if auditLogs.length === 0}
			<Card padding="default">
				<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('core.auditLogsEmpty')}</p>
			</Card>
		{:else}
			<Card padding="none">
				<DataTable
					headers={[
						{ key: 'time', label: t('core.tableHeaderTime') },
						{ key: 'module', label: t('core.tableHeaderModule') },
						{ key: 'action', label: t('core.tableHeaderAction') },
						{ key: 'entity', label: t('core.tableHeaderEntity') }
					]}
				>
					{#each auditLogs as log}
						<tr>
							<td class="px-4 py-2.5 font-mono text-[12px] text-[var(--dls-ink-muted)]">
								{new Date(log.created_at).toLocaleString()}
							</td>
							<td class="px-4 py-2.5">
								<Badge tone="neutral">{log.module_key}</Badge>
							</td>
							<td class="px-4 py-2.5 font-medium text-[var(--dls-ink-primary)]">{log.action}</td>
							<td class="px-4 py-2.5 font-mono text-[12px] text-[var(--dls-ink-secondary)]">
								{log.entity_type}{log.entity_id ? ` · ${log.entity_id.slice(0, 8)}` : ''}
							</td>
						</tr>
					{/each}
				</DataTable>
			</Card>
		{/if}
	</Section>
</div>
