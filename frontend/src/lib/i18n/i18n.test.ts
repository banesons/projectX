import assert from 'node:assert/strict';
import test from 'node:test';
import { en } from './en.ts';
import { formatMessage, t, translate } from './index.ts';

test('t resolves top-level and nested namespace keys from en.ts', () => {
	assert.equal(t('common.appName'), 'Project X');
	assert.equal(t('nav.guardDesk'), 'Guard Desk');
	assert.equal(t('auth.heroLead'), 'Gate & POS.');
	assert.equal(t('pos.floorTablesTitle'), 'Floor & Tables');
	assert.ok(Object.keys(en).length >= 16);
});

test('t interpolates {variable} placeholders accurately', () => {
	assert.equal(
		t('scan.autoCheckedOutSubtitle', { radius: 200 }),
		'Your exit outside the 200m gate boundary was recorded automatically.'
	);
	assert.equal(
		t('pos.offlineQueuedBanner', { count: 3 }),
		'Offline Mode — 3 order(s) queued for auto-sync'
	);
	assert.equal(
		formatMessage('Hello {name}, {missing}', { name: 'Shubham' }),
		'Hello Shubham, {missing}'
	);
});

test('translate falls back cleanly to key string when unknown key is requested', () => {
	assert.equal(translate('en', 'nonexistent.missing.key'), 'nonexistent.missing.key');
});
