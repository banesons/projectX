<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		eyebrow?: string;
		title: string;
		description?: string;
		class?: string;
		actions?: Snippet;
	}

	let { eyebrow, title, description, class: className = '', actions }: Props = $props();
</script>

<div class="rounded-none border border-dashed border-[var(--dls-border-strong)] bg-[var(--dls-bg-subtle)]/40 px-6 py-14 text-center {className}">
	<div class="mx-auto max-w-md space-y-2.5">
		{#if eyebrow}
			<div class="dls-eyebrow">{eyebrow}</div>
		{/if}
		<h3 class="dls-h3">{title}</h3>
		{#if description}
			<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{description}</p>
		{/if}
		{#if actions}
			<div class="pt-3 flex flex-wrap items-center justify-center gap-2.5">
				{@render actions()}
			</div>
		{/if}
	</div>
</div>
