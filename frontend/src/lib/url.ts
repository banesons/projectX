import { browser } from '$app/environment';
import { env } from '$env/dynamic/public';

/**
 * Resolves the public origin used in scannable Gate QR codes and shareable URLs.
 * Prefers `PUBLIC_APP_URL` when configured, falling back to `window.location.origin`
 * so LAN IPs and temporary tunnel URLs (e.g. trycloudflare.com) are preserved automatically.
 */
export function resolveAppOrigin(): string {
	const configured = env.PUBLIC_APP_URL?.trim();
	if (configured) {
		return configured.replace(/\/+$/, '');
	}
	if (browser) {
		return window.location.origin;
	}
	return '';
}

/**
 * Builds a full clickable `/gate/scan?token=...` URL suitable for phone camera QRs.
 */
export function buildGateScanUrl(token?: string | null, fallbackPath?: string | null): string {
	const origin = resolveAppOrigin();
	if (token && token.trim() !== '') {
		const path = `/gate/scan?token=${encodeURIComponent(token.trim())}`;
		return origin ? `${origin}${path}` : path;
	}
	if (fallbackPath && fallbackPath.trim() !== '') {
		const raw = fallbackPath.trim();
		if (raw.startsWith('http://') || raw.startsWith('https://')) {
			return raw;
		}
		const normalized = raw.startsWith('/') ? raw : `/${raw}`;
		return origin ? `${origin}${normalized}` : normalized;
	}
	return '';
}
