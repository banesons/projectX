<script lang="ts">
	import type { DlsControlSize } from '../tokens';

	export interface SelectOption {
		value: string;
		label: string;
		meta?: string;
		disabled?: boolean;
	}

	interface Props {
		label?: string;
		ariaLabel?: string;
		id?: string;
		value?: string;
		options: SelectOption[];
		placeholder?: string;
		helper?: string;
		error?: string;
		size?: DlsControlSize;
		align?: 'left' | 'right';
		searchable?: boolean;
		searchPlaceholder?: string;
		disabled?: boolean;
		required?: boolean;
		class?: string;
		triggerClass?: string;
		onchange?: (e: Event) => void;
	}

	const fallbackId = $props.id();

	let {
		label,
		ariaLabel,
		id,
		value = $bindable(''),
		options = [],
		placeholder = 'Select…',
		helper,
		error,
		size = 'md',
		align = 'left',
		searchable = false,
		searchPlaceholder = 'Search…',
		disabled = false,
		required = false,
		class: className = '',
		triggerClass = '',
		onchange
	}: Props = $props();

	let fieldId = $derived(id || fallbackId);
	let listboxId = $derived(`${fieldId}-listbox`);
	let open = $state(false);
	let searchQuery = $state('');
	let activeIndex = $state(-1);
	let rootEl = $state<HTMLDivElement | null>(null);
	let searchInputEl = $state<HTMLInputElement | null>(null);

	let filteredOptions = $derived.by(() => {
		const q = searchQuery.trim().toLowerCase();
		if (!searchable || !q) return options;
		return options.filter(
			(opt) =>
				opt.label.toLowerCase().includes(q) ||
				opt.value.toLowerCase().includes(q) ||
				(opt.meta && opt.meta.toLowerCase().includes(q))
		);
	});

	let selectedOption = $derived(options.find((opt) => opt.value === String(value ?? '')));

	let heightClass = $derived.by(() => {
		switch (size) {
			case 'sm':
				return 'h-9 px-3 text-xs';
			case 'lg':
				return 'h-[52px] px-4 text-[15px]';
			default:
				return 'h-11 px-4 text-sm';
		}
	});

	function closeMenu() {
		open = false;
		searchQuery = '';
		activeIndex = -1;
	}

	function openMenu() {
		if (disabled) return;
		open = true;
		searchQuery = '';
		const currentIdx = filteredOptions.findIndex((opt) => opt.value === String(value ?? ''));
		activeIndex = currentIdx >= 0 ? currentIdx : filteredOptions.findIndex((opt) => !opt.disabled);
		if (searchable) {
			queueMicrotask(() => searchInputEl?.focus());
		}
	}

	function toggleMenu() {
		if (open) closeMenu();
		else openMenu();
	}

	function commitSelection(opt: SelectOption) {
		if (opt.disabled) return;
		value = opt.value;
		closeMenu();
		const syntheticEvent = {
			currentTarget: { value: opt.value },
			target: { value: opt.value }
		} as unknown as Event;
		onchange?.(syntheticEvent);
	}

	function moveActive(delta: 1 | -1) {
		if (filteredOptions.length === 0) return;
		let next = activeIndex;
		for (let i = 0; i < filteredOptions.length; i++) {
			next = (next + delta + filteredOptions.length) % filteredOptions.length;
			if (!filteredOptions[next]?.disabled) {
				activeIndex = next;
				return;
			}
		}
	}

	function handleTriggerKeydown(e: KeyboardEvent) {
		if (disabled) return;
		if (e.key === 'Escape') {
			closeMenu();
			return;
		}
		if (e.key === 'ArrowDown') {
			e.preventDefault();
			if (!open) openMenu();
			else moveActive(1);
			return;
		}
		if (e.key === 'ArrowUp') {
			e.preventDefault();
			if (!open) openMenu();
			else moveActive(-1);
			return;
		}
		if (e.key === 'Enter' || e.key === ' ') {
			e.preventDefault();
			if (!open) {
				openMenu();
			} else if (activeIndex >= 0 && filteredOptions[activeIndex]) {
				commitSelection(filteredOptions[activeIndex]);
			}
		}
	}

	$effect(() => {
		if (!open) return;
		const onDocClick = (e: MouseEvent) => {
			if (rootEl && !rootEl.contains(e.target as Node)) {
				closeMenu();
			}
		};
		document.addEventListener('mousedown', onDocClick);
		return () => document.removeEventListener('mousedown', onDocClick);
	});
</script>

