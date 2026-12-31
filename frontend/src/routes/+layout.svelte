<script lang="ts">
	import '../app.css';
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { api } from '$lib/api/client';
	import AuthView from '$lib/components/AuthView.svelte';
	import NotificationNudge from '$lib/components/NotificationNudge.svelte';
	import { Badge, Button, PageSkeleton, Select } from '$lib/dls';
	import { initFirebase } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import { syncGlobalAlertStream } from '$lib/notifications';
	import {
		activeTenant,
		appSession,
		bootstrapSession,
		enabledModules,
		initAuthListener,
		isSuperAdmin,
		selectTenant,
		signOut
	} from '$lib/stores/session';

	interface BeforeInstallPromptEvent extends Event {
		prompt: () => Promise<void>;
		userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
	}

	let { children } = $props();
	let mobileNavOpen = $state(false);
	let userMenuOpen = $state(false);
	let userMenuEl = $state<HTMLDivElement | null>(null);
	let topNavEl = $state<HTMLElement | null>(null);
	let topNavLinks = $state<Record<string, HTMLAnchorElement | null>>({});
	let topIndicatorX = $state(0);
	let topIndicatorScaleX = $state(0);
	let topIndicatorVisible = $state(false);
	let subNavEl = $state<HTMLDivElement | null>(null);
	let subNavLinks = $state<Record<string, HTMLAnchorElement | null>>({});
	let subIndicatorX = $state(0);
	let subIndicatorScaleX = $state(0);
	let subIndicatorVisible = $state(false);
	let deferredInstallPrompt = $state<BeforeInstallPromptEvent | null>(null);
	let isStandalone = $state(false);
	let installDismissed = $state(false);

	let pathname = $derived($page.url.pathname);
	let isPublicRoute = $derived(
		pathname.startsWith('/pass/') || pathname.startsWith('/gate/scan') || pathname.startsWith('/join/')
	);
	let isAnonymousOnlyRoute = $derived(
		pathname.startsWith('/pass/') || pathname.startsWith('/gate/scan')
	);

	type SectionKey = 'overview' | 'core' | 'gate' | 'pos' | 'admin' | null;
	let activeSection = $derived.by((): SectionKey => {
		if (pathname === '/') return 'overview';
		if (pathname.startsWith('/core')) return 'core';
		if (pathname.startsWith('/gate')) return 'gate';
		if (pathname.startsWith('/pos')) return 'pos';
		if (pathname.startsWith('/admin')) return 'admin';
		return null;
	});

	let subNavItems = $derived.by((): Array<{ href: string; label: string; prefix?: boolean }> => {
		if (activeSection === 'core') {
			return [
				{ href: '/core', label: t('nav.coreSettings') },
				{ href: '/core/units', label: t('nav.unitsRegistry'), prefix: true }
			];
		}
		if (activeSection === 'gate' && $enabledModules.has('gate')) {
			return [
				{ href: '/gate/resident', label: t('nav.residentPortal') },
				{ href: '/gate', label: t('nav.passesAndApprovals') },
				{ href: '/gate/guard', label: t('nav.guardDesk') },
				{ href: '/gate/setup', label: t('nav.sitesAndGates') }
			];
		}
		if (activeSection === 'pos' && $enabledModules.has('pos')) {
			return [
				{ href: '/pos', label: t('nav.orderAndKot') },
				{ href: '/pos/kitchen', label: t('nav.kitchenDisplay') },
				{ href: '/pos/invoices', label: t('nav.invoicesAndPrint') },
				{ href: '/pos/reports', label: t('nav.reportsAndGst') },
				{ href: '/pos/setup', label: t('nav.outletsAndMenu') }
			];
		}
		return [];
	});

	let userInitials = $derived.by(() => {
		const raw = $appSession.user?.user_name || $appSession.user?.user_email || 'PX';
		const parts = raw.trim().split(/\s+/);
		if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
		return raw.slice(0, 2).toUpperCase();
	});

	let tenantOptions = $derived(
		$appSession.tenants.map((tenantItem) => ({
			value: tenantItem.tenant_id,
			label: tenantItem.name,
			meta: tenantItem.member_role
		}))
	);

	onMount(() => {
		void initFirebase();

		const mq = window.matchMedia('(display-mode: standalone)');
		const syncStandalone = () => {
			isStandalone = mq.matches || (navigator as { standalone?: boolean }).standalone === true;
		};
		syncStandalone();
		try {
			installDismissed = sessionStorage.getItem('px_install_dismissed') === '1';
		} catch {
			// ignore storage restriction
		}

		const onBeforeInstall = (e: Event) => {
			e.preventDefault();
			deferredInstallPrompt = e as BeforeInstallPromptEvent;
		};
		const onInstalled = () => {
			deferredInstallPrompt = null;
			isStandalone = true;
		};
		const onDocClick = (e: MouseEvent) => {
			if (userMenuOpen && userMenuEl && !userMenuEl.contains(e.target as Node)) {
				userMenuOpen = false;
			}
		};
		mq.addEventListener('change', syncStandalone);
		window.addEventListener('beforeinstallprompt', onBeforeInstall);
		window.addEventListener('appinstalled', onInstalled);
		document.addEventListener('click', onDocClick);

		if (isAnonymousOnlyRoute) {
			return () => {
				mq.removeEventListener('change', syncStandalone);
				window.removeEventListener('beforeinstallprompt', onBeforeInstall);
				window.removeEventListener('appinstalled', onInstalled);
				document.removeEventListener('click', onDocClick);
			};
		}

		let cleanup: (() => void) | undefined;
		void initAuthListener().then((fn) => {
			cleanup = fn;
		});
		return () => {
			mq.removeEventListener('change', syncStandalone);
			window.removeEventListener('beforeinstallprompt', onBeforeInstall);
			window.removeEventListener('appinstalled', onInstalled);
			document.removeEventListener('click', onDocClick);
			syncGlobalAlertStream(null);
			cleanup?.();
		};
	});

	async function promptInstallApp() {
		if (!deferredInstallPrompt) return;
		userMenuOpen = false;
		await deferredInstallPrompt.prompt();
		const choice = await deferredInstallPrompt.userChoice;
		if (choice.outcome === 'accepted') {
			deferredInstallPrompt = null;
		}
	}

	function dismissInstallPrompt() {
		installDismissed = true;
		try {
			sessionStorage.setItem('px_install_dismissed', '1');
		} catch {
			// ignore
		}
	}

	$effect(() => {
		if (isPublicRoute || !$appSession.authSession || !$activeTenant?.tenant_id || !$enabledModules.has('gate')) {
			syncGlobalAlertStream(null);
			return;
		}
		syncGlobalAlertStream(api.gateNotificationStreamUrl());
	});

	$effect(() => {
		$page.url.pathname;
		mobileNavOpen = false;
		userMenuOpen = false;
	});

	function handleKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			mobileNavOpen = false;
			userMenuOpen = false;
		}
	}

	function isActive(href: string, prefix = false): boolean {
		return prefix ? pathname.startsWith(href) : pathname === href;
	}

	function updateTopIndicator() {
		if (!topNavEl || !activeSection) {
			topIndicatorVisible = false;
			return;
		}
		const link = topNavLinks[activeSection];
		if (!link) {
			topIndicatorVisible = false;
			return;
		}
		const navRect = topNavEl.getBoundingClientRect();
		const linkRect = link.getBoundingClientRect();
		if (navRect.width === 0) return;
		topIndicatorX = linkRect.left - navRect.left;
		topIndicatorScaleX = linkRect.width / navRect.width;
		topIndicatorVisible = true;
	}

	function updateSubIndicator() {
		if (!subNavEl || subNavItems.length === 0) {
			subIndicatorVisible = false;
			return;
		}
		const activeItem = subNavItems.find((item) => isActive(item.href, item.prefix));
		const link = activeItem ? subNavLinks[activeItem.href] : null;
		if (!link) {
			subIndicatorVisible = false;
			return;
		}
		const navRect = subNavEl.getBoundingClientRect();
		const linkRect = link.getBoundingClientRect();
		if (navRect.width === 0) return;
		subIndicatorX = linkRect.left - navRect.left + subNavEl.scrollLeft;
		subIndicatorScaleX = linkRect.width / navRect.width;
		subIndicatorVisible = true;
	}

	$effect(() => {
		activeSection;
		$enabledModules;
		$isSuperAdmin;
		queueMicrotask(() => updateTopIndicator());
	});

	$effect(() => {
		pathname;
		subNavItems;
		queueMicrotask(() => updateSubIndicator());
	});

	$effect(() => {
		const targets: HTMLElement[] = [];
		if (topNavEl) targets.push(topNavEl);
		if (subNavEl) targets.push(subNavEl);
		if (targets.length === 0) return;
		const ro = new ResizeObserver(() => {
			updateTopIndicator();
			updateSubIndicator();
		});
		for (const el of targets) ro.observe(el);
		return () => ro.disconnect();
	});
