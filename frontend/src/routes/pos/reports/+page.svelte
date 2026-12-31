<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { Outlet, ZReportResponse } from '$lib/api/types';
	import { Button, Card, Input, MetricGrid, PageHeader, PageSkeleton, Section, Select, StatMetric } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { formatPaise } from '$lib/money';
	import { activeTenant } from '$lib/stores/session';

	function todayIST(): string {
		try {
			return new Intl.DateTimeFormat('en-CA', { timeZone: 'Asia/Kolkata' }).format(new Date());
		} catch {
			return new Date().toISOString().slice(0, 10);
		}
	}

	let outlets = $state<Outlet[]>([]);
	let selectedOutletId = $state('');
	let reportDate = $state(todayIST());
	let gstrFrom = $state(todayIST().slice(0, 8) + '01');
	let gstrTo = $state(todayIST());

	let report = $state<ZReportResponse | null>(null);
	let loading = $state(false);
	let exporting = $state(false);
	let errorMsg = $state<string | null>(null);

	async function loadReport() {
		if (!$activeTenant) return;
		errorMsg = null;
		loading = true;
		try {
			if (outlets.length === 0) {
				outlets = await api.listOutlets();
				if (!selectedOutletId && outlets.length > 0) {
					selectedOutletId = outlets[0].outlet_id;
				}
			}
			if (selectedOutletId) {
				report = await api.getZReport(selectedOutletId, reportDate);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loading = false;
		}
	}

	async function downloadGstr1(e: Event) {
		e.preventDefault();
		if (!selectedOutletId) return;
		exporting = true;
		errorMsg = null;
		try {
			await api.downloadGSTR1Csv(selectedOutletId, gstrFrom, gstrTo);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			exporting = false;
		}
	}

	onMount(() => {
		void loadReport();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			outlets = [];
			selectedOutletId = '';
			void loadReport();
		}
	});
</script>

<div class="min-w-0 space-y-10">
	<div class="no-print">
		<PageHeader eyebrow={t('pos.repEyebrow')} title={t('pos.repTitle')} subtitle={t('pos.repSubtitle')}>
			{#snippet actions()}
				<div class="w-44">
					<Select bind:value={selectedOutletId} onchange={() => void loadReport()} options={outlets.map((o) => ({ value: o.outlet_id, label: o.name }))} />
				</div>
				<div class="w-40">
					<Input type="date" bind:value={reportDate} oninput={() => void loadReport()} />
				</div>
				<Button variant="secondary" size="md" onclick={() => window.print()}>
					{t('pos.printZReport')}
				</Button>
			{/snippet}
		</PageHeader>
	</div>

	{#if errorMsg}
		<Card padding="default" class="no-print border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	{#if loading && !report}
		<PageSkeleton variant="table" />
	{:else if report}
		<MetricGrid cols={4}>
			<StatMetric
				variant="inverted"
				eyebrow={t('pos.netBilledSales')}
				value={formatPaise(report.net_billed_paise)}
				sublabel={t('pos.invoiceCreditSub', {
					invoices: report.tax_invoice_count,
					credits: report.credit_note_count
				})}
			/>
			<StatMetric
				variant="cell"
				eyebrow={t('pos.taxCollectedGst')}
				value={formatPaise(report.total_tax_paise)}
				sublabel={`${t('pos.cgst')} ${formatPaise(report.cgst_paise)} · ${t('pos.sgst')} ${formatPaise(report.sgst_paise)}`}
			/>
			<StatMetric
				variant="cell"
				eyebrow={t('pos.creditNotesLabel')}
				value={formatPaise(report.credit_notes_paise)}
				sublabel={t('pos.discountsSub', { amount: formatPaise(report.discounts_paise) })}
				tone="warn"
			/>
			<StatMetric
				variant="cell"
				eyebrow={t('pos.collectedVsOutstanding')}
				value={formatPaise(report.total_collected_paise)}
				sublabel={t('pos.outstandingSub', { amount: formatPaise(report.outstanding_paise) })}
				tone="ok"
			/>
		</MetricGrid>

		<div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
			<Card padding="spacious" class="space-y-5">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('pos.salesPaymentSplitTitle')}</h2>
				<dl class="space-y-2.5 text-[14px]">
					<div class="flex justify-between border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.grossSalesPreTax')}</dt>
						<dd class="font-mono font-semibold tabular-nums">{formatPaise(report.gross_sales_paise)}</dd>
					</div>
					<div class="flex justify-between border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.discount')}</dt>
						<dd class="font-mono font-semibold tabular-nums">-{formatPaise(report.discounts_paise)}</dd>
					</div>
					<div class="flex justify-between border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.netTaxableValue')}</dt>
						<dd class="font-mono font-semibold tabular-nums">{formatPaise(report.net_taxable_paise)}</dd>
					</div>
					<div class="flex justify-between border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.totalGstRoundOff')}</dt>
						<dd class="font-mono font-semibold tabular-nums">
							{formatPaise(report.total_tax_paise + report.round_off_paise)}
						</dd>
					</div>
					<div class="flex justify-between pt-1 text-[16px] font-bold">
						<dt>{t('pos.netBilled')}</dt>
						<dd class="font-mono tabular-nums">{formatPaise(report.net_billed_paise)}</dd>
					</div>
				</dl>

				<div class="border-t border-[var(--dls-border)] pt-4 space-y-2">
					<h3 class="dls-eyebrow">{t('pos.paymentsByMethod')}</h3>
					{#each report.payments_by_method as pm}
						<div class="flex justify-between text-[13px]">
							<span class="uppercase text-[var(--dls-ink-secondary)]">{pm.payment_method} ({pm.count})</span>
							<span class="font-mono font-semibold tabular-nums">{formatPaise(pm.amount_paise)}</span>
						</div>
					{:else}
						<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('pos.noCapturedPayments')}</p>
					{/each}
				</div>
			</Card>

			<Card padding="spacious" class="space-y-4">
				<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('pos.topSellingItems')}</h2>
				<div class="divide-y divide-[var(--dls-border)]">
					{#each report.top_items as item}
						<div class="flex items-center justify-between gap-3 py-2.5 text-[14px]">
							<div>
								<p class="font-medium text-[var(--dls-ink-primary)]">{item.item_name}</p>
								<p class="text-[12px] text-[var(--dls-ink-muted)]">
									{t('pos.qtySold', { qty: item.quantity })}
								</p>
							</div>
							<span class="font-mono font-semibold text-[var(--dls-ink-primary)] tabular-nums">
								{formatPaise(item.gross_paise)}
							</span>
						</div>
					{:else}
						<p class="dls-body-sm py-6 text-[var(--dls-ink-muted)]">
							{t('pos.noBilledItems', { date: report.date })}
						</p>
					{/each}
				</div>
			</Card>
		</div>
	{/if}

	<div class="no-print">
		<Section title={t('pos.gstr1Title')} subtitle={t('pos.gstr1Subtitle')}>
			<Card padding="default">
				<form onsubmit={downloadGstr1} class="flex flex-wrap items-end gap-4">
					<div class="w-44">
						<Input label={t('pos.fromDateLabel')} type="date" bind:value={gstrFrom} required />
					</div>
					<div class="w-44">
						<Input label={t('pos.toDateLabel')} type="date" bind:value={gstrTo} required />
					</div>
					<Button type="submit" variant="primary" disabled={exporting || !selectedOutletId}>
						{exporting ? t('pos.exportingCsv') : t('pos.downloadGstr1Csv')}
					</Button>
				</form>
			</Card>
		</Section>
	</div>
</div>
