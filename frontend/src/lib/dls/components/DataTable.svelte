<script lang="ts">
	import type { Snippet } from 'svelte';

	export interface TableHeader {
		key: string;
		label: string;
		align?: 'left' | 'right';
	}

	interface Props {
		headers: TableHeader[];
		class?: string;
		children: Snippet;
	}

	let { headers, class: className = '', children }: Props = $props();
</script>

<div class="overflow-x-auto rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] min-w-0 {className}">
	<table class="w-full text-left border-collapse">
		<thead class="border-b border-[var(--dls-border)] bg-[var(--dls-bg-subtle)]">
			<tr>
				{#each headers as h}
					<th class="dls-eyebrow px-5 py-3.5 {h.align === 'right' ? 'text-right' : 'text-left'}">
						{h.label}
					</th>
				{/each}
			</tr>
		</thead>
		<tbody class="divide-y divide-[var(--dls-border)] text-sm">
			{@render children()}
		</tbody>
	</table>
</div>
