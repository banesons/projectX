<script lang="ts">
	import type { User } from '$lib/api/types';
	import { Badge } from '$lib/dls';
	import { t } from '$lib/i18n';

	interface Props {
		user: Pick<User, 'isActive' | 'isVerified' | 'accountType'>;
	}

	let { user }: Props = $props();

	let info = $derived.by(() => {
		if (!user.isActive) return { label: t('badges.suspended'), tone: 'danger' as const };
		if (user.accountType === 'guest') return { label: t('badges.guest'), tone: 'warn' as const };
		if (user.isVerified) return { label: t('badges.verified'), tone: 'ok' as const };
		return { label: t('badges.unverified'), tone: 'neutral' as const };
	});
</script>

<Badge tone={info.tone} dot>{info.label}</Badge>
