<script lang="ts">
	interface Props {
		eyebrow: string;
		value: string | number;
		sublabel?: string;
		tone?: 'default' | 'accent' | 'ok' | 'warn' | 'danger';
		variant?: 'plain' | 'cell' | 'inverted';
		mono?: boolean;
		class?: string;
	}

	let {
		eyebrow,
		value,
		sublabel,
		tone = 'default',
		variant = 'plain',
		mono = false,
		class: className = ''
	}: Props = $props();

	let toneColor = $derived.by(() => {
		if (variant === 'inverted') {
			return 'text-white';
		}
		switch (tone) {
			case 'accent':
				return 'text-[var(--dls-accent)]';
			case 'ok':
				return 'text-[var(--dls-ok)]';
			case 'warn':
				return 'text-[var(--dls-warn)]';
			case 'danger':
				return 'text-[var(--dls-danger)]';
			default:
				return 'text-[var(--dls-ink-primary)]';
		}
	});

	let surfaceClass = $derived.by(() => {
		if (variant === 'inverted') {
			return 'bg-[#0A0A0B] text-white border-r border-b border-[#0A0A0B]';
		}
		if (variant === 'cell') {
			return 'bg-[var(--dls-bg-canvas)] border-r border-b border-[var(--dls-border)]';
		}
		return 'bg-transparent';
	});

	let padClass = $derived(variant === 'plain' ? 'py-2' : 'p-7 sm:p-8');
</script>

<div class="min-w-0 flex flex-col justify-between rounded-none {surfaceClass} {padClass} {className}">
	<div class="dls-eyebrow flex items-center gap-2 {variant === 'inverted' ? 'text-white/65' : ''}">
		{#if variant === 'inverted'}
			<span class="inline-block h-1.5 w-1.5 bg-[var(--dls-accent)] shrink-0" aria-hidden="true"></span>
		{/if}
		<span>{eyebrow}</span>
	</div>
	{#key value}
		<div
			class="mt-3 tabular-nums font-bold dls-kpi dls-kpi-value {mono ? 'font-mono' : ''} {toneColor}"
			style={variant === 'inverted' ? 'color: #FFFFFF;' : undefined}
		>
			{value}
		</div>
	{/key}
	{#if sublabel}
		<div class="mt-2 dls-body-sm {variant === 'inverted' ? 'text-white/70' : 'text-[var(--dls-ink-muted)]'}">
			{sublabel}
		</div>
	{/if}
</div>
