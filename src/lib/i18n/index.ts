import de from "./de.json";
import en from "./en.json";
import fr from "./fr.json";
import type { Language } from "@/types";
import { store } from "@/store.svelte";

// Only English has to be complete: a key missing from another language
// falls back to English (see t below).
const translations: Record<Language, unknown> = { de, en, fr };

// Every leaf of en.json, as a dotted path ("server.title", "import.sources.imdb"…).
type Leaves<T> = {
	[K in keyof T & string]: T[K] extends string ? K : `${K}.${Leaves<T[K]>}`;
}[keyof T & string];

export type TranslationKey = Leaves<typeof en>;

export function t(
	key: TranslationKey,
	params: Record<string, string | number> = {},
): string {
	const language: Language = store.userSettings?.language ?? "en";
	const languageTranslations = translations[language];
	const value = key
		.split(".")
		.reduce<unknown>(
			(current, part) =>
				current && typeof current === "object"
					? (current as Record<string, unknown>)[part]
					: undefined,
			languageTranslations,
		);
	if (typeof value === "string") {
		return replaceParams(value, params);
	}

	const fallback = key
		.split(".")
		.reduce<unknown>(
			(current, part) =>
				current && typeof current === "object"
					? (current as Record<string, unknown>)[part]
					: undefined,
			translations.en,
		);
	return typeof fallback === "string" ? replaceParams(fallback, params) : key;
}

/** Language code for Intl and toLocale* calls: the user's interface language. */
export function locale(): string {
	return store.userSettings?.language ?? "en";
}

function replaceParams(
	value: string,
	params: Record<string, string | number>,
): string {
	return value.replace(/\{(\w+)\}/g, (_, name: string) =>
		String(params[name] ?? `{${name}}`),
	);
}
