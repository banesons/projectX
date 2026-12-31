<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		open: boolean;
		title?: string;
		subtitle?: string;
		maxWidth?: string;
		closeLabel?: string;
		onclose?: () => void;
		children: Snippet;
	}

	let {
		open = $bindable(false),
		title,
		subtitle,
		maxWidth = 'max-w-lg',
		closeLabel = 'Close',
		onclose,
		children
	}: Props = $props();

	function handleClose() {
		open = false;
		onclose?.();
	}

	function handleKeydown(e: KeyboardEvent) {
		if (open && e.key === 'Escape') {
			handleClose();
		}
	}
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
	<div class="no-print fixed inset-0 z-50 flex items-center justify-center p-4">
		<button
			type="button"
			aria-label={closeLabel}
			onclick={handleClose}
			class="motion-backdrop fixed inset-0 bg-[#0A0A0B]/45"
		></button>
		<div
			role="dialog"
			aria-modal="true"
			class="motion-dialog relative z-10 w-full {maxWidth} rounded-none border border-[var(--dls-ink-primary)] bg-[var(--dls-bg-canvas)] p-8 max-h-[90vh] overflow-y-auto space-y-6"
		>
			{#if title || subtitle}
				<div class="flex items-start justify-between gap-4 border-b border-[var(--dls-border)] pb-4">
					<div class="space-y-1">
						{#if title}
							<h3 class="dls-h3">{title}</h3>
						{/if}
						{#if subtitle}
							<p class="dls-body-sm">{subtitle}</p>
						{/if}
					</div>
					<button
						type="button"
						onclick={handleClose}
						class="btn-tactile h-9 rounded-none border border-[var(--dls-border-strong)] px-4 text-xs font-semibold text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-subtle)] hover:border-[var(--dls-ink-primary)]"
					>
						{closeLabel}
					</button>
				</div>
			{/if}
			{@render children()}
		</div>
	</div>
{/if}
