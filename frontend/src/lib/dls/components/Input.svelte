<script lang="ts">
	import type { HTMLInputAttributes } from 'svelte/elements';
	import type { DlsControlSize } from '../tokens';

	interface Props {
		label?: string;
		id?: string;
		value?: string | number;
		type?: string;
		placeholder?: string;
		helper?: string;
		error?: string;
		size?: DlsControlSize;
		mono?: boolean;
		required?: boolean;
		disabled?: boolean;
		min?: string | number;
		max?: string | number;
		step?: string | number;
		minlength?: number;
		maxlength?: number;
		inputmode?: HTMLInputAttributes['inputmode'];
		autocomplete?: HTMLInputAttributes['autocomplete'];
		class?: string;
		oninput?: (e: Event) => void;
	}

	const fallbackId = $props.id();

	let {
		label,
		id,
		value = $bindable(''),
		type = 'text',
		placeholder,
		helper,
		error,
		size = 'md',
		mono = false,
		required = false,
		disabled = false,
		min,
		max,
		step,
		minlength,
		maxlength,
		inputmode,
		autocomplete,
		class: className = '',
		oninput
	}: Props = $props();

	let fieldId = $derived(id || fallbackId);

	let sizeClass = $derived.by(() => {
		switch (size) {
			case 'sm':
				return '!h-9 !px-3 !text-xs';
			case 'lg':
				return '!h-[52px] !px-4 !text-[15px]';
			default:
				return '!h-11 !px-4 !text-sm';
		}
	});
</script>

<div class="{label || error || helper ? 'space-y-1.5' : ''} min-w-0 {className}">
	{#if label}
		<label for={fieldId} class="block text-xs font-semibold text-[var(--dls-ink-secondary)]">
			{label}
		</label>
	{/if}
	<input
		id={fieldId}
		{type}
		bind:value
		{placeholder}
		{required}
		{disabled}
		{min}
		{max}
		{step}
		{minlength}
		{maxlength}
		{inputmode}
		{autocomplete}
		{oninput}
		class="field-input rounded-none {sizeClass} {mono ? 'font-mono tabular-nums' : ''} {error
			? 'border-[var(--dls-danger)] focus:border-[var(--dls-danger)]'
			: ''}"
	/>
	{#if error}
		<p class="text-xs font-medium text-[var(--dls-danger)]">{error}</p>
	{:else if helper}
		<p class="text-xs text-[var(--dls-ink-muted)]">{helper}</p>
	{/if}
</div>
