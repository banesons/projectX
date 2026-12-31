<script lang="ts">
	import { onMount } from 'svelte';
	import { page } from '$app/stores';
	import { api } from '$lib/api/client';
	import type { PublicScanResponse, PublicUnit } from '$lib/api/types';
	import { Badge, Button, Card, Input, Select, Tabs } from '$lib/dls';
	import { trackEvent } from '$lib/firebase';
	import { t } from '$lib/i18n';

	let token = $derived($page.url.searchParams.get('token') ?? '');
	let scanInfo = $state<PublicScanResponse | null>(null);
	let loading = $state(true);
	let errorMsg = $state<string | null>(null);

	let activeTab = $state<'code' | 'request'>('request');

	// Tab 1: 6-digit pre-approved code redemption
	let codeInput = $state('');
	let gatePin = $state('');
	let codeApprovedName = $state<string | null>(null);
	let codeApprovedPass = $state<string | null>(null);

	// Tab 2: Strict 3-Step Verified Request Flow
	let step = $state<1 | 2 | 3>(1);

	// Step 1: Location + Mobile + OTP
	let visitorMobile = $state('');
	let otpInput = $state('');
	let otpSent = $state(false);
	let sendingOtp = $state(false);
	let verifyingOtp = $state(false);
	let visitorSessionToken = $state('');
	let isReturningVisitor = $state(false);
	let verifiedUnits = $state<PublicUnit[]>([]);

	// Step 2: Visitor Details (unlocked only after Step 1)
	let visitorName = $state('');
	let passType = $state<'delivery' | 'visitor' | 'cab' | 'contractor'>('visitor');
	let purpose = $state('');
	let vehicleNumber = $state('');
	let visitorPhotoPath = $state<string | null>(null);
	let visitorPhotoPreview = $state<string | null>(null);
	let photoUploading = $state(false);

	// Step 3: Unit Selection & Submission (unlocked only after Step 2)
	let selectedTower = $state('');
	let unitSearch = $state('');
	let selectedUnitId = $state('');
	let submitting = $state(false);

	// Live 60s Waiting / Polling State
	let waitingPassId = $state<string | null>(null);
	let pollToken = $state<string | null>(null);
	let liveStatus = $state<'pending' | 'approved' | 'rejected' | 'timed_out' | 'checked_in' | 'checked_out' | null>(null);
	let approvedPassCode = $state('');
	let remainingSeconds = $state(60);

	// Mandatory Gate GPS + Optional Geofence Auto-Checkout Watch
	let locationPermission = $state<'unknown' | 'checking' | 'granted' | 'denied' | 'unsupported'>('unknown');
	let locationNote = $state<string | null>(null);
	let geoLat = $state<number | null>(null);
	let geoLng = $state<number | null>(null);
	let geoAccuracy = $state<number | null>(null);
	let geoWatchId = $state<number | null>(null);
	let lastLocationSentAt = 0;
	let autoCheckoutDistanceM = $state<number | null>(null);

	const visitorTypes: Array<{ value: 'delivery' | 'visitor' | 'cab' | 'contractor'; label: string }> = [
		{ value: 'delivery', label: t('scan.typeDelivery') },
		{ value: 'visitor', label: t('scan.typeVisitor') },
		{ value: 'cab', label: t('scan.typeCab') },
		{ value: 'contractor', label: t('scan.typeService') }
	];

	let towers = $derived(
		Array.from(new Set(verifiedUnits.map((u) => u.block_tower))).sort()
	);

	let filteredUnits = $derived.by(() => {
		return verifiedUnits.filter((u) => {
			if (selectedTower && u.block_tower !== selectedTower) return false;
			if (unitSearch.trim()) {
				const q = unitSearch.trim().toLowerCase();
				return u.unit_code.toLowerCase().includes(q) || u.name.toLowerCase().includes(q);
			}
			return true;
		});
	});

	let locationReady = $derived(
		scanInfo ? (!scanInfo.geofence_required || (geoLat !== null && geoLng !== null)) : false
	);

	let pollInterval: ReturnType<typeof setInterval> | null = null;
	let countdownInterval: ReturnType<typeof setInterval> | null = null;

	function stopGeofenceWatch() {
		if (geoWatchId !== null && typeof navigator !== 'undefined' && 'geolocation' in navigator) {
			navigator.geolocation.clearWatch(geoWatchId);
			geoWatchId = null;
		}
	}

	async function sendLocationPing(coords: GeolocationCoordinates) {
		if (!waitingPassId || !pollToken) return;
		const nowMs = Date.now();
		if (nowMs - lastLocationSentAt < 15000) return;
		lastLocationSentAt = nowMs;
		try {
			const res = await api.publicReportLocation(waitingPassId, {
				poll_token: pollToken,
				latitude: coords.latitude,
				longitude: coords.longitude,
				accuracy_m: coords.accuracy
			});
			if (res.auto_checked_out || res.status === 'checked_out') {
				liveStatus = 'checked_out';
				autoCheckoutDistanceM = typeof res.distance_m === 'number' ? Math.round(res.distance_m) : null;
				stopGeofenceWatch();
				if (pollInterval) clearInterval(pollInterval);
				if (countdownInterval) clearInterval(countdownInterval);
			}
		} catch {
			// Ignore transient location ping errors
		}
	}

	function startGeofenceWatch() {
		if (geoWatchId !== null || typeof navigator === 'undefined' || !('geolocation' in navigator)) return;
		geoWatchId = navigator.geolocation.watchPosition(
			(pos) => {
				locationPermission = 'granted';
				geoLat = pos.coords.latitude;
				geoLng = pos.coords.longitude;
				geoAccuracy = pos.coords.accuracy;
				void sendLocationPing(pos.coords);
			},
			(err) => {
				if (err.code === err.PERMISSION_DENIED) {
					locationPermission = 'denied';
					stopGeofenceWatch();
				}
			},
			{ enableHighAccuracy: true, maximumAge: 10000, timeout: 15000 }
		);
	}

	function requestLocationAccess() {
		if (typeof navigator === 'undefined' || !('geolocation' in navigator)) {
			locationPermission = 'unsupported';
			locationNote = 'GPS geolocation is unsupported on this browser.';
			return;
		}
		locationPermission = 'checking';
		locationNote = 'Checking your GPS location at the gate...';
		navigator.geolocation.getCurrentPosition(
			(pos) => {
				locationPermission = 'granted';
				geoLat = pos.coords.latitude;
				geoLng = pos.coords.longitude;
				geoAccuracy = pos.coords.accuracy;
				locationNote = `Location ready (±${Math.round(pos.coords.accuracy)}m).`;
				if (waitingPassId && pollToken && (liveStatus === 'approved' || liveStatus === 'checked_in')) {
					void sendLocationPing(pos.coords);
					startGeofenceWatch();
				}
			},
			(err) => {
				locationPermission = err.code === err.PERMISSION_DENIED ? 'denied' : 'unknown';
				locationNote =
					err.code === err.PERMISSION_DENIED
						? 'Location access denied. Allow location in browser site settings to continue.'
						: 'Could not determine GPS location. Ensure GPS is enabled and retry.';
			},
			{ enableHighAccuracy: true, timeout: 10000, maximumAge: 5000 }
		);
	}

	onMount(() => {
		void (async () => {
			if (!token) {
				loading = false;
				errorMsg = 'Missing gate QR token. Please scan the Gate QR code again.';
				return;
			}
			try {
				scanInfo = await api.publicScanGate(token);
				trackEvent('gate_qr_scanned', {
					gate_mode: scanInfo.gate_mode,
					static_requires_pin: scanInfo.static_requires_pin
				});
				requestLocationAccess();
			} catch (e) {
				errorMsg = e instanceof Error ? e.message : 'Invalid or expired Gate QR code.';
			} finally {
				loading = false;
			}
		})();

		return () => {
			if (pollInterval) clearInterval(pollInterval);
			if (countdownInterval) clearInterval(countdownInterval);
			stopGeofenceWatch();
		};
	});

	async function handleRedeemCode(e: Event) {
		e.preventDefault();
		if (!token) return;
		errorMsg = null;
		submitting = true;
		try {
			const res = await api.publicRedeemCode({
				token,
				code: codeInput.trim(),
				gate_pin: gatePin.trim() || undefined
			});
			codeApprovedName = res.pass.visitor_name;
			codeApprovedPass = res.pass.pass_code;
			trackEvent('gate_code_redeemed', {
				channel: 'public_qr',
				entry_mode: res.pass.entry_mode ?? 'preapproved_code'
			});
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Could not verify 6-digit code';
		} finally {
			submitting = false;
		}
	}

	async function handleSendOtp(e: Event) {
		e.preventDefault();
		if (!token || !locationReady) return;
		errorMsg = null;
		sendingOtp = true;
		try {
			await api.publicRequestGateOTP({
				token,
				mobile: visitorMobile.trim(),
				latitude: geoLat,
				longitude: geoLng,
				accuracy_m: geoAccuracy
			});
			otpSent = true;
		} catch (e) {
			otpSent = false;
			errorMsg = e instanceof Error ? e.message : 'Could not send OTP. Ensure you are at the gate.';
		} finally {
			sendingOtp = false;
		}
	}

	async function handleVerifyOtp(e: Event) {
		e.preventDefault();
		if (!token || !locationReady) return;
		errorMsg = null;
		verifyingOtp = true;
		try {
			const res = await api.publicVerifyGateOTP({
				token,
				mobile: visitorMobile.trim(),
				otp: otpInput.trim(),
				latitude: geoLat,
				longitude: geoLng,
				accuracy_m: geoAccuracy
			});
			visitorSessionToken = res.visitor_session_token;
			visitorMobile = res.mobile;
			isReturningVisitor = res.is_returning_visitor;
			if (res.existing_name) {
				visitorName = res.existing_name;
			}
			verifiedUnits = res.units ?? [];
			step = 2;
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Invalid OTP or outside gate geofence.';
		} finally {
			verifyingOtp = false;
		}
	}

	function compressImageToJpeg(file: File, maxWidth = 480, quality = 0.72): Promise<Blob> {
		return new Promise((resolve, reject) => {
			const img = new Image();
			const objectUrl = URL.createObjectURL(file);
			img.onload = () => {
				URL.revokeObjectURL(objectUrl);
				const scale = img.width > maxWidth ? maxWidth / img.width : 1;
				const width = Math.max(1, Math.round(img.width * scale));
				const height = Math.max(1, Math.round(img.height * scale));
				const canvas = document.createElement('canvas');
				canvas.width = width;
				canvas.height = height;
				const ctx = canvas.getContext('2d');
				if (!ctx) {
					reject(new Error('Canvas context unavailable'));
					return;
				}
				ctx.drawImage(img, 0, 0, width, height);
				canvas.toBlob(
					(blob) => {
						if (!blob) {
							reject(new Error('Failed to compress photo'));
							return;
						}
						resolve(blob);
					},
					'image/jpeg',
					quality
				);
			};
			img.onerror = () => {
				URL.revokeObjectURL(objectUrl);
				reject(new Error('Invalid image file'));
			};
			img.src = objectUrl;
		});
	}

	async function handleSelfieSelected(e: Event) {
		const input = e.currentTarget as HTMLInputElement;
		const file = input.files?.[0];
		if (!file || !visitorSessionToken) return;
		errorMsg = null;
		photoUploading = true;
		try {
			const compressed = await compressImageToJpeg(file, 480, 0.72);
			if (visitorPhotoPreview) URL.revokeObjectURL(visitorPhotoPreview);
			visitorPhotoPreview = URL.createObjectURL(compressed);
			const res = await api.publicUploadVisitorPhoto(visitorSessionToken, compressed, 'selfie.jpg');
			visitorPhotoPath = res.photo_path;
		} catch (err) {
			visitorPhotoPath = null;
			if (visitorPhotoPreview) {
				URL.revokeObjectURL(visitorPhotoPreview);
				visitorPhotoPreview = null;
			}
			errorMsg = err instanceof Error ? err.message : 'Failed to upload selfie photo';
		} finally {
			photoUploading = false;
			input.value = '';
		}
	}

	function clearSelfie() {
		visitorPhotoPath = null;
		if (visitorPhotoPreview) {
			URL.revokeObjectURL(visitorPhotoPreview);
			visitorPhotoPreview = null;
		}
	}

	function handleStep2Next(e: Event) {
		e.preventDefault();
		errorMsg = null;
		if (!visitorName.trim()) {
			errorMsg = 'Please enter your full name to continue.';
			return;
		}
		step = 3;
	}

	async function handleSubmitRequest(e: Event) {
		e.preventDefault();
		if (!token || !visitorSessionToken || !selectedUnitId) return;
		errorMsg = null;
		submitting = true;
		try {
			const res = await api.publicSubmitGateRequest({
				token,
				visitor_session_token: visitorSessionToken,
				gate_pin: gatePin.trim() || undefined,
				unit_id: selectedUnitId,
				visitor_name: visitorName.trim(),
				visitor_mobile: visitorMobile.trim(),
				pass_type: passType,
				purpose: purpose.trim() || null,
				vehicle_number: vehicleNumber.trim() || null,
				visitor_photo_path: visitorPhotoPath,
				latitude: geoLat,
				longitude: geoLng,
				accuracy_m: geoAccuracy
			});
			waitingPassId = res.pass_id;
			pollToken = res.poll_token;
			liveStatus = 'pending';
			remainingSeconds = 60;
			trackEvent('gate_request_submitted', {
				pass_type: passType,
				gate_mode: scanInfo?.gate_mode ?? 'unknown'
			});
			startPolling();
		} catch (e) {
			errorMsg = e instanceof Error ? e.message : 'Failed to submit entry request';
		} finally {
			submitting = false;
		}
	}

	function startPolling() {
		if (pollInterval) clearInterval(pollInterval);
		if (countdownInterval) clearInterval(countdownInterval);

		countdownInterval = setInterval(() => {
			if (remainingSeconds > 0 && liveStatus === 'pending') {
				remainingSeconds -= 1;
			}
		}, 1000);

		pollInterval = setInterval(() => {
			void checkStatus();
		}, 2000);
	}

	async function checkStatus() {
		if (!waitingPassId || !pollToken) return;
		try {
			const res = await api.publicPollGateRequest(waitingPassId, pollToken);
			liveStatus = res.status as typeof liveStatus;
			if (res.pass_code) {
				approvedPassCode = res.pass_code;
			}
			if (res.status === 'approved' || res.status === 'checked_in') {
				if (countdownInterval) clearInterval(countdownInterval);
				if (locationPermission === 'granted') {
					startGeofenceWatch();
				}
			}
			if (res.status === 'rejected' || res.status === 'checked_out') {
				if (pollInterval) clearInterval(pollInterval);
				if (countdownInterval) clearInterval(countdownInterval);
				stopGeofenceWatch();
			}
		} catch {
			// Ignore transient polling hiccups
		}
	}
