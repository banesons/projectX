<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { api } from '$lib/api/client';
	import type { WorkspaceDashboardResponse } from '$lib/api/types';
	import UserStatusBadge from '$lib/components/UserStatusBadge.svelte';
	import {
		Badge,
		Button,
		Card,
		EmptyState,
		MetricGrid,
		PageHeader,
		PageSkeleton,
		Section,
		StatMetric
	} from '$lib/dls';
	import { t } from '$lib/i18n';
	import { formatPaise } from '$lib/money';
	import { activeTenant, appSession, enabledModules, isSuperAdmin } from '$lib/stores/session';

	let dashboard = $state<WorkspaceDashboardResponse | null>(null);
	let loadingDashboard = $state(false);
	let dashboardError = $state('');
	let routingDesk = $state(false);
	let loadedTenantKey = $state('');
	let autoRoutedForKey = $state('');

	async function loadDashboard() {
		if (!$activeTenant) {
			dashboard = null;
			return;
		}
		loadingDashboard = true;
		dashboardError = '';
		try {
			dashboard = await api.getDashboard();
		} catch (e) {
			dashboardError = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loadingDashboard = false;
		}
	}

	async function maybeAutoRouteByRole(tenantId: string, role: string | undefined) {
		if (autoRoutedForKey === `${tenantId}:${role ?? ''}`) return;
		autoRoutedForKey = `${tenantId}:${role ?? ''}`;

		const stayParam = $page.url.searchParams.get('stay');
		if (stayParam === '1' || $isSuperAdmin) return;
		if (!role || ['owner', 'admin', 'manager'].includes(role)) return;

		routingDesk = true;
		try {
			if (role === 'guard' && $enabledModules.has('gate')) {
				await goto('/gate/guard', { replaceState: true });
				return;
			}
			if (role === 'kitchen' && $enabledModules.has('pos')) {
				await goto('/pos/kitchen', { replaceState: true });
				return;
			}
			if (role === 'cashier' && $enabledModules.has('pos')) {
				await goto('/pos', { replaceState: true });
				return;
			}
			if (role === 'viewer' && $enabledModules.has('gate')) {
				const units = await api.listMyUnits();
				if (units.length > 0) {
					await goto('/gate/resident', { replaceState: true });
					return;
				}
			}
		} catch {
			// Fall back to executive overview cleanly
		} finally {
			routingDesk = false;
		}
	}

	$effect(() => {
		const tenant = $activeTenant;
		if (!$appSession.initialized || !$appSession.user) return;
		if (!tenant) {
			loadedTenantKey = '';
			dashboard = null;
			return;
		}
		const key = `${tenant.tenant_id}:${tenant.member_role ?? ''}`;
		if (key !== loadedTenantKey) {
			loadedTenantKey = key;
			void maybeAutoRouteByRole(tenant.tenant_id, tenant.member_role);
			void loadDashboard();
		}
	});
</script>

