<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		cols?: 2 | 3 | 4;
		stagger?: boolean;
		class?: string;
		children: Snippet;
	}

	let { cols = 4, stagger = true, class: className = '', children }: Props = $props();

	let gridClass = $derived.by(() => {
		switch (cols) {
			case 2:
				return 'grid-cols-1 sm:grid-cols-2';
			case 3:
				return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-3';
			default:
				return 'grid-cols-1 sm:grid-cols-2 lg:grid-cols-4';
		}
	});
</script>

<div
	class="grid {gridClass} {stagger ? 'dls-stagger' : ''} border-t border-l border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] min-w-0 {className}"
>
	{@render children()}
</div>
