<script lang="ts">
	import { onMount } from 'svelte';
	import { Button } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';
	import {
		checkNotificationState,
		dismissLiveAlert,
		enableNotifications,
		isPushSubscribed,
		notificationPermission,
		notificationState,
		vapidEnabled
	} from '$lib/notifications';
	import { activeTenant } from '$lib/stores/session';

	onMount(() => {
		void checkNotificationState();
	});

	$effect(() => {
		if ($activeTenant?.tenant_id) {
			void checkNotificationState();
		}
	});

	async function handleEnableClick() {
		const result = await enableNotifications();
		trackEvent('notification_permission_prompted', { result });
	}
</script>

{#if $notificationState.liveAlert}
	<div
		role="status"
		class="no-print motion-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-none border border-[var(--dls-action-bg)] bg-[var(--dls-action-bg)] px-4 py-3 text-sm text-white"
	>
		<div class="flex items-center gap-2.5">
			<span class="inline-block h-2 w-2 rounded-none bg-[var(--dls-accent)] shrink-0" aria-hidden="true"></span>
			<span>
				<strong class="font-semibold">{$notificationState.liveAlert.title}</strong>
				<span class="text-white/85"> — {$notificationState.liveAlert.body}</span>
			</span>
		</div>
		<button
			type="button"
			onclick={() => dismissLiveAlert()}
			class="btn-tactile rounded-none border border-white/25 bg-white/10 px-3 py-1 text-xs font-semibold text-white hover:bg-white/20"
		>
			{t('common.dismiss')}
		</button>
	</div>
{/if}

{#if $notificationState.initialized && $notificationPermission !== 'granted'}
	{#if $notificationPermission === 'default'}
		<div class="no-print motion-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] px-4 py-3 text-sm text-[#7c3508]">
			<div>
				<strong class="font-semibold">{t('notifications.alertsOffTitle')}</strong> {t('notifications.alertsOffBody')}
			</div>
			<Button
				variant="primary"
				size="sm"
				disabled={$notificationState.busy}
				onclick={() => void handleEnableClick()}
			>
				{$notificationState.busy ? t('notifications.enabling') : t('notifications.enableAction')}
			</Button>
		</div>
	{:else if $notificationPermission === 'denied'}
		<div class="no-print motion-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] px-4 py-3 text-sm text-[#8f1329]">
			<div>
				<strong class="font-semibold">{t('notifications.blockedTitle')}</strong> {t('notifications.blockedBody')}
			</div>
			<Button variant="secondary" size="sm" onclick={() => void checkNotificationState()}>
				{t('common.recheck')}
			</Button>
		</div>
	{:else}
		<div class="no-print motion-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-4 py-3 text-sm text-[var(--dls-ink-secondary)]">
			<div>
				{t('notifications.unsupportedBodyPrefix')}
				<strong class="font-semibold text-[var(--dls-ink-primary)]">{t('notifications.unsupportedBodyAction')}</strong>
				{t('notifications.unsupportedBodySuffix')}
			</div>
		</div>
	{/if}
{:else if $notificationState.initialized && $notificationPermission === 'granted' && $vapidEnabled && !$isPushSubscribed && !$notificationState.optedOut && $activeTenant}
	<div class="no-print motion-banner mb-6 flex flex-wrap items-center justify-between gap-3 rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] px-4 py-3 text-sm text-[#7c3508]">
		<div>
			<strong class="font-semibold">{t('notifications.pendingTitle')}</strong>
			{$notificationState.statusMessage || t('notifications.pendingBodyFallback')}
		</div>
		<Button
			variant="primary"
			size="sm"
			disabled={$notificationState.busy}
			onclick={() => void handleEnableClick()}
		>
			{$notificationState.busy ? t('notifications.registering') : t('notifications.registerWebPush')}
		</Button>
	</div>
{/if}