{#if routingDesk}
	<Card padding="spacious" class="my-12 text-center">
		<p class="dls-body-sm font-medium text-[var(--dls-ink-secondary)]">{t('dashboard.openingDesk')}</p>
	</Card>
{:else}
	<div class="space-y-16 min-w-0">
		<PageHeader
			eyebrow={t('dashboard.eyebrow')}
			title={t('dashboard.title')}
			titleMuted={t('dashboard.titleMuted')}
			subtitle={t('dashboard.subtitle')}
			size="display"
		>
			{#snippet actions()}
				{#if $activeTenant}
					<span class="font-mono text-xs text-[var(--dls-ink-muted)] whitespace-nowrap">
						/{$activeTenant.slug}
					</span>
					<Button variant="secondary" size="md" onclick={loadDashboard} disabled={loadingDashboard}>
						{loadingDashboard ? t('common.refreshing') : t('common.refresh')}
					</Button>
				{/if}
			{/snippet}
		</PageHeader>

		{#if dashboardError}
			<Card padding="default" class="border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
				<p class="text-[13px] font-medium text-[var(--dls-danger)]">{dashboardError}</p>
			</Card>
		{/if}

		{#if !$activeTenant}
			<EmptyState
				eyebrow={t('dashboard.eyebrow')}
				title={t('dashboard.noWorkspaceTitle')}
				description={t('dashboard.noWorkspaceBody')}
			>
				{#snippet actions()}
					<Button href="/core" variant="primary" size="lg">{t('dashboard.openCoreSettings')}</Button>
				{/snippet}
			</EmptyState>
		{:else if loadingDashboard && !dashboard}
			<PageSkeleton variant="dashboard" />
		{:else}
			<!-- Active Workspace Strip (Calm Flat #FAFAFA, Balanced 3-Column Hairline Dividers) -->
			<div class="dls-enter bg-[var(--dls-bg-subtle)] border border-[var(--dls-border)] grid grid-cols-1 md:grid-cols-3 divide-y md:divide-y-0 md:divide-x divide-[var(--dls-border)] min-w-0">
				<div class="p-6 sm:p-8 min-w-0 flex flex-col justify-between gap-2">
					<p class="dls-eyebrow">{t('dashboard.activeTenantLabel')}</p>
					<h2 class="dls-h3 text-[var(--dls-ink-primary)] break-words">{$activeTenant.name}</h2>
					<p class="font-mono text-[12px] text-[var(--dls-ink-muted)] truncate">
						/{$activeTenant.slug} · {t('dashboard.rolePrefix')} {$activeTenant.member_role ?? ($isSuperAdmin ? t('nav.superAdminRole') : 'member')}
					</p>
				</div>

				<div class="p-6 sm:p-8 min-w-0 flex flex-col justify-between gap-2">
					<p class="dls-eyebrow">{t('dashboard.masterIdentityLabel')}</p>
					<div class="flex flex-wrap items-center gap-2.5">
						<span class="dls-h3 text-[var(--dls-ink-primary)] truncate">
							{$appSession.user?.user_name ?? '—'}
						</span>
						{#if $appSession.user}
							<UserStatusBadge user={$appSession.user} />
						{/if}
					</div>
					<p class="font-mono text-[12px] text-[var(--dls-ink-muted)] truncate">
						{$appSession.user?.user_mobile || $appSession.user?.user_email || '—'}
					</p>
				</div>

				<div class="p-6 sm:p-8 min-w-0 flex flex-col justify-between gap-2">
					<p class="dls-eyebrow">{t('dashboard.enabledVerticalsLabel')}</p>
					<div class="flex flex-wrap gap-2">
						{#if $enabledModules.size === 0}
							<Badge tone="neutral" size="xs">{t('dashboard.noVerticalsEnabled')}</Badge>
						{:else}
							{#each Array.from($enabledModules) as mod}
								<Badge tone="accent" size="xs" dot>{mod}</Badge>
							{/each}
						{/if}
					</div>
					<p class="font-mono text-[12px] text-[var(--dls-ink-muted)]">
						{$enabledModules.size} active
					</p>
				</div>
			</div>

			<!-- Shared Core Units Architectural Hairline Grid (3x2, Inverted Anchor Block) -->
			<Section
				eyebrow={t('dashboard.unitsEyebrow')}
				title={t('dashboard.unitsTitle')}
				subtitle={t('dashboard.unitsSubtitle')}
			>
				{#snippet actions()}
					<Button href="/core/units" variant="secondary" size="sm">{t('dashboard.manageUnits')}</Button>
				{/snippet}

				<MetricGrid cols={3}>
					<StatMetric
						variant="inverted"
						eyebrow={t('dashboard.totalUnits')}
						value={dashboard?.core.total_units ?? 0}
					/>
					<StatMetric
						variant="cell"
						eyebrow={t('dashboard.ownerOccupied')}
						value={dashboard?.core.owner_units ?? 0}
						tone="ok"
					/>
					<StatMetric
						variant="cell"
						eyebrow={t('dashboard.tenantOccupied')}
						value={dashboard?.core.tenant_units ?? 0}
						tone="accent"
					/>
					<StatMetric
						variant="cell"
						eyebrow={t('dashboard.vacantUnits')}
						value={dashboard?.core.vacant_units ?? 0}
					/>
					<StatMetric
						variant="cell"
						eyebrow={t('dashboard.activeMembers')}
						value={dashboard?.core.active_memberships ?? 0}
					/>
					<StatMetric
						variant="cell"
						eyebrow={t('dashboard.openInvites')}
						value={dashboard?.core.active_invites ?? 0}
					/>
				</MetricGrid>
			</Section>

			<!-- Vertical Pillars (Side-by-Side Architectural Hairline Panels) -->
			<div class="dls-enter grid grid-cols-1 lg:grid-cols-2 border-t border-l border-[var(--dls-border)] min-w-0">
				<!-- Gate Vertical -->
				<div class="flex flex-col justify-between gap-8 border-r border-b border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 sm:p-10 min-w-0">
					<div class="space-y-6">
						<div class="flex flex-wrap items-center justify-between gap-3">
							<h3 class="dls-h2 text-[var(--dls-ink-primary)]">{t('dashboard.gateTitle')}</h3>
							<Badge tone={$enabledModules.has('gate') ? 'ok' : 'neutral'} dot>
								{t('dashboard.gateBadge')}
							</Badge>
						</div>

						{#if $enabledModules.has('gate') && dashboard?.gate}
							<MetricGrid cols={2}>
								<StatMetric
									variant="inverted"
									eyebrow={t('dashboard.insideNow')}
									value={dashboard.gate.currently_inside_count}
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.pendingApprovals')}
									value={dashboard.gate.pending_approvals_count}
									tone="warn"
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.checkInsToday')}
									value={dashboard.gate.today_checkins_count}
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.checkOutsToday')}
									value={dashboard.gate.today_checkouts_count}
								/>
							</MetricGrid>
							<p class="dls-body-sm text-[var(--dls-ink-muted)]">
								{t('dashboard.activeFrequentStaff')}:
								<span class="font-mono font-semibold text-[var(--dls-ink-primary)]">
									{dashboard.gate.active_frequent_staff_count}
								</span>
							</p>
						{:else}
							<p class="dls-body text-[var(--dls-ink-secondary)]">{t('dashboard.gateFallbackCopy')}</p>
						{/if}
					</div>

					<div class="flex flex-wrap gap-2.5 pt-2">
						<Button href="/gate/guard" variant="primary" size="md">{t('dashboard.openGuardDesk')}</Button>
						<Button href="/gate/resident" variant="secondary" size="md">{t('dashboard.openResidentPortal')}</Button>
						<Button href="/gate" variant="ghost" size="sm">{t('dashboard.passesAndExports')}</Button>
						<Button href="/gate/setup" variant="ghost" size="sm">{t('dashboard.sitesAndGates')}</Button>
					</div>
				</div>

				<!-- POS Vertical -->
				<div class="flex flex-col justify-between gap-8 border-r border-b border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 sm:p-10 min-w-0">
					<div class="space-y-6">
						<div class="flex flex-wrap items-center justify-between gap-3">
							<h3 class="dls-h2 text-[var(--dls-ink-primary)]">{t('dashboard.posTitle')}</h3>
							<Badge tone={$enabledModules.has('pos') ? 'accent' : 'neutral'} dot>
								{t('dashboard.posBadge')}
							</Badge>
						</div>

						{#if $enabledModules.has('pos') && dashboard?.pos}
							<MetricGrid cols={2}>
								<StatMetric
									variant="inverted"
									eyebrow={t('dashboard.todayNetSales', { count: dashboard.pos.today_invoice_count })}
									value={formatPaise(dashboard.pos.today_net_sales_paise)}
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.openTables')}
									value={`${dashboard.pos.occupied_tables_count} / ${dashboard.pos.total_tables_count}`}
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.openOrders')}
									value={dashboard.pos.open_orders_count}
								/>
								<StatMetric
									variant="cell"
									eyebrow={t('dashboard.activeKots')}
									value={dashboard.pos.active_kots_count}
									tone="warn"
								/>
							</MetricGrid>
							<div class="flex flex-wrap items-center gap-2 text-[12px] text-[var(--dls-ink-muted)]">
								<span class="font-medium text-[var(--dls-ink-secondary)]">{t('dashboard.paymentsLabel')}:</span>
								{#if dashboard.pos.payments_by_method.length === 0}
									<span>{t('dashboard.noPaymentsToday')}</span>
								{:else}
									{#each dashboard.pos.payments_by_method as p}
										<Badge tone="neutral">
											{p.payment_method.toUpperCase()} · {formatPaise(p.amount_paise)}
										</Badge>
									{/each}
								{/if}
							</div>
						{:else}
							<p class="dls-body text-[var(--dls-ink-secondary)]">{t('dashboard.posFallbackCopy')}</p>
						{/if}
					</div>

					<div class="flex flex-wrap gap-2.5 pt-2">
						<Button href="/pos" variant="primary" size="md">{t('dashboard.orderAndKotDesk')}</Button>
						<Button href="/pos/kitchen" variant="secondary" size="md">{t('dashboard.kitchenDisplay')}</Button>
						<Button href="/pos/invoices" variant="ghost" size="sm">{t('dashboard.invoicesAndPrint')}</Button>
						<Button href="/pos/reports" variant="ghost" size="sm">{t('dashboard.reportsAndGst')}</Button>
						<Button href="/pos/setup" variant="ghost" size="sm">{t('dashboard.outletsAndMenu')}</Button>
					</div>
				</div>
			</div>
		{/if}
	</div>
{/if}
