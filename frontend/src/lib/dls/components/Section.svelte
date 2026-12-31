<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		eyebrow?: string;
		title?: string;
		subtitle?: string;
		class?: string;
		actions?: Snippet;
		children: Snippet;
	}

	let {
		eyebrow,
		title,
		subtitle,
		class: className = '',
		actions,
		children
	}: Props = $props();
</script>

<section class="space-y-6 min-w-0 {className}">
	{#if eyebrow || title || subtitle || actions}
		<div class="flex flex-wrap items-end justify-between gap-4 min-w-0">
			<div class="min-w-0 space-y-1.5 flex-1">
				{#if eyebrow}
					<div class="dls-eyebrow">{eyebrow}</div>
				{/if}
				{#if title}
					<h2 class="dls-h2">{title}</h2>
				{/if}
				{#if subtitle}
					<p class="dls-body-sm max-w-3xl">{subtitle}</p>
				{/if}
			</div>
			{#if actions}
				<div class="flex flex-wrap items-center gap-3 shrink-0">
					{@render actions()}
				</div>
			{/if}
		</div>
	{/if}
	{@render children()}
</section>
