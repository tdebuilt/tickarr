/**
 * Display helpers shared by the mobile show and movie pages.
 *
 * Kept in one place so the two pages cannot drift: a provider rendered as a
 * logo on one and a name on the other, or a journal worded two ways, would
 * read as two different apps.
 */
import { t, locale, type TranslationKey } from "@/lib/i18n";
import { ActivityCreatedBy, type Activity } from "@/types";

/**
 * ProviderIcon only knows these names and renders NOTHING for the others -
 * a belgian service would vanish silently. Logo when we have it, plain name
 * otherwise. ⚠ The list mirrors the component's own: if upstream adds an
 * icon, ours shows a name where a logo existed. A downgrade, never a break.
 */
export const LOGOS = new Set([
	"Apple TV Plus",
	"Apple TV",
	"Amazon Prime Video",
	"Disney Plus",
	"Netflix",
	"Sky Go",
	"Paramount Plus",
	"BBC iPlayer",
	"Hulu",
]);

/**
 * Activity types, shortened. Anything unknown falls back to its raw name.
 * Since upstream 4.5 the type no longer says who wrote the entry (the old
 * _AUTO, _JF, _PLEX and _SILO affixes): `createdBy` does, read below.
 */
const ACTIVITY_LABELS: Record<string, TranslationKey> = {
	ADDED_WATCHED: "m.activity.added",
	STATUS_CHANGED: "m.activity.statusChanged",
	RATING_CHANGED: "m.activity.ratingChanged",
	THOUGHTS_CHANGED: "m.activity.thoughtsChanged",
	EPISODE_ADDED: "m.activity.episodeAdded",
	EPISODE_REMOVED: "m.activity.episodeRemoved",
	EPISODE_STATUS_CHANGED: "m.activity.episodeChanged",
	SEASON_ADDED: "m.activity.seasonAdded",
	SEASON_REMOVED: "m.activity.seasonRemoved",
	SEASON_STATUS_CHANGED: "m.activity.seasonChanged",
};

/** Entries an automation wrote, worded as such. */
const AUTO_LABELS: Record<string, TranslationKey> = {
	STATUS_CHANGED: "m.activity.autoStatus",
	SEASON_ADDED: "m.activity.autoSeasonAdded",
	SEASON_STATUS_CHANGED: "m.activity.autoSeasonChanged",
};

/** Creators whose date is the day of an import, not of the viewing. */
export const IMPORT_CREATORS = new Set<ActivityCreatedBy | undefined>([
	ActivityCreatedBy.GenericImport,
	ActivityCreatedBy.JellyfinImport,
	ActivityCreatedBy.PlexImport,
]);

export function activityLine(a: Activity): string {
	if (a.createdBy === ActivityCreatedBy.Watcharr && AUTO_LABELS[a.type]) {
		return t(AUTO_LABELS[a.type]);
	}
	if (a.type === "ADDED_WATCHED") {
		if (IMPORT_CREATORS.has(a.createdBy)) return t("m.activity.imported");
		if (a.createdBy) return t("m.activity.synced");
	}
	const key = ACTIVITY_LABELS[a.type];
	return key ? t(key) : a.type;
}

/** The twelve most recent entries, newest first. */
export function recentActivity(activity: Activity[] | undefined): Activity[] {
	return [...(activity ?? [])]
		.sort((a, b) => (b.createdAt ?? "").localeCompare(a.createdAt ?? ""))
		.slice(0, 12);
}

export function stamp(iso: string | undefined): string {
	if (!iso) return "";
	const d = new Date(iso);
	if (isNaN(d.getTime())) return "";
	return d.toLocaleString(locale(), {
		day: "numeric",
		month: "short",
		hour: "2-digit",
		minute: "2-digit",
	});
}

export function plainDate(iso: string | undefined): string {
	if (!iso) return "";
	const d = new Date(iso);
	if (isNaN(d.getTime())) return "";
	return d.toLocaleDateString(locale(), {
		day: "numeric",
		month: "long",
		year: "numeric",
	});
}

/**
 * The poster is drawn at 90px on a phone and at 320px in the desktop
 * column - a 3.2x upscale at 2x density from the single w200 it used to
 * load. TMDB only serves fixed widths, so hand the browser the whole set
 * and let `sizes`, which mirrors the three CSS breakpoints, pick.
 */
const POSTER_WIDTHS = [185, 342, 500, 780];

export function posterSrcset(path: string): string {
	return POSTER_WIDTHS.map(
		(w) => `https://image.tmdb.org/t/p/w${w}${path} ${w}w`,
	).join(", ");
}
