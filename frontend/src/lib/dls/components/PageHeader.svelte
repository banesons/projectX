<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		eyebrow?: string;
		title: string;
		titleMuted?: string;
		subtitle?: string;
		size?: 'h1' | 'display';
		actions?: Snippet;
	}

	let {
		eyebrow,
		title,
		titleMuted,
		subtitle,
		size = 'h1',
		actions
	}: Props = $props();
</script>

<header class="no-print dls-enter dls-bg-grid-nodes dls-hero-wash border border-[var(--dls-border)] px-6 sm:px-8 py-8 sm:py-10 min-w-0">
	<div class="w-full space-y-2.5 min-w-0">
		{#if eyebrow}
			<div class="dls-eyebrow flex items-center gap-2">
				<span class="inline-block h-1.5 w-1.5 bg-[var(--dls-accent)] shrink-0" aria-hidden="true"></span>
				<span>{eyebrow}</span>
			</div>
		{/if}
		<h1 class="{size === 'display' ? 'dls-display' : 'dls-h1'} w-full">
			{title}{#if titleMuted}{' '}<span class="dls-muted-inline">{titleMuted}</span>{/if}
		</h1>
	</div>

	{#if subtitle || actions}
		<div class="flex flex-wrap items-center justify-between gap-4 pt-4 min-w-0">
			{#if subtitle}
				<p class="dls-body-lg max-w-2xl min-w-0">{subtitle}</p>
			{:else}
				<div></div>
			{/if}
			{#if actions}
				<div class="flex flex-wrap items-center gap-3 shrink-0 min-w-0">
					{@render actions()}
				</div>
			{/if}
		</div>
	{/if}
</header>
