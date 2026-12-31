<script lang="ts">
	interface Props {
		height?: string;
		width?: string;
		class?: string;
	}

	let { height, width, class: className = '' }: Props = $props();

	let inlineStyle = $derived(
		[height ? `height: ${height}` : '', width ? `width: ${width}` : ''].filter(Boolean).join('; ')
	);
</script>

<div
	aria-hidden="true"
	class="dls-skeleton rounded-none {className}"
	style={inlineStyle || undefined}
></div>
