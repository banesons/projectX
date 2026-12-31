import { derived, writable } from 'svelte/store';
import { en, type Messages } from './en.ts';

export type { Messages } from './en.ts';

export type SupportedLocale = 'en';

export const dictionaries: Record<SupportedLocale, Messages> = {
	en
};

export const locale = writable<SupportedLocale>('en');

type Primitive = string | number | boolean;

type Join<K, P> = K extends string
	? P extends string
		? `${K}.${P}`
		: never
	: never;

type NestedKeyOf<ObjectType extends object> = {
	[Key in keyof ObjectType & string]: ObjectType[Key] extends Record<string, unknown>
		? Join<Key, NestedKeyOf<ObjectType[Key]>>
		: Key;
}[keyof ObjectType & string];

export type TranslationKey = NestedKeyOf<Messages>;

function resolvePath(obj: unknown, key: string): string | undefined {
	const parts = key.split('.');
	let current: unknown = obj;
	for (const part of parts) {
		if (current && typeof current === 'object' && part in (current as Record<string, unknown>)) {
			current = (current as Record<string, unknown>)[part];
		} else {
			return undefined;
		}
	}
	return typeof current === 'string' ? current : undefined;
}

export function formatMessage(
	template: string,
	params?: Record<string, Primitive>
): string {
	if (!params) return template;
	return template.replace(/\{(\w+)\}/g, (_match, token: string) => {
		return token in params ? String(params[token]) : `{${token}}`;
	});
}

/**
 * Resolves a dot-path translation key from the active dictionary (falling back to English or the key itself).
 */
export function translate(
	loc: SupportedLocale,
	key: TranslationKey | (string & {}),
	params?: Record<string, Primitive>
): string {
	const dict = dictionaries[loc] ?? dictionaries.en;
	const raw = resolvePath(dict, key) ?? resolvePath(dictionaries.en, key) ?? key;
	return formatMessage(raw, params);
}

let activeLocale: SupportedLocale = 'en';
locale.subscribe((val) => {
	activeLocale = val;
});

/**
 * Default strongly-typed translation helper for Svelte components and TS modules.
 */
export function t(
	key: TranslationKey | (string & {}),
	params?: Record<string, Primitive>
): string {
	return translate(activeLocale, key, params);
}

/**
 * Reactive translator store for templates that dynamically react to locale changes.
 */
export const translator = derived(locale, ($loc) => {
	return (key: TranslationKey | (string & {}), params?: Record<string, Primitive>) =>
		translate($loc, key, params);
});
