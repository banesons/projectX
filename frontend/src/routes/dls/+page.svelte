<script lang="ts">
	import {
		Badge,
		Button,
		Card,
		DataTable,
		DLS_COLORS,
		DLS_CONTROL_HEIGHTS,
		DLS_SPACING,
		Drawer,
		EmptyState,
		Input,
		MetricGrid,
		Modal,
		PageHeader,
		PageSkeleton,
		Section,
		Select,
		Skeleton,
		StatMetric,
		Tabs,
		Textarea
	} from '$lib/dls';
	import { t } from '$lib/i18n';

	let sampleTab = $state('overview');
	let motionTab = $state('press');
	let motionKpi = $state(42);
	let motionStaggerKey = $state(0);
	let sampleInput = $state('A-402');
	let sampleSelect = $state('owner');
	let sampleCampus = $state('main-campus');
	let sampleNotes = $state('');
	let showModal = $state(false);
	let showDrawer = $state(false);

	const swatches = [
		{ name: 'Canvas', hex: DLS_COLORS.bgCanvas, token: '--dls-bg-canvas' },
		{ name: 'Subtle Surface', hex: DLS_COLORS.bgSubtle, token: '--dls-bg-subtle' },
		{ name: 'Hover Surface', hex: DLS_COLORS.bgHover, token: '--dls-bg-hover' },
		{ name: 'Hairline Border', hex: DLS_COLORS.border, token: '--dls-border' },
		{ name: 'Strong Border', hex: DLS_COLORS.borderStrong, token: '--dls-border-strong' },
		{ name: 'Primary Ink / CTA', hex: DLS_COLORS.inkPrimary, token: '--dls-ink-primary' },
		{ name: 'Muted Ink', hex: DLS_COLORS.inkMuted, token: '--dls-ink-muted' },
		{ name: 'Terracotta Accent', hex: DLS_COLORS.accent, token: '--dls-accent' },
		{ name: 'Signal OK', hex: DLS_COLORS.ok, token: '--dls-ok' },
		{ name: 'Signal Warn', hex: DLS_COLORS.warn, token: '--dls-warn' },
		{ name: 'Signal Danger', hex: DLS_COLORS.danger, token: '--dls-danger' }
	];

	const spacingKeys = Object.entries(DLS_SPACING);
	const controlSizes = Object.entries(DLS_CONTROL_HEIGHTS) as Array<['sm' | 'md' | 'lg', string]>;
</script>