</script>

<div class="flex min-h-screen items-center justify-center bg-[var(--dls-bg-subtle)] px-4 py-8">
	<Card padding="spacious" class="motion-dialog w-full max-w-md space-y-6">
		{#if loading}
			<p class="dls-body-sm py-12 text-center text-[var(--dls-ink-muted)]">{t('scan.verifyingQr')}</p>
		{:else if !scanInfo}
			<div class="motion-reveal rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-5 text-center space-y-2">
				<h1 class="dls-h3 text-[var(--dls-danger)]">{t('scan.qrUnavailableTitle')}</h1>
				<p class="text-[12px] text-[var(--dls-danger)]">{errorMsg}</p>
			</div>
		{:else if codeApprovedPass}
			<div class="motion-reveal rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] p-6 text-center space-y-3">
				<div class="mx-auto flex h-12 w-12 items-center justify-center rounded-none bg-[var(--dls-ok)] text-xl font-bold text-white">
					✓
				</div>
				<h1 class="dls-h2 text-[var(--dls-ok)]">{t('scan.approvedTitle')}</h1>
				<p class="text-[14px] font-semibold text-[var(--dls-ink-primary)]">{codeApprovedName}</p>
				<p class="font-mono text-2xl font-bold tracking-[0.24em] text-[var(--dls-ink-primary)] tabular-nums">
					{codeApprovedPass}
				</p>
				<p class="text-[12px] text-[var(--dls-ink-secondary)]">
					{scanInfo.tenant_name} — {scanInfo.gate_name}
				</p>
			</div>
		{:else if waitingPassId}
			{#if liveStatus === 'checked_out'}
				<div class="motion-reveal rounded-none border border-[var(--dls-border-strong)] bg-[var(--dls-bg-subtle)] p-6 text-center space-y-3">
					<div class="mx-auto flex h-12 w-12 items-center justify-center rounded-none bg-[var(--dls-ink-primary)] text-xl font-bold text-white">
						✓
					</div>
					<h2 class="dls-h2 text-[var(--dls-ink-primary)]">{t('scan.autoCheckedOutTitle')}</h2>
					<p class="dls-body-sm text-[var(--dls-ink-secondary)]">
						{t('scan.autoCheckedOutSubtitle', { radius: scanInfo.geofence_radius_m })}
						{#if autoCheckoutDistanceM} ({autoCheckoutDistanceM}m){/if}
					</p>
				</div>
			{:else if liveStatus === 'approved' || liveStatus === 'checked_in'}
				<div class="motion-reveal rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] p-6 text-center space-y-3">
					{#if locationPermission === 'granted'}
						<p class="text-[11px] font-medium text-[var(--dls-ok)]">{t('scan.geofenceAutoWatchOn')}</p>
					{/if}
					<div class="mx-auto flex h-12 w-12 items-center justify-center rounded-none bg-[var(--dls-ok)] text-xl font-bold text-white">
						✓
					</div>
					<h1 class="dls-h2 text-[var(--dls-ok)]">{t('scan.approvedTitle')}</h1>
					<p class="text-[14px] font-semibold text-[var(--dls-ink-primary)]">{visitorName}</p>
					{#if approvedPassCode}
						<p class="font-mono text-xl font-bold tracking-[0.2em] text-[var(--dls-ink-primary)] tabular-nums">
							{approvedPassCode}
						</p>
					{/if}
					<Button href={`/pass/${waitingPassId}`} variant="primary" size="sm">
						{t('scan.openPassBadge')}
					</Button>
				</div>
			{:else if liveStatus === 'rejected'}
				<div class="motion-reveal rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-6 text-center space-y-3">
					<div class="mx-auto flex h-12 w-12 items-center justify-center rounded-none bg-[var(--dls-danger)] text-xl font-bold text-white">
						✕
					</div>
					<h1 class="dls-h2 text-[var(--dls-danger)]">{t('scan.rejectedTitle')}</h1>
					<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{t('scan.rejectedSubtitle')}</p>
				</div>
			{:else if liveStatus === 'timed_out'}
				<div class="motion-reveal rounded-none border border-[#f7d9a8] bg-[var(--dls-warn-soft)] p-6 text-center space-y-3">
					<div class="mx-auto flex h-12 w-12 items-center justify-center rounded-none bg-[var(--dls-warn)] text-xl font-bold text-white">
						!
					</div>
					<h1 class="dls-h2 text-[var(--dls-warn)]">{t('scan.timedOutTitle')}</h1>
					<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{t('scan.timedOutSubtitle')}</p>
					<Button variant="secondary" size="sm" onclick={() => void checkStatus()}>
						{t('scan.checkAgain')}
					</Button>
				</div>
			{:else}
				<div class="motion-reveal rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] p-6 text-center space-y-4">
					<div class="relative mx-auto flex h-20 w-20 items-center justify-center">
						<svg class="h-20 w-20 -rotate-90" viewBox="0 0 36 36">
							<circle cx="18" cy="18" r="15" fill="none" stroke="#E6E6E9" stroke-width="3" />
							<circle
								class="ring-progress"
								cx="18"
								cy="18"
								r="15"
								fill="none"
								stroke="#E85D2A"
								stroke-width="3"
								stroke-linecap="round"
								stroke-dasharray="94.2"
								stroke-dashoffset={94.2 - (94.2 * remainingSeconds) / 60}
							/>
						</svg>
						<span class="absolute font-mono text-xl font-bold text-[var(--dls-ink-primary)] tabular-nums">
							{t('scan.secondsLeft', { sec: remainingSeconds })}
						</span>
					</div>
					<h1 class="dls-h2 text-[var(--dls-ink-primary)]">{t('scan.waitingTitle')}</h1>
					<p class="dls-body-sm text-[var(--dls-ink-secondary)]">{t('scan.waitingSubtitle')}</p>
				</div>
			{/if}
		{:else}
			<div class="space-y-1.5 border-b border-[var(--dls-border)] pb-5 text-center">
				<p class="dls-eyebrow text-[var(--dls-accent)]">{scanInfo.tenant_name}</p>
				<h1 class="dls-h1 text-[var(--dls-ink-primary)]">{scanInfo.site_name}</h1>
				<p class="dls-body-sm text-[var(--dls-ink-secondary)]">
					{scanInfo.gate_name} — {t('scan.subtitleSuffix')}
				</p>
			</div>

			{#if errorMsg}
				<div class="motion-banner rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-3 text-[12px] font-medium text-[var(--dls-danger)]">
					{errorMsg}
				</div>
			{/if}

			<Tabs
				items={[
					{ id: 'code', label: t('scan.tabCode') },
					{ id: 'request', label: t('scan.tabRequest') }
				]}
				active={activeTab}
				onchange={(id) => {
					activeTab = id === 'code' ? 'code' : 'request';
					errorMsg = null;
				}}
			/>

			{#if activeTab === 'code'}
				<form onsubmit={handleRedeemCode} class="space-y-4">
					{#if scanInfo.static_requires_pin}
						<Input
							label={t('scan.gatePinLabel')}
							maxlength={4}
							inputmode="numeric"
							bind:value={gatePin}
							placeholder="4829"
							mono
							required
						/>
					{/if}
					<Input
						label={t('scan.codeLabel')}
						maxlength={6}
						inputmode="numeric"
						autocomplete="one-time-code"
						bind:value={codeInput}
						placeholder="123456"
						mono
						required
						class="text-center text-2xl font-bold tracking-[0.3em]"
					/>
					<Button type="submit" variant="primary" size="lg" class="w-full" disabled={submitting}>
						{submitting ? t('scan.verifyingOtp') : t('scan.redeemCodeAction')}
					</Button>
				</form>
			{:else}
				<div class="grid grid-cols-3 gap-1.5 text-center text-[11px] font-semibold">
					<div class="rounded-none border py-1.5 {step === 1 ? 'border-[var(--dls-ink-primary)] bg-[var(--dls-ink-primary)] text-white' : 'border-[#b6e2d3] bg-[var(--dls-ok-soft)] text-[var(--dls-ok)]'}">
						{t('scan.step1Chip')}
					</div>
					<div class="rounded-none border py-1.5 {step === 2 ? 'border-[var(--dls-ink-primary)] bg-[var(--dls-ink-primary)] text-white' : step > 2 ? 'border-[#b6e2d3] bg-[var(--dls-ok-soft)] text-[var(--dls-ok)]' : 'border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] text-[var(--dls-ink-muted)]'}">
						{t('scan.step2Chip')}
					</div>
					<div class="rounded-none border py-1.5 {step === 3 ? 'border-[var(--dls-ink-primary)] bg-[var(--dls-ink-primary)] text-white' : 'border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] text-[var(--dls-ink-muted)]'}">
						{t('scan.step3Chip')}
					</div>
				</div>

				{#if step === 1}
					<div class="space-y-4">
						{#if scanInfo.geofence_required}
							{#if locationPermission === 'granted' && geoLat !== null}
								<div class="flex items-center justify-between gap-2 rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] px-3.5 py-2.5 text-[12px]">
									<div class="text-[var(--dls-ok)]">
										<p class="font-semibold">{t('scan.locationReadyTitle')}</p>
										<p>
											{t('scan.locationReadyDetail', {
												accuracy: Math.round(geoAccuracy ?? 0),
												radius: scanInfo.geofence_radius_m
											})}
										</p>
									</div>
									<Button variant="secondary" size="sm" onclick={requestLocationAccess}>
										{t('common.refresh')}
									</Button>
								</div>
							{:else if locationPermission === 'checking'}
								<div class="rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-3.5 py-2.5 text-[12px] font-medium text-[var(--dls-ink-secondary)]">
									{t('scan.locationChecking')}
								</div>
							{:else}
								<div class="space-y-2.5 rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-3.5 text-[12px]">
									<p class="font-semibold text-[var(--dls-danger)]">{t('scan.locationRequiredTitle')}</p>
									<p class="text-[var(--dls-ink-secondary)]">
										{locationNote ?? t('scan.locationRequiredFallback', { radius: scanInfo.geofence_radius_m })}
									</p>
									<Button variant="danger" size="sm" class="w-full" onclick={requestLocationAccess}>
										{t('scan.locationAllowBtn')}
									</Button>
								</div>
							{/if}
						{/if}

						{#if !otpSent}
							<form onsubmit={handleSendOtp} class="space-y-3">
								<Input
									label={t('scan.mobileLabel')}
									type="tel"
									bind:value={visitorMobile}
									placeholder={t('scan.mobilePlaceholder')}
									required
								/>
								<Button
									type="submit"
									variant="primary"
									size="lg"
									class="w-full"
									disabled={sendingOtp || !visitorMobile.trim() || !locationReady}
								>
									{sendingOtp ? t('scan.sendingOtp') : t('scan.sendOtpAction')}
								</Button>
							</form>
						{:else}
							<form onsubmit={handleVerifyOtp} class="space-y-3">
								<div class="flex items-center justify-between gap-2 rounded-none border border-[var(--dls-border)] bg-[var(--dls-bg-subtle)] px-3 py-2 text-[12px]">
									<span>
										{t('scan.otpSentTo')} <strong class="font-mono">{visitorMobile}</strong>
									</span>
									<button
										type="button"
										onclick={() => {
											otpSent = false;
											otpInput = '';
											errorMsg = null;
										}}
										class="font-semibold text-[var(--dls-accent)] underline"
									>
										{t('scan.changeNumber')}
									</button>
								</div>
								<Input
									label={t('scan.otpLabel')}
									helper={t('scan.otpHint')}
									maxlength={6}
									inputmode="numeric"
									autocomplete="one-time-code"
									bind:value={otpInput}
									placeholder="121212"
									mono
									required
									class="text-center text-2xl font-bold tracking-[0.3em]"
								/>
								<Button
									type="submit"
									variant="primary"
									size="lg"
									class="w-full"
									disabled={verifyingOtp || otpInput.trim().length < 6 || !locationReady}
								>
									{verifyingOtp ? t('scan.verifyingOtp') : t('scan.verifyContinueAction')}
								</Button>
							</form>
						{/if}
					</div>
				{:else if step === 2}
					<form onsubmit={handleStep2Next} class="space-y-4">
						<div class="space-y-1.5">
							<div class="flex items-center justify-between">
								<span class="text-[12px] font-semibold text-[var(--dls-ink-primary)]">{t('scan.fullNameLabel')}</span>
								{#if isReturningVisitor && visitorName}
									<Badge tone="ok">{t('scan.returningBadge')}</Badge>
								{/if}
							</div>
							<Input
								bind:value={visitorName}
								placeholder={t('scan.fullNamePlaceholder')}
								required
							/>
						</div>

						<div class="space-y-1.5">
							<span class="block text-[12px] font-semibold text-[var(--dls-ink-primary)]">
								{t('scan.visitorTypeLabel')}
							</span>
							<div class="grid grid-cols-4 gap-2">
								{#each visitorTypes as vt}
									<Button
										variant={passType === vt.value ? 'primary' : 'secondary'}
										size="sm"
										onclick={() => (passType = vt.value)}
									>
										{vt.label}
									</Button>
								{/each}
							</div>
						</div>

						<Input placeholder={t('scan.purposeOptionalLabel')} bind:value={purpose} />
						<Input placeholder={t('scan.vehicleOptionalLabel')} bind:value={vehicleNumber} mono />

						<Card padding="default" surface="subtle" class="space-y-2.5">
							<div class="flex items-center justify-between gap-2">
								<div>
									<p class="text-[12px] font-semibold text-[var(--dls-ink-primary)]">{t('scan.photoHeading')}</p>
									<p class="text-[11px] text-[var(--dls-ink-muted)]">{t('scan.photoSubheading')}</p>
								</div>
								{#if visitorPhotoPreview}
									<Button variant="ghost" size="sm" onclick={clearSelfie}>{t('scan.removePhoto')}</Button>
								{/if}
							</div>
							{#if visitorPhotoPreview}
								<div class="flex items-center gap-3">
									<img
										src={visitorPhotoPreview}
										alt={t('scan.photoHeading')}
										class="h-14 w-14 rounded-none border border-[var(--dls-border)] object-cover"
									/>
									<span class="text-[12px] font-semibold text-[var(--dls-ok)]">
										{photoUploading ? t('scan.uploadingPhoto') : t('scan.photoAttached')}
									</span>
								</div>
							{:else}
								<label class="btn-tactile flex w-full cursor-pointer items-center justify-center rounded-none border border-dashed border-[var(--dls-border-strong)] bg-white py-2.5 text-[12px] font-semibold text-[var(--dls-ink-primary)] hover:bg-[var(--dls-bg-subtle)]">
									<span>{photoUploading ? t('scan.uploadingPhoto') : t('scan.takeSelfieAction')}</span>
									<input
										type="file"
										accept="image/*"
										capture="user"
										onchange={(ev) => void handleSelfieSelected(ev)}
										disabled={photoUploading}
										class="hidden"
									/>
								</label>
							{/if}
						</Card>

						<div class="flex gap-2 pt-1">
							<Button variant="secondary" onclick={() => (step = 1)}>{t('common.back')}</Button>
							<Button type="submit" variant="primary" class="flex-1" disabled={!visitorName.trim()}>
								{t('scan.continueSelectFlat')}
							</Button>
						</div>
					</form>
				{:else}
					<form onsubmit={handleSubmitRequest} class="space-y-4">
						{#if scanInfo.static_requires_pin}
							<Input
								label={t('scan.gatePinLabel')}
								maxlength={4}
								inputmode="numeric"
								bind:value={gatePin}
								placeholder="4829"
								mono
								required
							/>
						{/if}

						<div class="grid grid-cols-2 gap-2.5">
							<Select bind:value={selectedTower} options={[{ value: '', label: t('scan.allTowers') }, ...towers.map((tw) => ({ value: tw, label: t('units.towerOption', { tower: tw }) }))]} />
							<Input bind:value={unitSearch} placeholder={t('scan.searchTowerFlat')} />
						</div>

						<Select label={t('scan.selectFlatPlaceholder')} bind:value={selectedUnitId} required searchable options={[{ value: '', label: t('scan.selectFlatPlaceholder') }, ...filteredUnits.map((u) => ({ value: u.unit_id, label: `${u.unit_code} — ${u.name}` }))]} />

						<div class="flex gap-2 pt-1">
							<Button variant="secondary" onclick={() => (step = 2)}>{t('common.back')}</Button>
							<Button type="submit" variant="accent" size="lg" class="flex-1" disabled={submitting || !selectedUnitId}>
								{submitting ? t('scan.submittingRequest') : t('scan.requestEntryAction')}
							</Button>
						</div>
					</form>
				{/if}
			{/if}
		{/if}
	</Card>
</div>
