<script lang="ts">
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { Invoice, Outlet } from '$lib/api/types';
	import ThermalReceipt from '$lib/components/ThermalReceipt.svelte';
	import { Badge, Button, Card, Input, PageHeader, Select } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import { formatPaise, parseRupeesToPaise } from '$lib/money';
	import { activeTenant } from '$lib/stores/session';

	let outlets = $state<Outlet[]>([]);
	let invoices = $state<Invoice[]>([]);
	let selectedInvoice = $state<Invoice | null>(null);
	let printWidth = $state<'58mm' | '80mm'>('80mm');
	let errorMsg = $state<string | null>(null);
	let statusMsg = $state<string | null>(null);

	let splitMethod = $state('cash');
	let splitAmountRupees = $state('');
	let splitRef = $state('');

	let cnReason = $state('');
	let cnFull = $state(true);
	let cnAmountRupees = $state('');

	let selectedOutlet = $derived(
		outlets.find((o) => o.outlet_id === selectedInvoice?.outlet_id) ?? outlets[0] ?? null
	);
	let totalPaidPaise = $derived(
		(selectedInvoice?.payments ?? [])
			.filter((p) => p.status === 'captured')
			.reduce((sum, p) => sum + p.amount_paise, 0)
	);
	let balanceDuePaise = $derived(
		Math.max(0, (selectedInvoice?.total_paise ?? 0) - totalPaidPaise)
	);

	async function loadInvoices() {
		if (!$activeTenant) return;
		errorMsg = null;
		try {
			const [outs, invs] = await Promise.all([api.listOutlets(), api.listInvoices()]);
			outlets = outs;
			invoices = invs;
			if (!selectedInvoice && invs.length > 0) {
				selectedInvoice = await api.getInvoice(invs[0].invoice_id);
			}
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	onMount(() => {
		void loadInvoices();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			selectedInvoice = null;
			void loadInvoices();
		}
	});

	async function selectInvoice(id: string) {
		errorMsg = null;
		try {
			selectedInvoice = await api.getInvoice(id);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function addSplitPayment(e: Event) {
		e.preventDefault();
		if (!selectedInvoice) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const amountPaise = parseRupeesToPaise(splitAmountRupees);
			await api.recordPayments(selectedInvoice.invoice_id, [
				{
					payment_method: splitMethod,
					amount_paise: amountPaise,
					reference_number: splitRef || undefined
				}
			]);
			trackEvent('pos_payment_recorded', { method: splitMethod, amount_paise: amountPaise });
			splitAmountRupees = '';
			splitRef = '';
			selectedInvoice = await api.getInvoice(selectedInvoice.invoice_id);
			statusMsg = t('common.save');
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}

	async function handleIssueCreditNote(e: Event) {
		e.preventDefault();
		if (!selectedInvoice || !cnReason.trim()) return;
		errorMsg = null;
		statusMsg = null;
		try {
			const amountPaise = cnFull ? undefined : parseRupeesToPaise(cnAmountRupees);
			const cn = await api.issueCreditNote(selectedInvoice.invoice_id, {
				reason: cnReason.trim(),
				full: cnFull,
				amount_paise: amountPaise
			});
			cnReason = '';
			cnAmountRupees = '';
			await loadInvoices();
			selectedInvoice = cn;
			statusMsg = cn.invoice_number;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		}
	}
</script>

<div class="min-w-0 space-y-10">
	<div class="no-print">
		<PageHeader eyebrow={t('pos.invEyebrow')} title={t('pos.invTitle')} subtitle={t('pos.invSubtitle')}>
			{#snippet actions()}
				<Button
					variant={printWidth === '80mm' ? 'primary' : 'secondary'}
					size="sm"
					onclick={() => (printWidth = '80mm')}
				>
					{t('pos.thermal80')}
				</Button>
				<Button
					variant={printWidth === '58mm' ? 'primary' : 'secondary'}
					size="sm"
					onclick={() => (printWidth = '58mm')}
				>
					{t('pos.thermal58')}
				</Button>
				{#if selectedInvoice}
					<Button variant="accent" size="sm" onclick={() => window.print()}>
						{t('pos.printReceipt')}
					</Button>
				{/if}
			{/snippet}
		</PageHeader>
	</div>

	{#if statusMsg}
		<Card padding="default" class="no-print border-[#b6e2d3] bg-[var(--dls-ok-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-ok)]">{statusMsg}</p>
		</Card>
	{/if}
	{#if errorMsg}
		<Card padding="default" class="no-print border-[#f3b8c2] bg-[var(--dls-danger-soft)]">
			<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
		</Card>
	{/if}

	<div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
		<!-- Invoice List -->
		<Card padding="default" class="no-print lg:col-span-4 space-y-3 h-fit">
			<h2 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.documentsTitle', { count: invoices.length })}</h2>
			<div class="max-h-[540px] divide-y divide-[var(--dls-border)] overflow-y-auto">
				{#each invoices as inv (inv.invoice_id)}
					<button
						type="button"
						onclick={() => selectInvoice(inv.invoice_id)}
						class="flex w-full items-center justify-between gap-2 px-2 py-3 text-left transition-colors hover:bg-[var(--dls-bg-subtle)] {selectedInvoice?.invoice_id === inv.invoice_id
							? 'bg-[var(--dls-bg-subtle)]'
							: ''}"
					>
						<div>
							<p class="font-mono text-[13px] font-bold text-[var(--dls-ink-primary)]">
								{inv.invoice_number}
							</p>
							<p class="text-[12px] text-[var(--dls-ink-secondary)]">{inv.customer_name}</p>
						</div>
						<div class="text-right">
							<p class="font-mono text-[13px] font-semibold tabular-nums text-[var(--dls-ink-primary)]">
								{formatPaise(inv.total_paise)}
							</p>
							<Badge tone={inv.document_type === 'credit_note' ? 'danger' : 'neutral'}>
								{inv.document_type === 'credit_note' ? t('receipt.creditNoteHeader') : t('receipt.taxInvoiceHeader')}
							</Badge>
						</div>
					</button>
				{:else}
					<p class="dls-body-sm py-8 text-center text-[var(--dls-ink-muted)]">{t('pos.noInvoices')}</p>
				{/each}
			</div>
		</Card>

		<!-- Selected Invoice Details & Actions -->
		<Card padding="spacious" class="no-print lg:col-span-4 space-y-6 h-fit">
			{#if selectedInvoice}
				<div class="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--dls-border)] pb-4">
					<div>
						<p class="font-mono text-[16px] font-bold text-[var(--dls-ink-primary)]">
							{selectedInvoice.invoice_number}
						</p>
						<p class="text-[12px] text-[var(--dls-ink-muted)]">{selectedInvoice.customer_name}</p>
					</div>
					<Badge tone={selectedInvoice.is_finalized ? 'ok' : 'neutral'}>
						{selectedInvoice.is_finalized ? t('pos.finalizedImmutable') : t('pos.draftLabel')}
					</Badge>
				</div>

				<dl class="space-y-2 text-[13px]">
					<div class="flex justify-between">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.subtotal')}</dt>
						<dd class="font-mono tabular-nums">{formatPaise(selectedInvoice.subtotal_paise)}</dd>
					</div>
					{#if selectedInvoice.discount_paise > 0}
						<div class="flex justify-between">
							<dt class="text-[var(--dls-ink-secondary)]">{t('pos.discount')}</dt>
							<dd class="font-mono tabular-nums">-{formatPaise(selectedInvoice.discount_paise)}</dd>
						</div>
					{/if}
					<div class="flex justify-between">
						<dt class="text-[var(--dls-ink-secondary)]">{t('pos.cgst')} / {t('pos.sgst')}</dt>
						<dd class="font-mono tabular-nums">
							{formatPaise(selectedInvoice.cgst_paise)} / {formatPaise(selectedInvoice.sgst_paise)}
						</dd>
					</div>
					<div class="flex justify-between border-t border-[var(--dls-border)] pt-2 font-bold text-[15px]">
						<dt>{t('pos.total')}</dt>
						<dd class="font-mono tabular-nums">{formatPaise(selectedInvoice.total_paise)}</dd>
					</div>
					<div class="flex justify-between text-[var(--dls-ok)]">
						<dt>{t('pos.paid')}</dt>
						<dd class="font-mono font-semibold tabular-nums">{formatPaise(totalPaidPaise)}</dd>
					</div>
					<div class="flex justify-between text-[var(--dls-warn)]">
						<dt>{t('pos.balanceDue')}</dt>
						<dd class="font-mono font-semibold tabular-nums">{formatPaise(balanceDuePaise)}</dd>
					</div>
				</dl>

				{#if selectedInvoice.document_type === 'tax_invoice'}
					<form onsubmit={addSplitPayment} class="space-y-3 border-t border-[var(--dls-border)] pt-4">
						<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.addSplitPayment')}</h3>
						<div class="grid grid-cols-2 gap-2.5">
							<Select bind:value={splitMethod} options={[{ value: 'cash', label: t('pos.cashMethod') }, { value: 'upi', label: t('pos.upiMethod') }, { value: 'card', label: t('pos.cardMethod') }, { value: 'bank_transfer', label: t('pos.bankMethod') }]} />
							<Input placeholder={t('pos.amountRupeesPlaceholder')} bind:value={splitAmountRupees} mono required />
						</div>
						<Input placeholder={t('pos.refOptionalPlaceholder')} bind:value={splitRef} />
						<Button type="submit" variant="primary" size="sm" class="w-full">
							{t('pos.recordPaymentAction')}
						</Button>
					</form>

					<form onsubmit={handleIssueCreditNote} class="space-y-3 border-t border-[var(--dls-border)] pt-4">
						<h3 class="dls-h3 text-[var(--dls-ink-primary)]">{t('pos.issueCreditNoteTitle')}</h3>
						<Input placeholder={t('pos.creditReasonPlaceholder')} bind:value={cnReason} required />
						<label class="flex items-center gap-2 text-[12px] font-medium text-[var(--dls-ink-primary)]">
							<input type="checkbox" bind:checked={cnFull} class="h-4 w-4 accent-[var(--dls-ink-primary)]" />
							{t('pos.fullRemainingCredit')}
						</label>
						{#if !cnFull}
							<Input placeholder={t('pos.amountRupeesPlaceholder')} bind:value={cnAmountRupees} mono required />
						{/if}
						<Button type="submit" variant="danger" size="sm" class="w-full">
							{t('pos.issueCreditNoteAction')}
						</Button>
					</form>
				{/if}
			{/if}
		</Card>

		<!-- Thermal Receipt Target -->
		<div class="lg:col-span-4">
			{#if selectedInvoice}
				<p class="no-print mb-2.5 text-center text-[12px] font-semibold text-[var(--dls-ink-muted)]">
					{t('pos.thermalPreviewLabel', { width: printWidth })}
				</p>
				<ThermalReceipt width={printWidth} outlet={selectedOutlet} invoice={selectedInvoice} />
			{/if}
		</div>
	</div>
</div>
