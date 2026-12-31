/**
 * Formats integer paise to INR string without floating-point arithmetic.
 * Examples: 34000 -> "₹340.00", -42050 -> "-₹420.50"
 */
export function formatPaise(paise: number): string {
	const safe = Math.trunc(paise || 0);
	const sign = safe < 0 ? '-' : '';
	const abs = Math.abs(safe);
	const rupees = Math.trunc(abs / 100);
	const rem = abs % 100;
	const remStr = rem < 10 ? `0${rem}` : `${rem}`;
	return `${sign}₹${rupees.toLocaleString('en-IN')}.${remStr}`;
}

/**
 * Parses a decimal Rupee string (e.g. "340.50") into exact integer paise without floats.
 */
export function parseRupeesToPaise(raw: string): number {
	const trimmed = raw.trim();
	if (!trimmed) return 0;
	if (!/^\d+(\.\d{1,2})?$/.test(trimmed)) {
		throw new Error('Enter a valid non-negative amount with up to 2 decimal places');
	}
	const [whole, frac = ''] = trimmed.split('.');
	const paddedFrac = (frac + '00').slice(0, 2);
	return Number.parseInt(whole, 10) * 100 + Number.parseInt(paddedFrac, 10);
}

export function formatPaisePlain(paise: number): string {
	const safe = Math.trunc(paise || 0);
	const abs = Math.abs(safe);
	const rupees = Math.trunc(abs / 100);
	const rem = abs % 100;
	return `${safe < 0 ? '-' : ''}${rupees}.${rem < 10 ? `0${rem}` : rem}`;
}
