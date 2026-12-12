import type { Component } from "svelte";
import type { HandbookEntry, HandbookEntryId } from "@/lib/handbook/entries";
import { store } from "@/store.svelte";

type Loader = () => Promise<{ default: Component }>;

// Fork-owned bodies of the upstream handbook entries: French translations, and
// English copies that name the app Tickarr. Kept in our own files so the upstream
// entries stay untouched; an entry missing here falls back to upstream's.
const bodies: Record<"en" | "fr", Partial<Record<HandbookEntryId, Loader>>> = {
	en: {
		"adding-to-your-watchlist": () =>
			import("./en/AddingToYourWatchlist.svelte"),
		"jellyfin-webhook-setup": () => import("./en/JellyfinWebhookSetup.svelte"),
		"your-own-tmdb-api-key": () => import("./en/YourOwnTMDBAPIKey.svelte"),
	},
	fr: {
		"adding-to-your-watchlist": () =>
			import("./fr/AddingToYourWatchlist.svelte"),
		"jellyfin-webhook-setup": () => import("./fr/JellyfinWebhookSetup.svelte"),
		"your-own-tmdb-api-key": () => import("./fr/YourOwnTMDBAPIKey.svelte"),
	},
};

export function entryComponent(entry: HandbookEntry) {
	const language = store.userSettings?.language === "fr" ? "fr" : "en";
	return (bodies[language][entry.id as HandbookEntryId] ?? entry.comp)();
}
