import { locale } from "@/lib/i18n";
/**
 * Where a show stands: what has aired, what is watched, what comes next.
 *
 * Shared by the mobile list and the mobile show page ON PURPOSE. Two copies of
 * these rules would drift, and a show cannot be up to date on one screen and
 * behind on the other - that contradiction is worse than either answer.
 */
import type { Media, MediaSeason, WatchedStatus } from "@/types";

export type Episode = { season: number; episode: number };
export type Candidate = "none" | Episode;

/** What one details call tells us about a show, kept for later recomputes. */
export type Raw = {
	seasons: MediaSeason[];
	lastAired?: Episode;
	/** Next episode tmdb has dated, if any. */
	nextAirDate?: string;
	nextAirEpisode?: Episode;
	ended: boolean;
	/** Seasons marked watched as a whole, and episodes marked one by one. */
	seasonDone: Set<number>;
	epDone: Set<string>;
};

export type Info = {
	state: "loading" | "error" | "ready";
	raw?: Raw;
	/** Next AIRED episode left to watch. Absent when up to date. */
	next?: Episode;
	nextTitle?: string;
	nextAired?: string;
	upToDate: boolean;
	/** Every aired episode watched. NOT the same as "the cursor ran out". */
	covered: boolean;
	behind: number;
	airedTotal: number;
};

export const LOADING: Info = {
	state: "loading",
	upToDate: false,
	covered: false,
	behind: 0,
	airedTotal: 0,
};

/** Seasons worth watching: season 0 holds specials, empty ones are noise. */
export function realSeasons(details: Media | undefined): MediaSeason[] {
	return (details?.seasons ?? [])
		.filter((s) => s.number > 0 && s.episodeCount > 0)
		.sort((a, b) => a.number - b.number);
}

/**
 * First episode that exists at or after (season, episode). Returns "none"
 * when the show runs out - which is not the same as being up to date: tmdb
 * lists a whole announced season long before it airs.
 */
export function from(
	seasons: MediaSeason[],
	season: number,
	episode: number,
): Candidate {
	for (const s of seasons) {
		if (s.number < season) continue;
		const wanted = s.number === season ? episode : 1;
		if (wanted <= s.episodeCount) return { season: s.number, episode: wanted };
	}
	return "none";
}

/**
 * Work out the next episode from the real history rather than from the
 * `watchingSeason` string: that string collapses to "Season 5" whenever a
 * season was marked without its episodes, and no episode parser can read it
 * back - it silently looks like "nothing watched yet".
 */
export function computeNext(details: Media | undefined): Candidate {
	const seasons = realSeasons(details);
	if (seasons.length <= 0) return "none";

	let lastS = 0;
	let lastE = 0;
	for (const e of details?.watched?.watchedEpisodes ?? []) {
		if (e.status !== "FINISHED") continue;
		if (
			e.seasonNumber > lastS ||
			(e.seasonNumber === lastS && e.episodeNumber > lastE)
		) {
			lastS = e.seasonNumber;
			lastE = e.episodeNumber;
		}
	}

	let finishedS = 0;
	let watchingS = 0;
	for (const s of details?.watched?.watchedSeasons ?? []) {
		if (s.status === "FINISHED" && s.seasonNumber > finishedS)
			finishedS = s.seasonNumber;
		if (s.status === "WATCHING" && s.seasonNumber > watchingS)
			watchingS = s.seasonNumber;
	}

	// A season marked finished as a whole beats any episode inside it.
	if (finishedS > 0 && finishedS >= lastS)
		return from(seasons, finishedS + 1, 1);
	if (lastS > 0) return from(seasons, lastS, lastE + 1);
	if (watchingS > 0) return from(seasons, watchingS, 1);
	return from(seasons, seasons[0].number, 1);
}

export function isAired(raw: Raw, ep: Episode): boolean {
	const la = raw.lastAired;
	if (!la) return false;
	return (
		ep.season < la.season ||
		(ep.season === la.season && ep.episode <= la.episode)
	);
}

/**
 * Every aired episode of the show, and the ones still unwatched.
 *
 * This walks the episodes rather than following the progress cursor, and
 * that distinction is the whole point: an import can mark the LAST season
 * finished while earlier seasons were never opened. A cursor lands past the
 * end and reports "nothing left", when in fact seven seasons are unwatched.
 */
