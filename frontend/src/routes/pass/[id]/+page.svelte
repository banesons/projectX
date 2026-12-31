<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import QRCode from 'qrcode';
	import { api } from '$lib/api/client';
	import type { PublicPass } from '$lib/api/types';
	import { Badge, Button, Card } from '$lib/dls';
	import { t } from '$lib/i18n';

	let pass = $state<PublicPass | null>(null);
	let qrDataUrl = $state('');
	let loading = $state(true);
	let errorMsg = $state<string | null>(null);

	let passId = $derived($page.params.id ?? '');

	function statusTone(status: string): 'ok' | 'accent' | 'danger' | 'warn' | 'neutral' {
		if (status === 'approved') return 'ok';
		if (status === 'checked_in') return 'accent';
		if (status === 'rejected' || status === 'cancelled') return 'danger';
		if (status === 'pending' || status === 'timed_out') return 'warn';
		return 'neutral';
	}

	onMount(() => {
		void (async () => {
			try {
				const p = await api.getPublicPass(passId);
				pass = p;
				qrDataUrl = await QRCode.toDataURL(p.pass_code, { width: 280, margin: 1 });
			} catch (e) {
				errorMsg = e instanceof Error ? e.message : t('errors.generic');
			} finally {
				loading = false;
			}
		})();
	});
</script>

<div class="mx-auto flex min-h-screen max-w-md flex-col justify-center bg-[var(--dls-bg-canvas)] px-5 py-10">
	<Card padding="spacious" class="space-y-6">
		{#if loading}
			<p class="dls-body-sm py-10 text-center text-[var(--dls-ink-muted)]">{t('common.loading')}</p>
		{:else if errorMsg}
			<div class="rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-4">
				<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
			</div>
		{:else if pass}
			<div class="space-y-2 border-b border-[var(--dls-border)] pb-5">
				<p class="dls-eyebrow text-[var(--dls-accent)]">{t('passCard.eyebrow')}</p>
				<div class="flex flex-wrap items-center justify-between gap-2">
					<h1 class="dls-h2 text-[var(--dls-ink-primary)]">{pass.tenant_name}</h1>
					<Badge tone={statusTone(pass.status)} dot>{pass.status}</Badge>
				</div>
				<p class="dls-body-sm text-[var(--dls-ink-secondary)]">
					{pass.site_name}
					{#if pass.destination_name} · {t('passCard.destinationPrefix')} {pass.destination_name}{/if}
				</p>
			</div>

			{#if qrDataUrl}
				<div class="flex flex-col items-center gap-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-5">
					<img src={qrDataUrl} alt={pass.pass_code} class="h-48 w-48" />
					<p class="font-mono text-2xl font-bold tracking-[0.22em] text-[var(--dls-ink-primary)] tabular-nums">
						{pass.pass_code}
					</p>
				</div>
			{/if}

			<dl class="space-y-2.5 text-[13px]">
				<div class="flex justify-between gap-3 border-b border-[var(--dls-border)] pb-2">
					<dt class="text-[var(--dls-ink-muted)]">{t('passCard.visitor')}</dt>
					<dd class="font-semibold text-[var(--dls-ink-primary)]">{pass.visitor_name}</dd>
				</div>
				<div class="flex justify-between gap-3 border-b border-[var(--dls-border)] pb-2">
					<dt class="text-[var(--dls-ink-muted)]">{t('passCard.passType')}</dt>
					<dd class="capitalize text-[var(--dls-ink-primary)]">{pass.pass_type}</dd>
				</div>
				{#if pass.vehicle_number}
					<div class="flex justify-between gap-3 border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-muted)]">{t('passCard.vehicle')}</dt>
						<dd class="font-mono text-[var(--dls-ink-primary)]">{pass.vehicle_number}</dd>
					</div>
				{/if}
				{#if pass.purpose}
					<div class="flex justify-between gap-3 border-b border-[var(--dls-border)] pb-2">
						<dt class="text-[var(--dls-ink-muted)]">{t('passCard.purpose')}</dt>
						<dd class="text-[var(--dls-ink-primary)]">{pass.purpose}</dd>
					</div>
				{/if}
				<div class="flex justify-between gap-3">
					<dt class="text-[var(--dls-ink-muted)]">{t('passCard.validUntil')}</dt>
					<dd class="font-mono text-[12px] text-[var(--dls-ink-secondary)]">
						{new Date(pass.valid_until).toLocaleString()}
					</dd>
				</div>
			</dl>

			<p class="dls-body-sm text-center text-[var(--dls-ink-muted)]">{t('passCard.footerNote')}</p>
			<div class="no-print text-center">
				<Button variant="secondary" size="sm" onclick={() => window.print()}>{t('common.print')}</Button>
			</div>
		{/if}
	</Card>
</div>