</script>

<svelte:window onkeydown={handleKeydown} />

{#if isPublicRoute}
	{@render children()}
{:else if !$appSession.initialized}
	<div class="min-h-screen bg-[var(--dls-bg-canvas)]">
		<div class="h-20 border-b border-[var(--dls-border)] bg-white">
			<div class="dls-container flex h-full items-center gap-3">
				<div class="h-9 w-9 rounded-none bg-[var(--dls-action-bg)] flex items-center justify-center font-mono text-xs font-bold text-white">
					{t('common.monogram')}
				</div>
				<span class="text-sm font-medium text-[var(--dls-ink-secondary)]">{t('common.loadingWorkspace')}</span>
			</div>
		</div>
		<div class="dls-container pt-12 pb-24">
			<PageSkeleton variant="dashboard" />
		</div>
	</div>
{:else if !$appSession.authSession}
	<AuthView />
{:else}
	<div class="min-h-screen flex flex-col bg-[var(--dls-bg-canvas)] text-[var(--dls-ink-primary)] overflow-x-clip min-w-0">
		<!-- Desktop Horizontal Top Navigation Bar (h-20) -->
		<header class="no-print hidden md:block sticky top-0 z-30 h-20 border-b border-[var(--dls-border)] bg-[var(--dls-bg-canvas)]">
			<div class="dls-container flex h-full items-center justify-between gap-6 min-w-0">
				<!-- Brand -->
				<a href="/?stay=1" class="flex items-center gap-3 text-[var(--dls-ink-primary)] shrink-0">
					<span class="flex h-9 w-9 items-center justify-center rounded-none bg-[var(--dls-action-bg)] font-mono text-xs font-bold tracking-tight text-white">
						{t('common.monogram')}
					</span>
					<span class="text-[17px] font-bold tracking-[-0.03em]">{t('common.appName')}</span>
				</a>

				<!-- Primary Horizontal Nav (with sliding GPU indicator) -->
				<nav
					bind:this={topNavEl}
					class="relative flex h-full items-center gap-8 text-[14px] min-w-0"
					aria-label={t('nav.overview')}
				>
					<a
						bind:this={topNavLinks.overview}
						href="/?stay=1"
						class="flex h-full items-center px-1 transition-colors whitespace-nowrap {activeSection === 'overview'
							? 'text-[#0A0A0B] font-semibold'
							: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
					>
						{t('nav.overview')}
					</a>
					<a
						bind:this={topNavLinks.core}
						href="/core"
						class="flex h-full items-center px-1 transition-colors whitespace-nowrap {activeSection === 'core'
							? 'text-[#0A0A0B] font-semibold'
							: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
					>
						{t('nav.core')}
					</a>
					{#if $enabledModules.has('gate')}
						<a
							bind:this={topNavLinks.gate}
							href="/gate/resident"
							class="flex h-full items-center px-1 transition-colors whitespace-nowrap {activeSection === 'gate'
								? 'text-[#0A0A0B] font-semibold'
								: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
						>
							{t('nav.gate')}
						</a>
					{/if}
					{#if $enabledModules.has('pos')}
						<a
							bind:this={topNavLinks.pos}
							href="/pos"
							class="flex h-full items-center px-1 transition-colors whitespace-nowrap {activeSection === 'pos'
								? 'text-[#0A0A0B] font-semibold'
								: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
						>
							{t('nav.pos')}
						</a>
					{/if}
					{#if $isSuperAdmin}
						<a
							bind:this={topNavLinks.admin}
							href="/admin"
							class="flex h-full items-center px-1 transition-colors whitespace-nowrap {activeSection === 'admin'
								? 'text-[var(--dls-accent)] font-semibold'
								: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-accent)]'}"
						>
							{t('nav.admin')}
						</a>
					{/if}
					<span
						aria-hidden="true"
						class="nav-indicator {activeSection === 'admin' ? 'bg-[var(--dls-accent)]' : 'bg-[#0A0A0B]'}"
						style="opacity: {topIndicatorVisible ? 1 : 0}; transform: translateX({topIndicatorX}px) scaleX({topIndicatorScaleX});"
					></span>
				</nav>

				<!-- Right Controls: Locked 44px Height Row -->
				<div class="flex items-center gap-3 shrink-0 min-w-0">
					{#if $appSession.tenants.length > 0}
						<Select
							id="tenant-select-desktop"
							ariaLabel={t('nav.activeWorkspace')}
							size="md"
							align="right"
							options={tenantOptions}
							value={$activeTenant?.tenant_id ?? ''}
							onchange={(e) => selectTenant((e.currentTarget as HTMLSelectElement).value)}
							class="w-[220px]"
							triggerClass="text-xs font-semibold"
						/>
					{/if}

					<Badge tone={$isSuperAdmin ? 'accent' : 'neutral'} size="md" class="hidden lg:inline-flex">
						{$isSuperAdmin ? t('nav.superAdminRole') : ($activeTenant?.member_role ?? t('nav.userRoleFallback'))}
					</Badge>

					<!-- User Menu Popover (44x44 square) -->
					<div class="relative shrink-0" bind:this={userMenuEl}>
						<button
							type="button"
							aria-label={t('nav.accountMenu')}
							aria-expanded={userMenuOpen}
							onclick={() => (userMenuOpen = !userMenuOpen)}
							class="btn-tactile flex h-11 w-11 items-center justify-center rounded-none border border-[var(--dls-border-strong)] bg-white text-xs font-bold text-[var(--dls-ink-primary)] hover:border-[var(--dls-ink-primary)] hover:bg-[var(--dls-bg-subtle)]"
						>
							{userInitials}
						</button>

						{#if userMenuOpen}
							<div
								role="menu"
								class="motion-popover motion-popover-right absolute right-0 mt-1 w-64 rounded-none border border-[var(--dls-ink-primary)] bg-white z-50 divide-y divide-[var(--dls-border)]"
							>
								<div class="px-4 py-3">
									<div class="text-sm font-semibold text-[var(--dls-ink-primary)] truncate">
										{$appSession.user?.user_name ?? t('common.active')}
									</div>
									<div class="text-xs text-[var(--dls-ink-muted)] truncate mt-0.5 font-mono">
										{$appSession.user?.user_email ?? $appSession.user?.user_mobile ?? ''}
									</div>
								</div>
								<div class="py-1.5 text-sm">
									<button
										type="button"
										onclick={() => {
											userMenuOpen = false;
											void bootstrapSession($appSession.authSession);
										}}
										class="flex w-full items-center px-4 py-2 text-left text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-subtle)] hover:text-[var(--dls-ink-primary)]"
									>
										{t('common.refresh')}
									</button>
									<a
										href="/dls"
										class="flex w-full items-center justify-between px-4 py-2 text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-subtle)] hover:text-[var(--dls-ink-primary)]"
									>
										<span>{t('nav.designSystem')}</span>
										<span class="font-mono text-[10px] text-[var(--dls-ink-muted)]">/dls</span>
									</a>
									{#if deferredInstallPrompt && !isStandalone && !installDismissed}
										<button
											type="button"
											onclick={() => void promptInstallApp()}
											class="flex w-full items-center px-4 py-2 text-left font-medium text-[var(--dls-ink-primary)] hover:bg-[var(--dls-bg-subtle)]"
										>
											{t('common.installApp')}
										</button>
									{/if}
								</div>
								<div class="p-2">
									<button
										type="button"
										onclick={() => {
											userMenuOpen = false;
											void signOut();
										}}
										class="btn-tactile flex w-full items-center justify-center rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] px-3 py-2 text-xs font-semibold text-[var(--dls-danger)] hover:bg-[#fbdce2]"
									>
										{t('common.signOut')}
									</button>
								</div>
							</div>
						{/if}
					</div>
				</div>
			</div>
		</header>

		<!-- Desktop Contextual Sub-Navigation Strip (h-12) -->
		{#if subNavItems.length > 0}
			<nav
				class="no-print hidden md:block h-12 border-b border-[var(--dls-border)] bg-[#FAFAFA]"
				aria-label={activeSection ?? ''}
			>
				<div bind:this={subNavEl} class="dls-container relative flex h-full items-center gap-7 overflow-x-auto min-w-0">
					{#each subNavItems as item (item.href)}
						<a
							bind:this={subNavLinks[item.href]}
							href={item.href}
							class="flex h-full items-center text-[13px] transition-colors whitespace-nowrap {isActive(item.href, item.prefix)
								? 'text-[#0A0A0B] font-semibold'
								: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
						>
							{item.label}
						</a>
					{/each}
					<span
						aria-hidden="true"
						class="nav-indicator bg-[#0A0A0B]"
						style="opacity: {subIndicatorVisible ? 1 : 0}; transform: translateX({subIndicatorX}px) scaleX({subIndicatorScaleX});"
					></span>
				</div>
			</nav>
		{/if}

		<!-- Mobile Header Bar -->
		<header class="no-print md:hidden flex h-16 items-center justify-between bg-[var(--dls-bg-canvas)] px-5 border-b border-[var(--dls-border)]">
			<div class="flex items-center gap-3 min-w-0">
				<button
					type="button"
					aria-label={t('common.openNavigation')}
					aria-expanded={mobileNavOpen}
					onclick={() => (mobileNavOpen = true)}
					class="btn-tactile rounded-none border border-[var(--dls-border-strong)] bg-white px-3 py-1.5 text-xs font-semibold text-[var(--dls-ink-primary)]"
				>
					{t('common.menu')}
				</button>
				<a href="/?stay=1" class="flex items-center gap-2 font-bold tracking-tight text-sm truncate text-[var(--dls-ink-primary)]">
					<span class="flex h-6 w-6 shrink-0 items-center justify-center rounded-none bg-[var(--dls-action-bg)] font-mono text-[10px] font-bold text-white">
						{t('common.monogram')}
					</span>
					<span class="truncate">{t('common.appName')}</span>
				</a>
			</div>
			{#if $activeTenant}
				<span class="rounded-none bg-[var(--dls-bg-subtle)] border border-[var(--dls-border)] px-2.5 py-1 text-xs font-medium text-[var(--dls-ink-secondary)] truncate max-w-[140px]">
					{$activeTenant.name}
				</span>
			{/if}
		</header>

		<!-- Mobile Navigation Drawer -->
		{#if mobileNavOpen}
			<div class="no-print fixed inset-0 z-50 md:hidden flex">
				<button
					type="button"
					aria-label={t('common.closeNavigation')}
					onclick={() => (mobileNavOpen = false)}
					class="motion-backdrop fixed inset-0 bg-[#0A0A0B]/40"
				></button>
				<aside class="motion-drawer-left relative z-10 w-72 max-w-[85vw] bg-[var(--dls-bg-rail)] text-[var(--dls-ink-primary)] flex flex-col h-full border-r border-[var(--dls-border)]">
					<div class="p-4 border-b border-[var(--dls-border)] flex items-center justify-between">
						<div class="flex items-center gap-2.5">
							<div class="h-7 w-7 rounded-none bg-[var(--dls-action-bg)] flex items-center justify-center font-mono text-xs font-bold text-white">
								{t('common.monogram')}
							</div>
							<span class="font-bold text-[var(--dls-ink-primary)] text-sm tracking-tight">{t('common.appName')}</span>
						</div>
						<button
							type="button"
							onclick={() => (mobileNavOpen = false)}
							class="btn-tactile rounded-none border border-[var(--dls-border-strong)] bg-white px-3 py-1 text-xs font-semibold text-[var(--dls-ink-secondary)]"
						>
							{t('common.close')}
						</button>
					</div>
					{@render mobileDrawerBody()}
				</aside>
			</div>
		{/if}

		<!-- Main Content (Single Canonical .dls-container) -->
		<main class="dls-container flex-1 min-w-0 pt-12 pb-24">
			<NotificationNudge />
			{#if $appSession.error}
				<div class="no-print motion-banner mb-6 rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-4 text-sm text-[#8f1329]">
					<strong class="font-semibold">{t('nav.apiConnectionIssue')}</strong> {$appSession.error}
				</div>
			{/if}
			{@render children()}
		</main>
	</div>
{/if}

{#snippet mobileDrawerBody()}
	<div class="p-4 border-b border-[var(--dls-border)]">
		<label for="tenant-select-mobile" class="dls-eyebrow block">
			{t('nav.activeWorkspace')}
		</label>
		{#if $appSession.tenants.length > 0}
			<Select
				id="tenant-select-mobile"
				ariaLabel={t('nav.activeWorkspace')}
				size="md"
				options={tenantOptions}
				value={$activeTenant?.tenant_id ?? ''}
				onchange={(e) => selectTenant((e.currentTarget as HTMLSelectElement).value)}
				class="mt-2"
				triggerClass="text-xs font-semibold"
			/>
		{:else}
			<div class="mt-2 text-xs text-[var(--dls-warn)] font-medium">{t('nav.noWorkspaceYet')}</div>
		{/if}
	</div>

	<nav class="flex-1 p-3 space-y-1 text-sm overflow-y-auto">
		<a
			href="/?stay=1"
			class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/')
				? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
				: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
		>
			{t('nav.overview')}
		</a>
		<a
			href="/core"
			class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/core')
				? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
				: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
		>
			{t('nav.coreSettings')}
		</a>
		<a
			href="/core/units"
			class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/core/units', true)
				? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
				: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
		>
			{t('nav.unitsRegistry')}
		</a>

		{#if $isSuperAdmin}
			<div class="pt-5 pb-1.5 px-3 dls-eyebrow text-[var(--dls-accent)]">
				{t('nav.platformAdminHeading')}
			</div>
			<a
				href="/admin"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/admin', true)
					? 'border-[var(--dls-accent)] bg-white text-[var(--dls-accent)] font-semibold'
					: 'border-transparent text-[var(--dls-ink-primary)] hover:bg-[var(--dls-accent-soft)]'}"
			>
				{t('nav.tenantsAndAdmins')}
			</a>
		{/if}

		{#if $enabledModules.has('gate')}
			<div class="pt-5 pb-1.5 px-3 dls-eyebrow">
				{t('nav.gateHeading')}
			</div>
			<a
				href="/gate/resident"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/gate/resident')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.residentPortal')}
			</a>
			<a
				href="/gate"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/gate')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.passesAndApprovals')}
			</a>
			<a
				href="/gate/guard"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/gate/guard')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.guardDesk')}
			</a>
			<a
				href="/gate/setup"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/gate/setup')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.sitesAndGates')}
			</a>
		{/if}

		{#if $enabledModules.has('pos')}
			<div class="pt-5 pb-1.5 px-3 dls-eyebrow">
				{t('nav.posHeading')}
			</div>
			<a
				href="/pos"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/pos')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.orderAndKot')}
			</a>
			<a
				href="/pos/kitchen"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/pos/kitchen')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.kitchenDisplay')}
			</a>
			<a
				href="/pos/invoices"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/pos/invoices')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.invoicesAndPrint')}
			</a>
			<a
				href="/pos/reports"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/pos/reports')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.reportsAndGst')}
			</a>
			<a
				href="/pos/setup"
				class="nav-link flex items-center rounded-none px-3 py-2 border-l-2 {isActive('/pos/setup')
					? 'border-[#0A0A0B] bg-white text-[#0A0A0B] font-semibold'
					: 'border-transparent text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{t('nav.outletsAndMenu')}
			</a>
		{/if}
	</nav>

	<div class="p-4 border-t border-[var(--dls-border)] text-xs space-y-3">
		{#if deferredInstallPrompt && !isStandalone && !installDismissed}
			<div class="flex items-center gap-1.5 border border-[var(--dls-border)] bg-white p-1.5">
				<button
					type="button"
					onclick={() => void promptInstallApp()}
					class="btn-tactile flex-1 rounded-none bg-[var(--dls-action-bg)] px-2.5 py-1.5 text-xs font-semibold text-white hover:bg-[var(--dls-action-hover)]"
				>
					{t('common.installApp')}
				</button>
				<button
					type="button"
					aria-label={t('common.dismiss')}
					onclick={dismissInstallPrompt}
					class="rounded-none px-2 py-1 text-xs font-bold text-[var(--dls-ink-muted)] hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]"
				>
					×
				</button>
			</div>
		{/if}
		<div>
			<div class="font-semibold text-[var(--dls-ink-primary)] truncate">{$appSession.user?.user_name ?? t('common.active')}</div>
			<div class="text-[var(--dls-ink-muted)] truncate mt-0.5">
				{$appSession.user?.user_email ?? $appSession.user?.user_mobile ?? ''}
			</div>
		</div>
		<div class="flex gap-2">
			<Button variant="secondary" size="sm" class="flex-1" onclick={() => void bootstrapSession($appSession.authSession)}>
				{t('common.refresh')}
			</Button>
			<Button variant="danger" size="sm" class="flex-1" onclick={() => void signOut()}>
				{t('common.signOut')}
			</Button>
		</div>
		<div class="pt-2 border-t border-[var(--dls-border)] flex items-center justify-between text-[11px]">
			<a href="/dls" class="text-[var(--dls-ink-muted)] hover:text-[var(--dls-ink-primary)] font-medium">
				{t('nav.designSystem')}
			</a>
			<span class="font-mono text-[var(--dls-ink-muted)]">v2.2</span>
		</div>
	</div>
{/snippet}
