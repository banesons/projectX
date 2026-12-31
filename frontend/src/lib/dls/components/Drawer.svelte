<script lang="ts">
	import type { Snippet } from 'svelte';

	interface Props {
		open: boolean;
		title?: string;
		subtitle?: string;
		widthClass?: string;
		closeLabel?: string;
		onclose?: () => void;
		children: Snippet;
	}

	let {
		open = $bindable(false),
		title,
		subtitle,
		widthClass = 'max-w-xl',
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
	<div class="no-print fixed inset-0 z-50 flex justify-end">
		<button
			type="button"
			aria-label={closeLabel}
			onclick={handleClose}
			class="motion-backdrop fixed inset-0 bg-[#0A0A0B]/40"
		></button>
		<div
			role="dialog"
			aria-modal="true"
			class="motion-drawer-right relative z-10 flex h-full w-full {widthClass} flex-col border-l border-[var(--dls-border)] bg-[var(--dls-bg-canvas)]"
		>
			<div class="flex items-start justify-between gap-4 border-b border-[var(--dls-border)] px-6 py-5">
				<div class="min-w-0 space-y-1">
					{#if title}
						<h3 class="dls-h3 truncate">{title}</h3>
					{/if}
					{#if subtitle}
						<p class="dls-body-sm">{subtitle}</p>
					{/if}
				</div>
				<button
					type="button"
					onclick={handleClose}
					class="btn-tactile h-9 rounded-none border border-[var(--dls-border-strong)] px-4 text-xs font-semibold text-[var(--dls-ink-secondary)] hover:bg-[var(--dls-bg-subtle)] hover:border-[var(--dls-ink-primary)] shrink-0"
				>
					{closeLabel}
				</button>
			</div>
			<div class="flex-1 overflow-y-auto p-6 space-y-5">
				{@render children()}
			</div>
		</div>
	</div>
{/if}
