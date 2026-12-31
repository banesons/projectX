<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/stores';
	import { onMount } from 'svelte';
	import { api } from '$lib/api/client';
	import type { PublicUnitInvite } from '$lib/api/types';
	import AuthView from '$lib/components/AuthView.svelte';
	import { Badge, Button, Card } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { appSession, bootstrapSession, selectTenant } from '$lib/stores/session';

	let invite = $state<PublicUnitInvite | null>(null);
	let loading = $state(true);
	let redeeming = $state(false);
	let errorMsg = $state('');
	let autoAttempted = $state(false);

	let inviteCode = $derived(($page.params.code ?? '').trim());

	async function loadInvite() {
		if (!inviteCode) {
			errorMsg = t('invites.missingCodeError');
			loading = false;
			return;
		}
		loading = true;
		errorMsg = '';
		try {
			invite = await api.publicPreviewUnitInvite(inviteCode);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('invites.invalidInviteError');
		} finally {
			loading = false;
		}
	}

	async function acceptInvite() {
		if (!inviteCode || redeeming) return;
		redeeming = true;
		errorMsg = '';
		try {
			const res = await api.redeemUnitInvite(inviteCode);
			await bootstrapSession($appSession.authSession);
			selectTenant(res.tenant_id);
			await goto('/gate/resident', { replaceState: true });
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
			redeeming = false;
		}
	}

	$effect(() => {
		if (invite && $appSession.initialized && $appSession.user && !autoAttempted && !redeeming) {
			autoAttempted = true;
			void acceptInvite();
		}
	});

	onMount(() => {
		void loadInvite();
	});
</script>

<div class="mx-auto flex min-h-[75vh] max-w-2xl flex-col justify-center space-y-6 py-10">
	<Card padding="spacious" class="space-y-6">
		<div>
			<p class="dls-eyebrow text-[var(--dls-accent)]">{t('invites.publicEyebrow')}</p>
			<h1 class="dls-h1 mt-2 text-[var(--dls-ink-primary)]">{t('invites.publicTitle')}</h1>
		</div>

		{#if loading}
			<p class="dls-body-sm text-[var(--dls-ink-muted)]">{t('invites.checkingLink')}</p>
		{:else if errorMsg}
			<div class="rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-4">
				<p class="text-[13px] font-medium text-[var(--dls-danger)]">{errorMsg}</p>
			</div>
		{:else if invite}
			<Card padding="default" surface="subtle" class="space-y-2">
				<div class="flex flex-wrap items-center justify-between gap-2">
					<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{invite.tenant_name}</h2>
					<Badge tone="accent" dot>{invite.role}</Badge>
				</div>
				<p class="font-mono text-[13px] font-semibold text-[var(--dls-ink-primary)]">
					{invite.unit_code} · {t('units.unitMeta', { tower: invite.block_tower, floor: invite.floor })}
				</p>
				<p class="text-[12px] text-[var(--dls-ink-muted)]">
					{t('invites.expiresLabel', { date: new Date(invite.expires_at).toLocaleString() })}
				</p>
			</Card>

			{#if $appSession.user}
				<div class="space-y-4">
					<p class="dls-body-sm text-[var(--dls-ink-secondary)]">
						{t('invites.signedInAs')} <strong class="text-[var(--dls-ink-primary)]">{$appSession.user.user_name}</strong>
					</p>
					<Button variant="primary" size="lg" class="w-full" onclick={acceptInvite} disabled={redeeming}>
						{redeeming
							? t('invites.joiningUnit')
							: t('invites.joinUnitAction', { code: invite.unit_code })}
					</Button>
				</div>
			{:else}
				<p class="dls-body-sm text-[var(--dls-ink-secondary)]">
					{t('invites.signInToAccept', { code: invite.unit_code })}
				</p>
				<AuthView />
			{/if}
		{/if}
	</Card>
</div>
