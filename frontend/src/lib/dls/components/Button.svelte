<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { DlsControlSize } from '../tokens';

	interface Props {
		variant?: 'primary' | 'accent' | 'secondary' | 'ghost' | 'danger';
		size?: DlsControlSize;
		type?: 'button' | 'submit' | 'reset';
		href?: string;
		target?: string;
		rel?: string;
		disabled?: boolean;
		class?: string;
		onclick?: (e: MouseEvent) => void;
		children: Snippet;
	}

	let {
		variant = 'primary',
		size = 'md',
		type = 'button',
		href,
		target,
		rel,
		disabled = false,
		class: className = '',
		onclick,
		children
	}: Props = $props();

	let variantClass = $derived.by(() => {
		switch (variant) {
			case 'accent':
				return 'bg-[var(--dls-accent)] text-white border border-transparent hover:bg-[var(--dls-accent-hover)]';
			case 'secondary':
				return 'bg-[var(--dls-bg-canvas)] text-[var(--dls-ink-primary)] border border-[var(--dls-border-strong)] hover:bg-[var(--dls-bg-subtle)] hover:border-[var(--dls-ink-primary)]';
			case 'ghost':
				return 'bg-transparent text-[var(--dls-ink-secondary)] border border-transparent hover:bg-[var(--dls-bg-hover)] hover:text-[var(--dls-ink-primary)]';
			case 'danger':
				return 'bg-[var(--dls-danger-soft)] text-[var(--dls-danger)] border border-[#f3b8c2] hover:bg-[#fbdce2]';
			default:
				return 'bg-[var(--dls-action-bg)] text-white border border-transparent hover:bg-[var(--dls-action-hover)]';
		}
	});

	let sizeClass = $derived.by(() => {
		switch (size) {
			case 'sm':
				return 'h-9 px-4 text-xs tracking-[0.01em]';
			case 'lg':
				return 'h-[52px] px-7 text-sm tracking-[0.01em]';
			default:
				return 'h-11 px-5 text-sm tracking-[0.005em]';
		}
	});
</script>

{#if href}
	<a
		{href}
		{target}
		rel={rel ?? (target === '_blank' ? 'noopener noreferrer' : undefined)}
		class="btn-tactile inline-flex items-center justify-center gap-2 rounded-none font-semibold whitespace-nowrap {variantClass} {sizeClass} {className}"
	>
		{@render children()}
	</a>
{:else}
	<button
		{type}
		{disabled}
		{onclick}
		class="btn-tactile inline-flex items-center justify-center gap-2 rounded-none font-semibold whitespace-nowrap disabled:opacity-45 disabled:pointer-events-none {variantClass} {sizeClass} {className}"
	>
		{@render children()}
	</button>
{/if}
