<script lang="ts">
	import { Button } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { captureBrowserPosition, parseCoordinates } from '$lib/location';

	interface Props {
		addressLine1?: string;
		addressLine2?: string;
		city?: string;
		stateName?: string;
		pincode?: string;
		latitude?: string;
		longitude?: string;
		geofenceRadiusM?: number;
		showAddressLine2?: boolean;
	}

	let {
		addressLine1 = $bindable(''),
		addressLine2 = $bindable(''),
		city = $bindable(''),
		stateName = $bindable(''),
		pincode = $bindable(''),
		latitude = $bindable(''),
		longitude = $bindable(''),
		geofenceRadiusM = $bindable(200),
		showAddressLine2 = false
	}: Props = $props();

	let pasteRaw = $state('');
	let helperMsg = $state<string | null>(null);
	let helperErr = $state<string | null>(null);
	let capturing = $state(false);

	function applyPastedCoords(val: string) {
		pasteRaw = val;
		helperErr = null;
		helperMsg = null;
		if (!val.trim()) return;
		const parsed = parseCoordinates(val);
		if (parsed) {
			latitude = String(parsed.latitude);
			longitude = String(parsed.longitude);
			helperMsg = t('location.parsedCoords', { lat: parsed.latitude, lng: parsed.longitude });
		} else {
			helperErr = t('location.parseHint');
		}
	}

	async function useMyLocation() {
		helperErr = null;
		helperMsg = null;
		capturing = true;
		try {
			const pos = await captureBrowserPosition();
			latitude = String(pos.latitude);
			longitude = String(pos.longitude);
			helperMsg = t('location.capturedLocation', {
				lat: pos.latitude,
				lng: pos.longitude,
				accuracy: pos.accuracy
			});
		} catch (e) {
			helperErr = e instanceof Error ? e.message : t('errors.generic');
		} finally {
			capturing = false;
		}
	}
</script>

<div class="space-y-3 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-4 text-sm">
	<div class="dls-eyebrow">{t('location.heading')}</div>

	<input bind:value={addressLine1} placeholder={t('location.address1Placeholder')} class="field-input bg-white" />
	{#if showAddressLine2}
		<input bind:value={addressLine2} placeholder={t('location.address2Placeholder')} class="field-input bg-white" />
	{/if}

	<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
		<input bind:value={city} placeholder={t('location.cityPlaceholder')} class="field-input bg-white" />
		<input bind:value={stateName} placeholder={t('location.statePlaceholder')} class="field-input bg-white" />
		<input bind:value={pincode} placeholder={t('location.pincodePlaceholder')} class="field-input bg-white font-mono" />
	</div>

	<div class="space-y-1.5">
		<div class="flex flex-wrap items-center justify-between gap-2">
			<span class="text-xs font-semibold text-[var(--dls-ink-secondary)]">{t('location.pasteLabel')}</span>
			<Button variant="secondary" size="sm" disabled={capturing} onclick={() => void useMyLocation()}>
				{capturing ? t('location.locating') : t('location.useCurrentLocation')}
			</Button>
		</div>
		<input
			value={pasteRaw}
			oninput={(e) => applyPastedCoords((e.currentTarget as HTMLInputElement).value)}
			placeholder={t('location.pastePlaceholder')}
			class="field-input bg-white font-mono text-xs"
		/>
	</div>

	<div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
		<div>
			<span class="block text-[11px] font-semibold text-[var(--dls-ink-secondary)] mb-1">{t('location.latitude')}</span>
			<input type="number" step="any" bind:value={latitude} placeholder="19.077444" class="field-input bg-white font-mono text-xs" />
		</div>
		<div>
			<span class="block text-[11px] font-semibold text-[var(--dls-ink-secondary)] mb-1">{t('location.longitude')}</span>
			<input type="number" step="any" bind:value={longitude} placeholder="72.848778" class="field-input bg-white font-mono text-xs" />
		</div>
		<div>
			<span class="block text-[11px] font-semibold text-[var(--dls-ink-secondary)] mb-1">{t('location.geofenceRadius')}</span>
			<input type="number" min="50" max="5000" bind:value={geofenceRadiusM} class="field-input bg-white font-mono text-xs" />
		</div>
	</div>

	{#if helperMsg}
		<div class="text-xs font-medium text-[var(--dls-ok)]">{helperMsg}</div>
	{/if}
	{#if helperErr}
		<div class="text-xs font-medium text-[var(--dls-danger)]">{helperErr}</div>
	{/if}
</div>
