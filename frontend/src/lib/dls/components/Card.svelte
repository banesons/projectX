<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		padding?: 'none' | 'default' | 'spacious';
		surface?: 'white' | 'subtle';
		class?: string;
		children: Snippet;
	}

	let {
		padding = 'default',
		surface = 'white',
		class: className = '',
		children
	}: Props = $props();

	let padClass = $derived(
		padding === 'none'
			? ''
			: padding === 'spacious'
				? 'p-8 sm:p-10'
				: 'p-8'
	);

	let bgClass = $derived(
		surface === 'subtle' ? 'bg-[var(--dls-bg-subtle)]' : 'bg-[var(--dls-bg-canvas)]'
	);
</script>

<div class="rounded-none border border-[var(--dls-border)] {bgClass} {padClass} min-w-0 {className}">
	{@render children()}
</div>
