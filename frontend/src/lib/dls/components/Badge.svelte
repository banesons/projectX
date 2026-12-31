<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		tone?: 'neutral' | 'accent' | 'ok' | 'warn' | 'danger';
		size?: 'xs' | 'sm' | 'md' | 'lg';
		dot?: boolean;
		pulse?: boolean;
		class?: string;
		children: Snippet;
	}

	let {
		tone = 'neutral',
		size = 'xs',
		dot = false,
		pulse = false,
		class: className = '',
		children
	}: Props = $props();

	let toneClasses = $derived.by(() => {
		switch (tone) {
			case 'accent':
				return {
					box: 'bg-[var(--dls-accent-soft)] text-[var(--dls-accent-hover)] border-[#f8cdb9]',
					dot: 'bg-[var(--dls-accent)]'
				};
			case 'ok':
				return {
					box: 'bg-[var(--dls-ok-soft)] text-[#0a5c43] border-[#b6e2d3]',
					dot: 'bg-[var(--dls-ok)]'
				};
			case 'warn':
				return {
					box: 'bg-[var(--dls-warn-soft)] text-[#853c07] border-[#f7d9a8]',
					dot: 'bg-[var(--dls-warn)]'
				};
			case 'danger':
				return {
					box: 'bg-[var(--dls-danger-soft)] text-[#8f1329] border-[#f3b8c2]',
					dot: 'bg-[var(--dls-danger)]'
				};
			default:
				return {
					box: 'bg-[var(--dls-bg-subtle)] text-[var(--dls-ink-secondary)] border-[var(--dls-border)]',
					dot: 'bg-[var(--dls-ink-muted)]'
				};
		}
	});

	let sizeClass = $derived.by(() => {
		switch (size) {
			case 'sm':
				return 'h-9 px-3 text-xs';
			case 'md':
				return 'h-11 px-4 text-xs';
			case 'lg':
				return 'h-[52px] px-5 text-sm';
			default:
				return 'h-7 px-2.5 text-[11px]';
		}
	});
</script>

<span
	class="inline-flex items-center gap-1.5 rounded-none border font-semibold tracking-wide whitespace-nowrap {sizeClass} {toneClasses.box} {className}"
>
	{#if dot}
		<span
			class="h-1.5 w-1.5 rounded-none {toneClasses.dot} {pulse ? 'dls-live-dot' : ''}"
			aria-hidden="true"
		></span>
	{/if}
	{@render children()}
</span>
