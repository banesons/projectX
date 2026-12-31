<script lang="ts">
	import { Button, Input, Tabs } from '$lib/dls';
	import { t } from '$lib/i18n';
	import { supabase } from '$lib/supabase';

	let mode = $state<'login' | 'signup' | 'otp'>('login');
	let email = $state('');
	let password = $state('');
	let fullName = $state('');
	let busy = $state(false);
	let message = $state<string | null>(null);
	let error = $state<string | null>(null);

	async function handleSubmit(e: Event) {
		e.preventDefault();
		busy = true;
		message = null;
		error = null;

		try {
			if (mode === 'login') {
				const { error: err } = await supabase.auth.signInWithPassword({ email, password });
				if (err) throw err;
			} else if (mode === 'signup') {
				const { error: err } = await supabase.auth.signUp({
					email,
					password,
					options: { data: { full_name: fullName.trim() || undefined } }
				});
				if (err) throw err;
				message = t('auth.signupSuccess');
			} else {
				const { error: err } = await supabase.auth.signInWithOtp({ email });
				if (err) throw err;
				message = t('auth.magicLinkSuccess');
			}
		} catch (err) {
			error = err instanceof Error ? err.message : t('auth.authFailed');
		} finally {
			busy = false;
		}
	}
</script>

<div class="min-h-screen bg-[var(--dls-bg-canvas)] dls-bg-grid-nodes dls-hero-wash flex flex-col overflow-x-clip">
	<!-- Minimal Top Bar aligned to .dls-container -->
	<header class="h-20 border-b border-[var(--dls-border)] bg-[var(--dls-bg-canvas)]/85">
		<div class="dls-container h-full flex items-center justify-between gap-4">
			<div class="flex items-center gap-3 min-w-0">
				<div class="h-9 w-9 shrink-0 rounded-none bg-[var(--dls-action-bg)] flex items-center justify-center font-mono text-xs font-bold text-white">
					{t('common.monogram')}
				</div>
				<span class="text-base font-bold tracking-tight text-[var(--dls-ink-primary)] whitespace-nowrap">
					{t('common.appName')}
				</span>
			</div>
			<span class="font-mono text-[11px] font-medium tracking-[0.12em] uppercase text-[var(--dls-ink-muted)] whitespace-nowrap">
				{t('auth.topBadge')}
			</span>
		</div>
	</header>

	<!-- Monumental Hero Stage -->
	<section class="dls-container pt-14 pb-12 sm:pt-20 sm:pb-16 lg:pt-24 lg:pb-16 dls-stagger">
		<div class="dls-eyebrow flex items-center gap-2 text-[var(--dls-accent)] mb-6">
			<span class="inline-block h-1.5 w-1.5 shrink-0 bg-[var(--dls-accent)]" aria-hidden="true"></span>
			<span>{t('auth.eyebrow')}</span>
		</div>
		<h1 class="dls-monumental">
			{t('auth.heroLead')}<br />
			<span class="dls-muted-inline">{t('auth.heroMuted')}</span>
		</h1>
	</section>

	<!-- Asymmetric Architectural Grid Below -->
	<main class="flex-1 border-t border-[var(--dls-border)] bg-[var(--dls-bg-canvas)]/70">
		<div class="dls-container grid grid-cols-1 lg:grid-cols-12 min-w-0">
			<!-- Left Column: Product statement & hairline-divided capability rows -->
			<div class="lg:col-span-6 py-12 lg:py-14 lg:pr-14 flex flex-col justify-between gap-12 border-b lg:border-b-0 lg:border-r border-[var(--dls-border)] min-w-0">
				<div class="space-y-10">
					<p class="dls-body-lg max-w-lg">
						{t('auth.heroSubtitle')}
					</p>

					<div class="border-t border-[var(--dls-border)] divide-y divide-[var(--dls-border)]">
						<div class="py-6 flex items-baseline gap-6">
							<span class="font-mono text-xs font-semibold text-[var(--dls-accent)] tabular-nums shrink-0">
								{t('auth.featureGateIndex')}
							</span>
							<div class="space-y-1 min-w-0">
								<div class="text-base font-bold tracking-tight text-[var(--dls-ink-primary)]">
									{t('auth.featureGateTitle')}
								</div>
								<p class="dls-body-sm">{t('auth.featureGateDesc')}</p>
							</div>
						</div>

						<div class="py-6 flex items-baseline gap-6">
							<span class="font-mono text-xs font-semibold text-[var(--dls-accent)] tabular-nums shrink-0">
								{t('auth.featurePosIndex')}
							</span>
							<div class="space-y-1 min-w-0">
								<div class="text-base font-bold tracking-tight text-[var(--dls-ink-primary)]">
									{t('auth.featurePosTitle')}
								</div>
								<p class="dls-body-sm">{t('auth.featurePosDesc')}</p>
							</div>
						</div>
					</div>
				</div>

				<div class="font-mono text-xs text-[var(--dls-ink-muted)] tracking-wide">
					{t('auth.footerNote')}
				</div>
			</div>

			<!-- Right Column: Open, borderless wide sign-in form -->
			<div class="lg:col-span-6 py-12 lg:py-14 lg:pl-14 bg-[var(--dls-bg-canvas)] min-w-0">
				<div class="dls-enter w-full max-w-[480px] space-y-7">
					<div class="space-y-2">
						<h2 class="dls-h2">
							{mode === 'login' ? t('auth.signInTitle') : mode === 'signup' ? t('auth.signUpTitle') : t('auth.magicLinkTitle')}
						</h2>
						<p class="dls-body-sm">
							{mode === 'login'
								? t('auth.signInSubtitle')
								: mode === 'signup'
									? t('auth.signUpSubtitle')
									: t('auth.magicLinkSubtitle')}
						</p>
					</div>

					<Tabs
						variant="underline"
						bind:active={mode}
						onchange={() => {
							error = null;
							message = null;
						}}
						items={[
							{ id: 'login', label: t('auth.tabPassword') },
							{ id: 'signup', label: t('auth.tabSignUp') },
							{ id: 'otp', label: t('auth.tabMagicLink') }
						]}
					/>

					{#if error}
						<div class="motion-banner rounded-none border border-[#f3b8c2] bg-[var(--dls-danger-soft)] p-4 text-sm text-[#8f1329]">
							{error}
						</div>
					{/if}
					{#if message}
						<div class="motion-banner rounded-none border border-[#b6e2d3] bg-[var(--dls-ok-soft)] p-4 text-sm text-[#0a5c43]">
							{message}
						</div>
					{/if}

					<form onsubmit={handleSubmit} class="space-y-5">
						{#if mode === 'signup'}
							<Input
								size="lg"
								label={t('auth.fullNameLabel')}
								bind:value={fullName}
								placeholder={t('auth.fullNamePlaceholder')}
							/>
						{/if}

						<Input
							size="lg"
							label={t('auth.emailLabel')}
							type="email"
							required
							bind:value={email}
							placeholder={t('auth.emailPlaceholder')}
						/>

						{#if mode !== 'otp'}
							<Input
								size="lg"
								label={t('auth.passwordLabel')}
								type="password"
								required
								minlength={6}
								bind:value={password}
								placeholder={t('auth.passwordPlaceholder')}
							/>
						{/if}

						<div class="pt-1">
							<Button type="submit" variant="primary" size="lg" disabled={busy} class="w-full btn-arrow-trigger gap-2">
								<span>
									{busy
										? t('auth.signingIn')
										: mode === 'login'
											? t('auth.signInAction')
											: mode === 'signup'
												? t('auth.createAccountAction')
												: t('auth.sendMagicLinkAction')}
								</span>
								{#if !busy}
									<span class="btn-arrow-icon" aria-hidden="true">→</span>
								{/if}
							</Button>
						</div>
					</form>
				</div>
			</div>
		</div>
	</main>
</div>
