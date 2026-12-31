<script lang="ts">
	export interface TabItem {
		id: string;
		label: string;
		count?: number | string;
	}

	interface Props {
		items: TabItem[];
		active: string;
		variant?: 'underline' | 'pill';
		class?: string;
		onchange?: (id: string) => void;
	}

	let {
		items,
		active = $bindable(''),
		variant = 'underline',
		class: className = '',
		onchange
	}: Props = $props();

	let containerEl = $state<HTMLDivElement | null>(null);
	let buttonEls = $state<Record<string, HTMLButtonElement | null>>({});
	let indicatorX = $state(0);
	let indicatorScaleX = $state(0);
	let indicatorVisible = $state(false);

	function updateIndicator() {
		if (variant !== 'underline' || !containerEl) return;
		const activeBtn = buttonEls[active];
		if (!activeBtn) {
			indicatorVisible = false;
			return;
		}
		const containerRect = containerEl.getBoundingClientRect();
		const btnRect = activeBtn.getBoundingClientRect();
		if (containerRect.width === 0) return;
		indicatorX = btnRect.left - containerRect.left;
		indicatorScaleX = btnRect.width / containerRect.width;
		indicatorVisible = true;
	}

	$effect(() => {
		active;
		items;
		variant;
		queueMicrotask(() => updateIndicator());
	});

	$effect(() => {
		if (variant !== 'underline' || !containerEl) return;
		const ro = new ResizeObserver(() => updateIndicator());
		ro.observe(containerEl);
		return () => ro.disconnect();
	});

	function select(id: string) {
		active = id;
		onchange?.(id);
	}
</script>

{#if variant === 'pill'}
	<div class="inline-flex flex-wrap gap-1 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-1 {className}">
		{#each items as item}
			<button
				type="button"
				onclick={() => select(item.id)}
				class="btn-tactile h-9 rounded-none px-4 text-xs font-semibold {active === item.id
					? 'bg-[var(--dls-action-bg)] text-white'
					: 'text-[var(--dls-ink-secondary)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{item.label}
				{#if item.count !== undefined}
					<span class="ml-1.5 font-mono opacity-75">{item.count}</span>
				{/if}
			</button>
		{/each}
	</div>
{:else}
	<div
		bind:this={containerEl}
		class="relative flex flex-wrap gap-7 border-b border-[var(--dls-border)] {className}"
	>
		{#each items as item (item.id)}
			<button
				type="button"
				bind:this={buttonEls[item.id]}
				onclick={() => select(item.id)}
				class="pb-3.5 text-sm font-semibold transition-colors whitespace-nowrap {active === item.id
					? 'text-[var(--dls-ink-primary)]'
					: 'text-[var(--dls-ink-muted)] hover:text-[var(--dls-ink-primary)]'}"
			>
				{item.label}
				{#if item.count !== undefined}
					<span class="ml-1.5 rounded-none bg-[var(--dls-bg-subtle)] px-1.5 py-0.5 font-mono text-[11px] text-[var(--dls-ink-secondary)]">
						{item.count}
					</span>
				{/if}
			</button>
		{/each}
		<span
			aria-hidden="true"
			class="nav-indicator bg-[var(--dls-ink-primary)]"
			style="opacity: {indicatorVisible ? 1 : 0}; transform: translateX({indicatorX}px) scaleX({indicatorScaleX});"
		></span>
	</div>
{/if}
