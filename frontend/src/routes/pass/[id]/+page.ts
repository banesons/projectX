import { resolveApiBaseUrl } from '$lib/api/client';
import { error } from '@sveltejs/kit';
import QRCode from 'qrcode';
import type { PublicPass } from '$lib/api/types';
import type { PageLoad } from './$types';

export const load: PageLoad = async ({ params, fetch, url }) => {
	const base = resolveApiBaseUrl();
	const res = await fetch(`${base}/api/v1/public/passes/${encodeURIComponent(params.id)}`);
	if (!res.ok) {
		throw error(res.status === 404 ? 404 : 502, 'Visitor pass not found');
	}
	const pass = (await res.json()) as PublicPass;
	const qrDataUrl = await QRCode.toDataURL(pass.pass_code, { width: 220, margin: 1 });

	return {
		pass,
		qrDataUrl,
		shareUrl: url.href
	};
};
