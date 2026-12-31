<script lang="ts">
	import type { Invoice, KOT, Outlet } from '$lib/api/types';
	import { t } from '$lib/i18n';
	import { formatPaise } from '$lib/money';

	interface Props {
		width?: '58mm' | '80mm';
		outlet?: Outlet | null;
		invoice?: Invoice | null;
		kot?: KOT | null;
		tableLabel?: string | null;
	}

	let { width = '80mm', outlet = null, invoice = null, kot = null, tableLabel = null }: Props = $props();
</script>

<div
	class="bg-white border border-[var(--dls-border-strong)] p-3.5 font-mono text-xs text-[var(--dls-ink-primary)] mx-auto {width === '58mm'
		? 'thermal-receipt-58 max-w-[240px]'
		: 'thermal-receipt-80 max-w-[320px]'}"
>
	{#if invoice}
		<div class="text-center border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2">
			<div class="font-bold text-sm uppercase">{outlet?.name ?? t('receipt.defaultOutletName')}</div>
			{#if outlet?.address}<div class="text-[11px]">{outlet.address}</div>{/if}
			{#if outlet?.gstin || invoice.seller_gstin}
				<div class="text-[11px]">{t('receipt.gstinPrefix')} {invoice.seller_gstin ?? outlet?.gstin}</div>
			{/if}
			<div class="mt-1 font-bold uppercase">
				{invoice.document_type === 'credit_note' ? t('receipt.creditNoteHeader') : t('receipt.taxInvoiceHeader')}
			</div>
			<div>{invoice.invoice_number} (FY {invoice.fy_code})</div>
			<div>{new Date(invoice.issued_at).toLocaleString('en-IN')}</div>
		</div>

		<div class="border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2 text-[11px]">
			<div>{t('receipt.customerPrefix')} {invoice.customer_name}</div>
			{#if invoice.customer_mobile}<div>{t('receipt.mobilePrefix')} {invoice.customer_mobile}</div>{/if}
			{#if invoice.customer_gstin}<div>{t('receipt.custGstinPrefix')} {invoice.customer_gstin}</div>{/if}
			<div>{t('receipt.posPrefix')} {invoice.place_of_supply}</div>
		</div>

		<table class="w-full text-[11px] border-b border-dashed border-[var(--dls-ink-muted)] mb-2 tabular-nums">
			<thead>
				<tr class="border-b border-[var(--dls-border-strong)]">
					<th class="text-left py-1">{t('receipt.colItem')}</th>
					<th class="text-right py-1">{t('receipt.colQty')}</th>
					<th class="text-right py-1">{t('receipt.colAmt')}</th>
				</tr>
			</thead>
			<tbody>
				{#each invoice.items ?? [] as item}
					<tr>
						<td class="py-0.5 pr-1">
							{item.item_name}
							<div class="text-[10px] text-[var(--dls-ink-secondary)]">{t('receipt.hsnPrefix')} {item.hsn_sac_code}</div>
						</td>
						<td class="text-right align-top py-0.5">{item.quantity}</td>
						<td class="text-right align-top py-0.5">{formatPaise(item.total_paise)}</td>
					</tr>
				{/each}
			</tbody>
		</table>

		<div class="space-y-0.5 text-[11px] border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2 tabular-nums">
			<div class="flex justify-between"><span>{t('receipt.subtotal')}</span><span>{formatPaise(invoice.subtotal_paise)}</span></div>
			{#if invoice.discount_paise !== 0}
				<div class="flex justify-between"><span>{t('receipt.discount')}</span><span>-{formatPaise(invoice.discount_paise)}</span></div>
			{/if}
			{#if invoice.cgst_paise !== 0}
				<div class="flex justify-between"><span>{t('receipt.cgst')}</span><span>{formatPaise(invoice.cgst_paise)}</span></div>
				<div class="flex justify-between"><span>{t('receipt.sgst')}</span><span>{formatPaise(invoice.sgst_paise)}</span></div>
			{/if}
			{#if invoice.igst_paise !== 0}
				<div class="flex justify-between"><span>{t('receipt.igst')}</span><span>{formatPaise(invoice.igst_paise)}</span></div>
			{/if}
			{#if invoice.round_off_paise !== 0}
				<div class="flex justify-between"><span>{t('receipt.roundOff')}</span><span>{formatPaise(invoice.round_off_paise)}</span></div>
			{/if}
			<div class="flex justify-between font-bold text-sm pt-1 border-t border-[var(--dls-border-strong)]">
				<span>{t('receipt.total')}</span>
				<span>{formatPaise(invoice.total_paise)}</span>
			</div>
		</div>

		{#if (invoice.payments ?? []).length > 0}
			<div class="text-[11px] border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2 tabular-nums">
				<div class="font-semibold">{t('receipt.payments')}</div>
				{#each invoice.payments ?? [] as p}
					<div class="flex justify-between">
						<span class="uppercase">{p.payment_method}</span>
						<span>{formatPaise(p.amount_paise)}</span>
					</div>
				{/each}
			</div>
		{/if}

		<div class="text-center text-[10px] text-[var(--dls-ink-secondary)]">{t('receipt.footerImmutable')}</div>
	{:else if kot}
		<div class="text-center border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2">
			<div class="font-bold text-sm">{t('receipt.kotTitle')}</div>
			<div class="font-bold">{kot.kot_number}</div>
			{#if tableLabel}<div class="text-sm font-bold">{t('receipt.tablePrefix')} {tableLabel}</div>{/if}
			<div>{new Date(kot.created_at).toLocaleString('en-IN')}</div>
		</div>

		<ul class="space-y-1 border-b border-dashed border-[var(--dls-ink-muted)] pb-2 mb-2 tabular-nums">
			{#each kot.items as it}
				<li class="flex justify-between font-semibold">
					<span>{it.item_name}{#if it.notes} ({it.notes}){/if}</span>
					<span>x{it.quantity}</span>
				</li>
			{/each}
		</ul>
		{#if kot.notes}
			<div class="text-[11px]">{t('receipt.notesPrefix')} {kot.notes}</div>
		{/if}
	{/if}
</div>