export function coverage(raw: Raw): { total: number; missing: Episode[] } {
	const la = raw.lastAired;
	if (!la) return { total: 0, missing: [] };
	let total = 0;
	const missing: Episode[] = [];
	for (const s of raw.seasons) {
		if (s.number > la.season) continue;
		const last =
			s.number === la.season
				? Math.min(s.episodeCount, la.episode)
				: s.episodeCount;
		for (let e = 1; e <= last; e++) {
			total++;
			if (raw.seasonDone.has(s.number)) continue;
			if (raw.epDone.has(`${s.number}:${e}`)) continue;
			missing.push({ season: s.number, episode: e });
		}
	}
	return { total, missing };
}

/** Fold a show details response into the shape the two screens reason on. */
export function buildRaw(details: Media | undefined): Raw {
	const la = details?.lastEpisodeToAir;
	const na = details?.nextEpisodeToAir;
	const seasonDone = new Set<number>();
	for (const ws of details?.watched?.watchedSeasons ?? []) {
		if (ws.status === "FINISHED") seasonDone.add(ws.seasonNumber);
	}
	const epDone = new Set<string>();
	for (const we of details?.watched?.watchedEpisodes ?? []) {
		if (we.status === "FINISHED") {
			epDone.add(`${we.seasonNumber}:${we.episodeNumber}`);
		}
	}
	return {
		seasons: realSeasons(details),
		lastAired: la
			? { season: la.seasonNumber, episode: la.episodeNumber }
			: undefined,
		nextAirDate: na?.airDate,
		nextAirEpisode: na
			? { season: na.seasonNumber, episode: na.episodeNumber }
			: undefined,
		ended: details?.status === "Ended" || details?.status === "Canceled",
		seasonDone,
		epDone,
	};
}

export function describe(raw: Raw, candidate: Candidate): Info {
	const cov = coverage(raw);
	// Preferred: carry on from where the user stopped.
	let next: Episode | undefined =
		candidate !== "none" && isAired(raw, candidate) ? candidate : undefined;
	// The cursor ran out but episodes are still unwatched behind it: offer the
	// earliest gap rather than claiming the show is done.
	if (!next && cov.missing.length > 0) next = cov.missing[0];
	return {
		state: "ready",
		raw,
		next,
		upToDate: !next,
		covered: cov.missing.length <= 0,
		behind: cov.missing.length,
		airedTotal: cov.total,
	};
}

/** Tmdb ships the rating as vote_average x 10 - an integer out of 100. */
export function ratingOutOfTen(rating: number | undefined): string | undefined {
	if (!rating) return undefined;
	const n = rating > 10 ? rating / 10 : rating;
	return n.toLocaleString(locale(), {
		minimumFractionDigits: 1,
		maximumFractionDigits: 1,
	});
}

/**
 * What the user actually decides. Only two of the five stored statuses are an
 * intent: nothing in the data implies "on hold" or "dropped". The other three
 * follow from what has aired and what is ticked, so asking for them is asking
 * the user to restate a fact the app already knows - and getting it wrong
 * strands a show in FINISHED, which nothing brings it out of.
 */
export type Intent = "active" | "HOLD" | "DROPPED";

export function intentOf(status: WatchedStatus | undefined): Intent {
	return status === "HOLD" || status === "DROPPED" ? status : "active";
}

/**
 * The status the facts call for. Never returns HOLD or DROPPED.
 *
 * ⛔ Takes the current status and hands it back whenever it cannot tell: a
 * deduction that writes on a doubt is how a finished show gets reset to
 * "planned". `airedTotal` is 0 when tmdb carries no `last_episode_to_air` -
 * that is missing data, NOT an empty show.
 */
export function derivedStatus(
	info: Info | undefined,
	current: WatchedStatus | undefined,
): WatchedStatus {
	const keep = current ?? "WATCHING";
	if (!info?.raw || info.state !== "ready") return keep;
	if (info.airedTotal <= 0) return keep;
	if (info.airedTotal - info.behind <= 0) return "PLANNED";
	if (info.covered && info.raw.ended) return "FINISHED";
	return "WATCHING";
}
