import assert from 'node:assert/strict';
import test from 'node:test';
import { formatTenantAddress, parseCoordinates } from './location.ts';

test('parseCoordinates handles decimal pairs', () => {
	assert.deepEqual(parseCoordinates('19.077444, 72.848778'), {
		latitude: 19.077444,
		longitude: 72.848778
	});
	assert.deepEqual(parseCoordinates('-33.8688 151.2093'), {
		latitude: -33.8688,
		longitude: 151.2093
	});
});

test('parseCoordinates handles Google Maps DMS strings', () => {
	assert.deepEqual(parseCoordinates(`19°04'38.8"N 72°50'55.6"E`), {
		latitude: 19.077444,
		longitude: 72.848778
	});
	assert.deepEqual(parseCoordinates(`19°04′38.8″S, 72°50′55.6″W`), {
		latitude: -19.077444,
		longitude: -72.848778
	});
});

test('parseCoordinates rejects invalid or out-of-range strings', () => {
	assert.equal(parseCoordinates(''), null);
	assert.equal(parseCoordinates('95.0, 72.848778'), null);
	assert.equal(parseCoordinates('not coordinates'), null);
	assert.equal(parseCoordinates(`19°65'00"N 72°50'00"E`), null);
});

test('formatTenantAddress joins non-empty parts cleanly', () => {
	assert.equal(
		formatTenantAddress({
			address_line1: 'Pratap CHS, Vakola',
			address_line2: 'Santacruz East',
			city: 'Mumbai',
			state: 'Maharashtra',
			pincode: '400055'
		}),
		'Pratap CHS, Vakola, Santacruz East, Mumbai, Maharashtra, 400055'
	);
	assert.equal(formatTenantAddress({}), '');
});
