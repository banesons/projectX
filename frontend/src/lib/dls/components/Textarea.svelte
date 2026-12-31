<script lang="ts">
	interface Props {
		label?: string;
		id?: string;
		value?: string;
		rows?: number;
		placeholder?: string;
		helper?: string;
		error?: string;
		disabled?: boolean;
		required?: boolean;
		class?: string;
		oninput?: (e: Event) => void;
	}

	const fallbackId = $props.id();

	let {
		label,
		id,
		value = $bindable(''),
		rows = 3,
		placeholder,
		helper,
		error,
		disabled = false,
		required = false,
		class: className = '',
		oninput
	}: Props = $props();

	let fieldId = $derived(id || fallbackId);
</script>

<div class="space-y-1.5 {className}">
	{#if label}
		<label for={fieldId} class="block text-xs font-semibold text-[var(--dls-ink-secondary)]">
			{label}
		</label>
	{/if}
	<textarea
		id={fieldId}
		{rows}
		bind:value
		{placeholder}
		{disabled}
		{required}
		{oninput}
		class="field-input rounded-none {error ? 'border-[var(--dls-danger)]' : ''}"
	></textarea>
	{#if error}
		<p class="text-xs font-medium text-[var(--dls-danger)]">{error}</p>
	{:else if helper}
		<p class="text-xs text-[var(--dls-ink-muted)]">{helper}</p>
	{/if}
</div>
