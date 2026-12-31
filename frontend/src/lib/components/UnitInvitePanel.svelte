<script lang="ts">
	import { api } from '$lib/api/client';
	import type { UnitInvite } from '$lib/api/types';
	import { Badge, Button, Card, Input, Select } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { resolveAppOrigin } from '$lib/url';

	let {
		unitId,
		unitCode = '',
		allowedRoles = ['member_admin', 'member', 'tenant_admin', 'tenant']
	}: {
		unitId: string;
		unitCode?: string;
		allowedRoles?: string[];
	} = $props();

	const roleLabels: Record<string, string> = {
		member_admin: 'member_admin (Owner Admin)',
		member: 'member (Family / Owner)',
		tenant_admin: 'tenant_admin (Primary Tenant)',
		tenant: 'tenant (Tenant Occupant)'
	};

	let invites = $state<UnitInvite[]>([]);
	let loading = $state(false);
	let busy = $state(false);
	let errorMsg = $state<string | null>(null);
	let copiedId = $state<string | null>(null);

	let inviteRole = $state('member');
	let maxUses = $state(1);
	let expiresInHours = $state(72);

	$effect(() => {
		if (allowedRoles.length > 0 && !allowedRoles.includes(inviteRole)) {
			inviteRole = allowedRoles[0];
		}
	});

	$effect(() => {
		if (unitId) {
			void loadInvites();
		}
	});

	async function loadInvites() {
		if (!unitId) return;
		loading = true;
		errorMsg = null;
		try {
			invites = await api.listUnitInvites(unitId);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			loading = false;
		}
	}

	async function createInvite(e: Event) {
		e.preventDefault();
		if (!unitId) return;
		busy = true;
		errorMsg = null;
		try {
			const created = await api.createUnitInvite(unitId, {
				role: inviteRole,
				max_uses: Number(maxUses) || 1,
				expires_in_hours: Number(expiresInHours) || 72
			});
			invites = [created, ...invites];
			await copyInviteLink(created);
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			busy = false;
		}
	}

	async function revokeInvite(inviteId: string) {
		busy = true;
		errorMsg = null;
		try {
			const revoked = await api.revokeUnitInvite(inviteId);
			invites = invites.map((i) => (i.invite_id === inviteId ? revoked : i));
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			busy = false;
		}
	}

	function buildJoinUrl(code: string): string {
		const origin = resolveAppOrigin();
		return origin ? `${origin}/join/${encodeURIComponent(code)}` : `/join/${encodeURIComponent(code)}`;
	}

	function getInviteStatus(inv: UnitInvite): 'revoked' | 'exhausted' | 'expired' | 'active' {
		if (!inv.is_active) return 'revoked';
		if (inv.used_count >= inv.max_uses) return 'exhausted';
		if (new Date(inv.expires_at).getTime() <= Date.now()) return 'expired';
		return 'active';
	}

	async function copyInviteLink(inv: UnitInvite) {
		const url = buildJoinUrl(inv.invite_code);
		try {
			await navigator.clipboard.writeText(url);
			copiedId = inv.invite_id;
			setTimeout(() => {
				if (copiedId === inv.invite_id) copiedId = null;
			}, 2500);
		} catch {
			// clipboard fallback handled by visual URL display
		}
	}
</script>

<Card padding="default" surface="subtle" class="space-y-4">
	<div>
		<h3 class="text-sm font-bold text-[var(--dls-ink-primary)]">
			{t('invites.title')} {unitCode ? `(${unitCode})` : ''}
		</h3>
		<p class="dls-body-sm">{t('invites.subtitle')}</p>
	</div>

	{#if errorMsg}
		<div class="rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] px-3 py-2 text-xs text-[#8f1329]">
			{errorMsg}
		</div>
	{/if}

	{#if allowedRoles.length > 0}
		<form onsubmit={createInvite} class="grid grid-cols-1 sm:grid-cols-3 gap-3 items-center text-xs">
			<Select
				bind:value={inviteRole}
				size="md"
				options={allowedRoles.map((r) => ({ value: r, label: roleLabels[r] ?? r }))}
			/>
			<div class="flex items-center gap-2 min-w-0">
				<Input
					type="number"
					min="1"
					max="25"
					bind:value={maxUses}
					size="md"
					mono
					class="w-20 shrink-0"
				/>
				<span class="text-[var(--dls-ink-secondary)] shrink-0">{t('common.uses')}</span>
				<Select
					value={String(expiresInHours)}
					size="md"
					class="flex-1 min-w-0"
					options={[
						{ value: '24', label: '24h' },
						{ value: '72', label: '3d' },
						{ value: '168', label: '7d' }
					]}
					onchange={(e) => {
						expiresInHours = Number((e.currentTarget as HTMLSelectElement).value);
					}}
				/>
			</div>
			<Button type="submit" variant="primary" size="md" disabled={busy}>
				{busy ? t('invites.generating') : t('invites.generateAction')}
			</Button>
		</form>
	{/if}

	{#if loading}
		<div class="text-xs text-[var(--dls-ink-muted)]">{t('common.loading')}</div>
	{:else if invites.length > 0}
		<div class="space-y-2 max-h-48 overflow-y-auto">
			{#each invites as inv}
				<div class="rounded-none border border-[var(--dls-border)] bg-white p-3 flex items-center justify-between gap-2 text-xs">
					<div class="min-w-0 flex-1">
						<div class="flex flex-wrap items-center gap-1.5">
							<Badge tone="accent">{inv.role}</Badge>
							<span class="font-mono text-[11px] text-[var(--dls-ink-secondary)] tabular-nums">
								{t('invites.usesSummary', { used: inv.used_count, max: inv.max_uses })}
							</span>
							{#if getInviteStatus(inv) === 'revoked'}
								<Badge tone="danger">{t('common.revoke')}</Badge>
							{:else if getInviteStatus(inv) === 'exhausted'}
								<Badge tone="neutral">{inv.used_count}/{inv.max_uses}</Badge>
							{:else if getInviteStatus(inv) === 'expired'}
								<Badge tone="warn">Expired</Badge>
							{:else}
								<Badge tone="ok">{t('common.active')}</Badge>
							{/if}
						</div>
						<div class="mt-1 truncate font-mono text-[11px] text-[var(--dls-ink-muted)]">{buildJoinUrl(inv.invite_code)}</div>
					</div>
					{#if getInviteStatus(inv) === 'active'}
						<div class="flex items-center gap-1.5 shrink-0">
							<Button variant="secondary" size="sm" onclick={() => void copyInviteLink(inv)}>
								{copiedId === inv.invite_id ? t('common.copied') : t('common.copy')}
							</Button>
							<Button variant="danger" size="sm" disabled={busy} onclick={() => void revokeInvite(inv.invite_id)}>
								{t('common.revoke')}
							</Button>
						</div>
					{/if}
				</div>
			{/each}
		</div>
	{:else}
		<div class="text-xs text-[var(--dls-ink-muted)]">{t('invites.noInvites')}</div>
	{/if}
</Card>
