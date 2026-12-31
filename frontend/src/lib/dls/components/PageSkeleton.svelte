<script lang="ts">
	import Skeleton from './Skeleton.svelte';

	interface Props {
		variant?: 'dashboard' | 'split' | 'table' | 'desk';
		class?: string;
	}

	let { variant = 'dashboard', class: className = '' }: Props = $props();
</script>

<div role="status" aria-busy="true" class="space-y-12 min-w-0 {className}">
	{#if variant === 'dashboard'}
		<!-- Workspace Strip Skeleton -->
		<div class="grid grid-cols-1 md:grid-cols-3 border-y border-[var(--dls-border)] divide-y md:divide-y-0 md:divide-x divide-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-6 sm:px-8">
			<div class="py-6 md:pr-8 space-y-2.5">
				<Skeleton class="h-3 w-28" />
				<Skeleton class="h-8 w-56" />
				<Skeleton class="h-3 w-40" />
			</div>
			<div class="py-6 md:px-8 space-y-2.5">
				<Skeleton class="h-3 w-28" />
				<Skeleton class="h-6 w-44" />
				<Skeleton class="h-3 w-36" />
			</div>
			<div class="py-6 md:pl-8 space-y-2.5">
				<Skeleton class="h-3 w-28" />
				<div class="flex gap-2">
					<Skeleton class="h-7 w-16" />
					<Skeleton class="h-7 w-16" />
				</div>
			</div>
		</div>

		<!-- MetricGrid Skeleton -->
		<div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 border-t border-l border-[var(--dls-border)]">
			{#each [1, 2, 3, 4, 5, 6] as _}
				<div class="border-r border-b border-[var(--dls-border)] p-8 space-y-4">
					<Skeleton class="h-3 w-24" />
					<Skeleton class="h-12 w-20" />
				</div>
			{/each}
		</div>

		<!-- 2-Column Pillars Skeleton -->
		<div class="grid grid-cols-1 lg:grid-cols-2 border-t border-l border-[var(--dls-border)]">
			{#each [1, 2] as _}
				<div class="border-r border-b border-[var(--dls-border)] p-8 sm:p-10 space-y-6">
					<div class="flex items-center justify-between gap-4">
						<Skeleton class="h-8 w-44" />
						<Skeleton class="h-7 w-20" />
					</div>
					<div class="grid grid-cols-2 border-t border-l border-[var(--dls-border)]">
						{#each [1, 2, 3, 4] as __}
							<div class="border-r border-b border-[var(--dls-border)] p-6 space-y-3">
								<Skeleton class="h-3 w-20" />
								<Skeleton class="h-10 w-16" />
							</div>
						{/each}
					</div>
					<div class="flex gap-3">
						<Skeleton class="h-11 w-32" />
						<Skeleton class="h-11 w-32" />
					</div>
				</div>
			{/each}
		</div>
	{:else if variant === 'split'}
		<div class="grid grid-cols-1 lg:grid-cols-2 gap-6">
			{#each [1, 2] as _}
				<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 space-y-5">
					<Skeleton class="h-6 w-48" />
					<Skeleton class="h-4 w-3/4" />
					<Skeleton class="h-11 w-full" />
					<Skeleton class="h-11 w-full" />
					<Skeleton class="h-11 w-40" />
				</div>
			{/each}
		</div>
	{:else if variant === 'table'}
		<div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 border-t border-l border-[var(--dls-border)]">
			{#each [1, 2, 3, 4] as _}
				<div class="border-r border-b border-[var(--dls-border)] p-7 space-y-3">
					<Skeleton class="h-3 w-24" />
					<Skeleton class="h-11 w-24" />
				</div>
			{/each}
		</div>
		<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] divide-y divide-[var(--dls-border)]">
			<div class="bg-[var(--dls-bg-subtle)] px-5 py-3.5 flex gap-6">
				<Skeleton class="h-3 w-24" />
				<Skeleton class="h-3 w-32" />
				<Skeleton class="h-3 w-20 ml-auto" />
			</div>
			{#each [1, 2, 3, 4, 5] as _}
				<div class="px-5 py-4 flex items-center gap-6">
					<Skeleton class="h-4 w-28" />
					<Skeleton class="h-4 w-48" />
					<Skeleton class="h-7 w-20 ml-auto" />
				</div>
			{/each}
		</div>
	{:else}
		<!-- Desk Skeleton (Floor Strip + 3-Col POS/Guard) -->
		<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-6 space-y-4">
			<Skeleton class="h-3 w-32" />
			<div class="grid grid-cols-3 sm:grid-cols-6 gap-3">
				{#each [1, 2, 3, 4, 5, 6] as _}
					<Skeleton class="h-16 w-full" />
				{/each}
			</div>
		</div>
		<div class="grid grid-cols-1 lg:grid-cols-3 gap-6">
			{#each [1, 2, 3] as _}
				<div class="border border-[var(--dls-border)] bg-[var(--dls-bg-canvas)] p-8 space-y-4">
					<Skeleton class="h-6 w-40" />
					<Skeleton class="h-24 w-full" />
					<Skeleton class="h-11 w-full" />
					<Skeleton class="h-11 w-full" />
				</div>
			{/each}
		</div>
	{/if}
</div>
