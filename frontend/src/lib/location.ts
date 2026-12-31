import type { Tenant } from './api/types';

export interface ParsedCoordinates {
	latitude: number;
	longitude: number;
}

function round6(n: number): number {
	return Math.round(n * 1_000_000) / 1_000_000;
}

function isValidLatLng(lat: number, lng: number): boolean {
	return (
		Number.isFinite(lat) &&
		Number.isFinite(lng) &&
		lat >= -90 &&
		lat <= 90 &&
		lng >= -180 &&
		lng <= 180
	);
}

function dmsMatchToSignedDecimal(match: RegExpMatchArray): number | null {
	const deg = Number(match[1]);
	const min = Number(match[2]);
	const sec = match[3] ? Number(match[3]) : 0;
	const hemi = match[4].toUpperCase();
	if (!Number.isFinite(deg) || !Number.isFinite(min) || !Number.isFinite(sec)) return null;
	if (min >= 60 || sec >= 60) return null;
	const absVal = deg + min / 60 + sec / 3600;
	return hemi === 'S' || hemi === 'W' ? -absVal : absVal;
}

/**
 * Parses decimal coordinates ("19.077444, 72.848778") or Google Maps DMS strings
 * (`19°04'38.8"N 72°50'55.6"E`) into `{ latitude, longitude }`.
 */
export function parseCoordinates(input: string): ParsedCoordinates | null {
	const raw = input.trim();
	if (!raw) return null;

	// Decimal pair (with optional N/S/E/W suffixes)
	const decMatch = raw.match(
		/^\s*([+-]?\d+(?:\.\d+)?)\s*°?\s*([NSns])?\s*[,\s;]+\s*([+-]?\d+(?:\.\d+)?)\s*°?\s*([EWew])?\s*$/
	);
	if (decMatch) {
		let lat = Number(decMatch[1]);
		let lng = Number(decMatch[3]);
		const ns = decMatch[2]?.toUpperCase();
		const ew = decMatch[4]?.toUpperCase();
		if (ns === 'S') lat = -Math.abs(lat);
		if (ns === 'N') lat = Math.abs(lat);
		if (ew === 'W') lng = -Math.abs(lng);
		if (ew === 'E') lng = Math.abs(lng);
		if (isValidLatLng(lat, lng)) {
			return { latitude: round6(lat), longitude: round6(lng) };
		}
		return null;
	}

	// Google Maps DMS / DMM: 19°04'38.8"N 72°50'55.6"E
	const normalized = raw.replace(/[′’`]/g, "'").replace(/[″”]/g, '"');
	const dmsPattern =
		/(\d{1,3})\s*°\s*(\d{1,2}(?:\.\d+)?)\s*(?:'\s*(\d{1,2}(?:\.\d+)?)\s*"?\s*)?([NSEWnsew])/g;
	const parts = Array.from(normalized.matchAll(dmsPattern));
	if (parts.length !== 2) return null;

	const first = dmsMatchToSignedDecimal(parts[0]);
	const second = dmsMatchToSignedDecimal(parts[1]);
	if (first === null || second === null) return null;

	const firstHem = parts[0][4].toUpperCase();
	const secondHem = parts[1][4].toUpperCase();
	let lat: number;
	let lng: number;
	if ((firstHem === 'N' || firstHem === 'S') && (secondHem === 'E' || secondHem === 'W')) {
		lat = first;
		lng = second;
	} else if ((firstHem === 'E' || firstHem === 'W') && (secondHem === 'N' || secondHem === 'S')) {
		lat = second;
		lng = first;
	} else {
		return null;
	}

	if (!isValidLatLng(lat, lng)) return null;
	return { latitude: round6(lat), longitude: round6(lng) };
}

/**
 * Formats a tenant's structured address lines into a single line suitable for Gate Sites and POS Outlets.
 */
export function formatTenantAddress(
	t?: Pick<Tenant, 'address_line1' | 'address_line2' | 'city' | 'state' | 'pincode'> | null
): string {
	if (!t) return '';
	return [t.address_line1, t.address_line2, t.city, t.state, t.pincode]
		.map((part) => (part ?? '').trim())
		.filter(Boolean)
		.join(', ');
}

/**
 * Requests current high-accuracy browser GPS coordinates as a Promise.
 */
export function captureBrowserPosition(): Promise<ParsedCoordinates & { accuracy: number }> {
	return new Promise((resolve, reject) => {
		if (typeof navigator === 'undefined' || !navigator.geolocation) {
			reject(new Error('Browser geolocation is not supported on this device.'));
			return;
		}
		navigator.geolocation.getCurrentPosition(
			(pos) => {
				resolve({
					latitude: round6(pos.coords.latitude),
					longitude: round6(pos.coords.longitude),
					accuracy: Math.round(pos.coords.accuracy)
				});
			},
			(err) => {
				reject(new Error(`Could not capture location: ${err.message}`));
			},
			{ enableHighAccuracy: true, timeout: 10000 }
		);
	});
}