<div class="space-y-16 min-w-0">
	<PageHeader
		eyebrow={t('dls.eyebrow')}
		title={t('dls.title')}
		titleMuted={t('dls.titleMuted')}
		subtitle={t('dls.subtitle')}
		size="display"
	>
		{#snippet actions()}
			<Badge tone="neutral" size="md" dot>0px Square</Badge>
			<Badge tone="accent" size="md">DLS v2.2</Badge>
			<Button variant="secondary" size="md" onclick={() => (showModal = true)}>{t('dls.openModalDemo')}</Button>
		{/snippet}
	</PageHeader>

	<!-- Typography Scale -->
	<Section title={t('dls.typeScaleTitle')}>
		<Card padding="spacious">
			<div class="divide-y divide-[var(--dls-border)]">
				<div class="pb-6 space-y-1">
					<div class="dls-eyebrow">monumental · clamp(56px, 8.5vw, 116px) / 0.94 / -0.055em / Arimo 700</div>
					<div class="dls-monumental">Gate &amp; POS.<br /><span class="dls-muted-inline">One core.</span></div>
				</div>
				<div class="py-6 space-y-1">
					<div class="dls-eyebrow">display · clamp(40px, 5vw, 72px) / -0.045em / Arimo 700</div>
					<div class="dls-display">Architectural Operations <span class="dls-muted-inline">at scale.</span></div>
				</div>
				<div class="py-6 space-y-1">
					<div class="dls-eyebrow">h1 · clamp(32px, 3.5vw, 52px) / -0.035em / Arimo 700</div>
					<div class="dls-h1">Gate Security &amp; GST Billing</div>
				</div>
				<div class="py-6 space-y-1">
					<div class="dls-eyebrow">h2 · 32px / -0.025em / Arimo 700</div>
					<div class="dls-h2">Spatial Units &amp; Household Occupancy</div>
				</div>
				<div class="py-6 space-y-1">
					<div class="dls-eyebrow">h3 · 20px / -0.015em / Arimo 600</div>
					<div class="dls-h3">60-Second Approval &amp; Manual Fallback</div>
				</div>
				<div class="py-6 space-y-1">
					<div class="dls-eyebrow">body-lg · 17px / 1.6</div>
					<p class="dls-body-lg">Generous whitespace pairs with crisp 1px hairlines and razor-sharp 0px geometry to keep high-frequency desks calm and scannable.</p>
				</div>
				<div class="pt-6 flex flex-wrap items-center justify-between gap-4">
					<div class="space-y-1">
						<div class="dls-eyebrow">JetBrains Mono · tabular-nums</div>
						<div class="font-mono text-2xl font-bold tracking-[0.12em] tabular-nums">810401 · ₹42,850.00</div>
					</div>
					<Badge tone="accent" dot>Arimo + JetBrains Mono</Badge>
				</div>
			</div>
		</Card>
	</Section>

	<!-- Locked Control Heights (36 / 44 / 52px) -->
	<Section title="Locked Control Heights (36px / 44px / 52px)">
		<Card padding="spacious" class="space-y-8">
			{#each controlSizes as [sz, px]}
				<div class="space-y-3 border-b border-[var(--dls-border)] pb-8 last:border-b-0 last:pb-0">
					<div class="dls-eyebrow">{sz} · {px}</div>
					<div class="flex flex-wrap items-center gap-3">
						<Button variant="primary" size={sz}>Primary {sz}</Button>
						<Button variant="secondary" size={sz}>Secondary {sz}</Button>
						<Input size={sz} bind:value={sampleInput} mono class="w-40" />
						<Select
							size={sz}
							bind:value={sampleCampus}
							class="w-52"
							options={[
								{ value: 'main-campus', label: 'Main Campus', meta: '3 gates' },
								{ value: 'north-annex', label: 'North Annex', meta: '1 gate' },
								{ value: 'service-bay', label: 'Service Bay', meta: 'staff only' }
							]}
						/>
						<Badge tone="ok" size={sz} dot>Aligned {px}</Badge>
					</div>
				</div>
			{/each}
		</Card>
	</Section>

	<!-- Motion & Micro-Interactions Showcase -->
	<Section title="Motion &amp; Micro-Interactions (emil-design-eng)">
		<div class="grid gap-6 lg:grid-cols-2">
			<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-8 space-y-6">
				<div class="space-y-1">
					<div class="dls-eyebrow">Curves &amp; Duration Tokens</div>
					<p class="dls-body-sm">Compositor-only properties (<code>transform</code>, <code>opacity</code>), zero <code>transition: all</code>, zero <code>ease-in</code>, reduced-motion safe.</p>
				</div>
				<div class="divide-y divide-[var(--dls-border)] font-mono text-xs">
					<div class="flex items-center justify-between gap-4 py-2.5">
						<span class="text-[var(--dls-ink-primary)] font-semibold">--ease-out</span>
						<span class="text-[var(--dls-ink-muted)]">cubic-bezier(0.23, 1, 0.32, 1)</span>
					</div>
					<div class="flex items-center justify-between gap-4 py-2.5">
						<span class="text-[var(--dls-ink-primary)] font-semibold">--ease-drawer</span>
						<span class="text-[var(--dls-ink-muted)]">cubic-bezier(0.32, 0.72, 0, 1)</span>
					</div>
					<div class="flex items-center justify-between gap-4 py-2.5">
						<span class="text-[var(--dls-ink-primary)] font-semibold">Press / Popover</span>
						<span class="text-[var(--dls-ink-muted)]">140ms / 180ms</span>
					</div>
					<div class="flex items-center justify-between gap-4 py-2.5">
						<span class="text-[var(--dls-ink-primary)] font-semibold">Indicator / Enter</span>
						<span class="text-[var(--dls-ink-muted)]">220ms / 240ms</span>
					</div>
				</div>
				<div class="flex flex-wrap items-center gap-3 pt-1">
					<Badge tone="ok" size="sm" dot pulse>Live SSE</Badge>
					<Badge tone="warn" size="sm" dot>Polling</Badge>
					<Button variant="secondary" size="sm" onclick={() => { motionKpi += 1; motionStaggerKey += 1; }}>
						Tick KPI + Replay Stagger
					</Button>
				</div>
			</div>

			<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 space-y-6">
				<div class="space-y-1">
					<div class="dls-eyebrow">Interactive Controls</div>
					<p class="dls-body-sm">Click tabs for the sliding GPU underline, open the dropdown for origin-aware scale/opacity reveal, or press buttons for <code>scale(0.985)</code> feedback.</p>
				</div>
				<Tabs
					bind:active={motionTab}
					items={[
						{ id: 'press', label: 'Press' },
						{ id: 'indicator', label: 'Sliding Tab' },
						{ id: 'popover', label: 'Popover' }
					]}
				/>
				<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-4 min-h-[92px] flex flex-wrap items-center justify-between gap-3">
					{#if motionTab === 'press'}
						<p class="dls-body-sm max-w-xs">Hold or click: <code>scale(0.985)</code> tactile press over <code>140ms var(--ease-out)</code>.</p>
						<Button variant="primary" size="md">Press Me</Button>
					{:else if motionTab === 'indicator'}
						<p class="dls-body-sm max-w-xs">Active tab underline glides via GPU <code>transform: translateX/scaleX</code> (<code>220ms</code>).</p>
						<Badge tone="accent" size="sm" dot>Indicator Active</Badge>
					{:else}
						<p class="dls-body-sm max-w-xs">Open dropdown: origin-aware <code>scale(0.97) translateY(-4px)</code> over <code>180ms</code>.</p>
						<Select
							bind:value={sampleCampus}
							class="w-48"
							options={[
								{ value: 'main-campus', label: 'Main Campus', meta: '3 gates' },
								{ value: 'north-annex', label: 'North Annex', meta: '1 gate' },
								{ value: 'service-bay', label: 'Service Bay', meta: 'staff only' }
							]}
						/>
					{/if}
				</div>
				{#key motionStaggerKey}
					<MetricGrid cols={2} class="dls-stagger">
						<StatMetric variant="inverted" eyebrow="Animated KPI" value={motionKpi} />
						<StatMetric variant="cell" eyebrow="Stagger Delay" value="35ms" sublabel="capped at 175ms" />
					</MetricGrid>
				{/key}
			</div>
		</div>
	</Section>

	<!-- Shimmer Skeletons Showcase -->
	<Section title="Shimmer Skeletons (GPU-Composited)">
		<div class="grid gap-6 lg:grid-cols-2">
			<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 space-y-4">
				<div class="dls-eyebrow">Primitives</div>
				<Skeleton class="h-4 w-1/3" />
				<Skeleton class="h-10 w-2/3" />
				<Skeleton class="h-4 w-full" />
				<Skeleton class="h-4 w-5/6" />
				<div class="flex gap-3 pt-2">
					<Skeleton class="h-11 w-28" />
					<Skeleton class="h-11 w-28" />
				</div>
			</div>
			<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] dls-bg-grid-nodes dls-hero-wash p-8 space-y-4">
				<div class="dls-eyebrow">Big-Box Architectural Grid (.dls-bg-grid-nodes)</div>
				<p class="dls-body-sm">160px × 160px hairline squares with 7px intersection crosshairs and radial fade. Suppressed cleanly inside <code>@media print</code>.</p>
			</div>
		</div>
		<PageSkeleton variant="table" />
	</Section>

	<!-- Color System -->
	<Section title={t('dls.paletteTitle')}>
		<div class="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 gap-6">
			{#each swatches as s}
				<Card padding="default" class="space-y-3">
					<div
						class="h-14 w-full rounded-none border border-[var(--dls-border)]"
						style="background-color: {s.hex};"
					></div>
					<div>
						<div class="text-xs font-semibold text-[var(--dls-ink-primary)]">{s.name}</div>
						<div class="font-mono text-[11px] text-[var(--dls-ink-muted)]">{s.hex}</div>
						<div class="font-mono text-[10px] text-[var(--dls-ink-muted)]">{s.token}</div>
					</div>
				</Card>
			{/each}
		</div>
	</Section>

	<!-- 4px Grid & KPIs -->
	<Section title={t('dls.spacingTitle')}>
		<MetricGrid cols={4}>
			<StatMetric variant="inverted" eyebrow={t('dashboard.totalUnits')} value={16} sublabel="Tower A + B" />
			<StatMetric variant="cell" eyebrow={t('dashboard.insideNow')} value={4} tone="accent" sublabel="Live visitors" />
			<StatMetric variant="cell" eyebrow={t('pos.netBilledSales')} value="₹1,21,800" tone="ok" mono />
			<StatMetric variant="cell" eyebrow={t('guard.pendingApproval')} value={2} tone="warn" sublabel="60s window" />
		</MetricGrid>
		<Card padding="default" surface="subtle" class="space-y-2.5">
			{#each spacingKeys as [step, px]}
				<div class="flex items-center gap-4 text-xs font-mono">
					<span class="w-12 text-[var(--dls-ink-muted)]">--{step}</span>
					<span class="w-12 font-semibold text-[var(--dls-ink-primary)]">{px}</span>
					<div class="h-2.5 rounded-none bg-[var(--dls-ink-primary)]" style="width: {px};"></div>
				</div>
			{/each}
		</Card>
	</Section>

	<!-- Component Gallery -->
	<Section title={t('dls.componentsTitle')}>
		<div class="grid gap-6 lg:grid-cols-2">
			<Card padding="default" class="space-y-6">
				<div class="flex flex-wrap gap-3">
					<Button variant="primary">{t('common.save')}</Button>
					<Button variant="accent">{t('gate.createPassAction')}</Button>
					<Button variant="secondary">{t('common.refresh')}</Button>
					<Button variant="ghost">{t('common.cancel')}</Button>
					<Button variant="danger" size="sm">{t('common.revoke')}</Button>
				</div>
				<div class="flex flex-wrap gap-2">
					<Badge tone="neutral" dot>Default</Badge>
					<Badge tone="accent" dot>Terracotta</Badge>
					<Badge tone="ok" dot>{t('badges.verified')}</Badge>
					<Badge tone="warn" dot>{t('badges.guest')}</Badge>
					<Badge tone="danger" dot>{t('badges.suspended')}</Badge>
				</div>
				<Tabs
					bind:active={sampleTab}
					items={[
						{ id: 'overview', label: t('nav.overview') },
						{ id: 'units', label: t('nav.unitsRegistry'), count: 16 },
						{ id: 'pos', label: t('nav.orderAndKot'), count: 4 }
					]}
				/>
				<div class="flex flex-wrap gap-3 pt-2">
					<Button variant="secondary" onclick={() => (showModal = true)}>{t('dls.openModalDemo')}</Button>
					<Button variant="secondary" onclick={() => (showDrawer = true)}>{t('dls.openDrawerDemo')}</Button>
				</div>
			</Card>

			<Card padding="default" class="space-y-5">
				<div class="grid sm:grid-cols-2 gap-4">
					<Input label={t('units.searchPlaceholder')} bind:value={sampleInput} mono />
					<Select
						label={t('units.defaultOccupancyLabel')}
						bind:value={sampleSelect}
						searchable
						options={[
							{ value: 'owner', label: t('units.occupancyOwner') },
							{ value: 'tenant', label: t('units.occupancyTenant') },
							{ value: 'vacant', label: t('units.occupancyVacant') }
						]}
					/>
				</div>
				<Textarea label={t('gate.auditReason')} bind:value={sampleNotes} placeholder={t('gate.auditReasonPlaceholder')} rows={2} />
			</Card>
		</div>

		<DataTable
			headers={[
				{ key: 'code', label: 'Unit' },
				{ key: 'mode', label: 'Occupancy' },
				{ key: 'amount', label: 'Rate', align: 'right' }
			]}
		>
			<tr>
				<td class="px-5 py-3.5 font-mono font-semibold">A-101</td>
				<td class="px-5 py-3.5"><Badge tone="ok" dot>{t('units.occupancyOwner')}</Badge></td>
				<td class="px-5 py-3.5 text-right font-mono tabular-nums">₹340.00</td>
			</tr>
			<tr>
				<td class="px-5 py-3.5 font-mono font-semibold">A-202</td>
				<td class="px-5 py-3.5"><Badge tone="accent" dot>{t('units.occupancyTenant')}</Badge></td>
				<td class="px-5 py-3.5 text-right font-mono tabular-nums">₹280.00</td>
			</tr>
		</DataTable>

		<EmptyState eyebrow={t('units.eyebrow')} title={t('units.emptyUnitsTitle')} description={t('units.emptyUnitsDesc')}>
			{#snippet actions()}
				<Button variant="primary">{t('units.bulkCreateAction')}</Button>
			{/snippet}
		</EmptyState>
	</Section>
</div>

<Modal bind:open={showModal} title={t('dls.sampleModalTitle')} closeLabel={t('common.close')}>
	<p class="dls-body">{t('dls.sampleModalBody')}</p>
	<div class="flex justify-end">
		<Button variant="primary" onclick={() => (showModal = false)}>{t('common.close')}</Button>
	</div>
</Modal>

<Drawer bind:open={showDrawer} title={t('dls.sampleDrawerTitle')} closeLabel={t('common.close')}>
	<p class="dls-body">{t('dls.sampleDrawerBody')}</p>
</Drawer>