<div class="relative min-w-0 {label || error || helper ? 'space-y-1.5' : ''} {className}" bind:this={rootEl}>
	{#if label}
		<label for={fieldId} class="block text-xs font-semibold text-[var(--dls-ink-secondary)]">
			{label}
		</label>
	{/if}

	<button
		type="button"
		id={fieldId}
		role="combobox"
		aria-controls={listboxId}
		aria-expanded={open}
		aria-haspopup="listbox"
		aria-label={ariaLabel}
		aria-required={required || undefined}
		{disabled}
		onclick={toggleMenu}
		onkeydown={handleTriggerKeydown}
		class="flex w-full items-center justify-between gap-3 rounded-none border bg-[var(--dls-bg-canvas)] font-medium text-left transition-colors whitespace-nowrap focus:outline-none disabled:opacity-45 disabled:pointer-events-none {heightClass} {error
			? 'border-[var(--dls-danger)]'
			: open
				? 'border-[var(--dls-ink-primary)]'
				: 'border-[var(--dls-border-strong)] hover:border-[var(--dls-ink-primary)] focus:border-[var(--dls-ink-primary)]'} {triggerClass}"
	>
		<span class="truncate min-w-0 {selectedOption ? 'text-[var(--dls-ink-primary)]' : 'text-[var(--dls-ink-muted)]'}">
			{selectedOption ? selectedOption.label : placeholder}
		</span>
		<svg
			class="h-4 w-4 shrink-0 text-[var(--dls-ink-secondary)] transition-transform duration-150 {open ? 'rotate-180 text-[var(--dls-ink-primary)]' : ''}"
			viewBox="0 0 16 16"
			fill="none"
			aria-hidden="true"
		>
			<path d="M4 6l4 4 4-4" stroke="currentColor" stroke-width="1.5" stroke-linecap="square" />
		</svg>
	</button>

	{#if open}
		<div
			id={listboxId}
			role="listbox"
			aria-label={label || ariaLabel || placeholder}
			class="motion-popover {align === 'right' ? 'motion-popover-right right-0' : 'left-0'} absolute z-50 mt-1 min-w-full w-max max-w-[min(360px,90vw)] max-h-72 overflow-y-auto rounded-none border border-[var(--dls-ink-primary)] bg-[var(--dls-bg-canvas)]"
		>
			{#if searchable}
				<div class="sticky top-0 z-10 border-b border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-2">
					<input
						bind:this={searchInputEl}
						type="text"
						bind:value={searchQuery}
						placeholder={searchPlaceholder}
						onkeydown={handleTriggerKeydown}
						class="h-9 w-full rounded-none border border-[var(--dls-border-strong)] bg-[var(--dls-bg-subtle)] px-3 text-xs text-[var(--dls-ink-primary)] placeholder:text-[var(--dls-ink-muted)] focus:border-[var(--dls-ink-primary)] focus:outline-none"
					/>
				</div>
			{/if}

			{#if filteredOptions.length === 0}
				<div class="px-4 py-3 text-xs text-[var(--dls-ink-muted)]">—</div>
			{:else}
				{#each filteredOptions as opt, i (opt.value + ':' + i)}
					<button
						type="button"
						role="option"
						aria-selected={opt.value === String(value ?? '')}
						disabled={opt.disabled}
						onclick={() => commitSelection(opt)}
						onmouseenter={() => (activeIndex = i)}
						class="flex w-full items-center justify-between gap-4 px-4 py-3 text-left text-sm transition-colors disabled:opacity-40 disabled:pointer-events-none {i === activeIndex
							? 'bg-[var(--dls-bg-hover)]'
							: 'bg-[var(--dls-bg-canvas)] hover:bg-[var(--dls-bg-hover)]'} {opt.value === String(value ?? '')
							? 'font-bold text-[var(--dls-ink-primary)]'
							: 'font-normal text-[var(--dls-ink-secondary)]'}"
					>
						<span class="min-w-0 flex-1 truncate">
							<span>{opt.label}</span>
							{#if opt.meta}
								<span class="ml-2 font-mono text-xs text-[var(--dls-ink-muted)]">{opt.meta}</span>
							{/if}
						</span>
						{#if opt.value === String(value ?? '')}
							<svg
								class="h-4 w-4 shrink-0 text-[var(--dls-ink-primary)]"
								viewBox="0 0 16 16"
								fill="none"
								aria-hidden="true"
							>
								<path d="M3.5 8.5l3 3 6-6" stroke="currentColor" stroke-width="1.75" stroke-linecap="square" />
							</svg>
						{/if}
					</button>
				{/each}
			{/if}
		</div>
	{/if}

	{#if error}
		<p class="text-xs font-medium text-[var(--dls-danger)]">{error}</p>
	{:else if helper}
		<p class="text-xs text-[var(--dls-ink-muted)]">{helper}</p>
	{/if}
</div>
