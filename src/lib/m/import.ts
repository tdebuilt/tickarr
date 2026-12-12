/**
 * File readers for the mobile import screen.
 *
 * The desktop flow reads a file on /import, hands the raw text to
 * /import/process through the store, and parses it there - the parsing of
 * each format is split across two pages. Here both halves are one call per
 * format that returns the finished list, so the mobile screen holds no parser
 * of its own. The desktop pages are upstream code and are left as they were.
 *
 * ⚠ Formats are recognised by EXTENSION, not by the MIME type the browser
 * announces: the desktop checks `file.type`, which a phone fills in loosely -
 * a .csv picked on Android comes back as "", "text/comma-separated-values" or
 * "application/octet-stream" depending on the file manager, and the right
 * file was then refused.
 */
import papa from "papaparse";
import { t as tr, type TranslationKey } from "@/lib/i18n";
import type {
	ImportedList,
	MovaryHistory,
	MovaryRatings,
	MovaryWatchlist,
	TagAddRequest,
	TodoMoviesCustomList,
	TodoMoviesExport,
	WatchedStatus,
} from "@/types";

export type ImportSource =
	| "watcharr"
	| "tmdb"
	| "imdb"
	| "movary"
	| "myanimelist"
	| "ryot"
	| "todomovies"
	| "text-list";

export interface SourceInfo {
	key: ImportSource;
	label: TranslationKey;
	desc: TranslationKey;
	/** For the file picker: the extensions it should offer. */
	accept: string;
	multiple?: boolean;
}

/**
 * Most useful first. Trakt is missing on purpose: its import calls the Trakt
 * API with the upstream developer's key, which Trakt disabled on 2026-07-31 -
 * the tile would only ever fail. A Trakt history comes in as a Watcharr file,
 * through the converter.
 */
export const SOURCES: SourceInfo[] = [
	{
		key: "watcharr",
		label: "m.importFile.src.watcharr",
		desc: "m.importFile.src.watcharrDesc",
		accept: ".json,application/json",
	},
	{
		key: "tmdb",
		label: "m.importFile.src.tmdb",
		desc: "m.importFile.src.tmdbDesc",
		accept: ".csv,text/csv",
	},
	{
		key: "imdb",
		label: "m.importFile.src.imdb",
		desc: "m.importFile.src.imdbDesc",
		accept: ".csv,text/csv",
	},
	{
		key: "movary",
		label: "m.importFile.src.movary",
		desc: "m.importFile.src.movaryDesc",
		accept: ".csv,text/csv",
		multiple: true,
	},
	{
		key: "myanimelist",
		label: "m.importFile.src.myanimelist",
		desc: "m.importFile.src.myanimelistDesc",
		accept: ".xml,text/xml,application/xml",
	},
	{
		key: "ryot",
		label: "m.importFile.src.ryot",
		desc: "m.importFile.src.ryotDesc",
		accept: ".json,application/json",
	},
	{
		key: "todomovies",
		label: "m.importFile.src.todomovies",
		desc: "m.importFile.src.todomoviesDesc",
		accept: ".todomovieslist",
	},
	{
		key: "text-list",
		label: "m.importFile.src.textList",
		desc: "m.importFile.src.textListDesc",
		accept: ".txt,text/plain",
	},
];

function ext(f: File): string {
	const i = f.name.lastIndexOf(".");
	return i < 0 ? "" : f.name.slice(i + 1).toLowerCase();
}

function expect(f: File, want: string, what: TranslationKey) {
	if (ext(f) !== want) {
		throw new Error(
			tr("m.importFile.wrongExt", { name: f.name, what: tr(what), ext: want }),
		);
	}
}

/**
 * Reads the picked files and returns the list to review. Throws an Error whose
 * message is meant for the user.
 */
export async function readSource(
	source: ImportSource,
	files: File[],
): Promise<ImportedList[]> {
	if (files.length === 0) throw new Error(tr("m.importFile.noFile"));
	if (source === "movary") return movary(files);
	const f = files[0];
	switch (source) {
		case "watcharr":
			expect(f, "json", "m.importFile.what.Watcharr");
			return watcharr(await f.text());
		case "ryot":
			expect(f, "json", "m.importFile.what.Ryot");
			return ryot(await f.text());
		case "tmdb":
			expect(f, "csv", "m.importFile.what.Tmdb");
			return tmdb(await f.text());
		case "imdb":
			expect(f, "csv", "m.importFile.what.Imdb");
			return imdb(await f.text());
		case "myanimelist":
			expect(f, "xml", "m.importFile.what.Mal");
			return myAnimeList(await f.text());
		case "todomovies":
			expect(f, "todomovieslist", "m.importFile.what.Todo");
			return todoMovies(await f.text());
		case "text-list":
			expect(f, "txt", "m.importFile.what.Text");
			return textList(await f.text());
	}
}

function parseJson(text: string, what: TranslationKey): unknown {
	try {
		return JSON.parse(text);
	} catch {
		throw new Error(tr("m.importFile.badJson", { what: tr(what) }));
	}
}

function watcharr(text: string): ImportedList[] {
	const data = parseJson(text, "m.importFile.json.Watcharr");
	if (!Array.isArray(data)) {
		throw new Error(tr("m.importFile.notWatcharr"));
	}
	const out: ImportedList[] = [];
	for (const v of data) {
		const t: ImportedList = {
			rating: v.rating,
			status: v.status,
			thoughts: v.thoughts,
			activity: v.activity,
			watchedEpisodes: v.watchedEpisodes,
			watchedSeasons: v.watchedSeasons,
		};
		if (v.content) {
			t.tmdbId = v.content.tmdbId;
			t.name = v.content.title;
			t.year = yearOf(v.content.release_date);
			t.type = v.content.type;
		} else if (v.game) {
			t.igdbId = v.game.igdbId;
			t.name = v.game.name;
			t.year = yearOf(v.game.releaseDate);
			t.type = "game";
		} else {
			console.error("import: invalid watcharr item", v);
			continue;
		}
		out.push(t);
	}
	return out;
}

function yearOf(d: string | undefined): number | undefined {
	if (!d) return undefined;
	const y = new Date(d).getFullYear();
	return isNaN(y) ? undefined : y;
}

function tmdb(text: string): ImportedList[] {
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	const s = papa.parse<any>(text.trim(), { header: true });
	const out: ImportedList[] = [];
	for (const el of s.data) {
		// ⚠ The desktop `return`s here, which drops every row after the first
		// one without a name. Skipping the row is what it meant.
		if (!el || (!el.Name && !el["TMDb ID"])) continue;
		const l: ImportedList = { name: el.Name };
		l.year = yearOf(el["Release Date"]);
		if (el.Type === "movie" || el.Type === "tv") l.type = el.Type;
		if (el["TMDb ID"]) l.tmdbId = Number(el["TMDb ID"]);
		if (el["Your Rating"]) l.rating = Math.floor(Number(el["Your Rating"]));
		if (el["Date Rated"]) l.ratingCustomDate = new Date(el["Date Rated"]);
		out.push(l);
	}
	return out;
}

const IMDB_TYPES: Record<string, ImportedList["type"]> = {
	movie: "movie",
	video: "movie",
	"tv movie": "movie",
	short: "movie",
	"tv series": "tv",
	"tv mini series": "tv",
	"tv special": "tv",
	"tv short": "tv",
	"tv episode": "tv_episode",
};

function imdb(text: string): ImportedList[] {
	// eslint-disable-next-line @typescript-eslint/no-explicit-any
	const s = papa.parse<any>(text.trim(), { header: true });
	const out: ImportedList[] = [];
	for (const el of s.data) {
		if (!el) continue;
		const imdbId = el["Const"];
		const type = IMDB_TYPES[el["Title Type"]?.toLowerCase()];
		if ((!el.Title && !imdbId) || !type) continue;
		const l: ImportedList = { name: el.Title, type };
		l.year = yearOf(el["Release Date"]);
		if (imdbId) l.imdbId = imdbId;
		if (el["Your Rating"]) l.rating = Math.floor(Number(el["Your Rating"]));
		if (el["Date Rated"]) l.ratingCustomDate = new Date(el["Date Rated"]);
		out.push(l);
	}
	// Episodes last: the server attaches one to its show, which has to be
	// imported first.
	return [
		...out.filter((l) => l.type !== "tv_episode"),
		...out.filter((l) => l.type === "tv_episode"),
	];
}

async function movary(files: File[]): Promise<ImportedList[]> {
	const byName = new Map(files.map((f) => [f.name.toLowerCase(), f]));
	const h = byName.get("history.csv");
	const r = byName.get("ratings.csv");
	const w = byName.get("watchlist.csv");
	if (!h || !r || !w) {
		throw new Error(tr("m.importFile.movaryThree"));
	}
	const history = papa.parse<MovaryHistory>((await h.text()).trim(), {
		header: true,
	}).data;
	const ratings = papa.parse<MovaryRatings>((await r.text()).trim(), {
		header: true,
	}).data;
	const watchlist = papa.parse<MovaryWatchlist>((await w.text()).trim(), {
		header: true,
	}).data;
	const out: ImportedList[] = [];
	for (const e of history) {
		if (!e.tmdbId) continue;
		if (out.some((o) => o.tmdbId == Number(e.tmdbId))) continue;
		// A movie watched several times has one history row per viewing.
		const all = history.filter((x) => x.tmdbId === e.tmdbId);
		const t: ImportedList = {
			name: e.title,
			tmdbId: Number(e.tmdbId),
			status: "FINISHED",
			type: "movie",
			datesWatched: all
				.filter((x) => x.watchedAt)
				.map((x) => new Date(x.watchedAt)),
			thoughts: all
				.filter((x) => x.comment)
				.map((x) => x.comment + "\n")
				.join(""),
		};
		if (e.year) t.year = Number(e.year);
		const rating = ratings.find((x) => x.tmdbId == e.tmdbId)?.userRating;
		if (rating) t.rating = Number(rating);
		out.push(t);
	}
	for (const wl of watchlist) {
		if (!wl.tmdbId) continue;
		const seen = out.find((o) => o.tmdbId == Number(wl.tmdbId));
		// Seen before and back on the watchlist: planned again.
		if (seen) {
			seen.status = "PLANNED";
			continue;
		}
		out.push({
			name: wl.title,
			tmdbId: Number(wl.tmdbId),
			status: "PLANNED",
			type: "movie",
		});
	}
	return out;
}

const MAL_STATUSES: Record<string, WatchedStatus> = {
	"on-hold": "HOLD",
	dropped: "DROPPED",
	"plan to watch": "PLANNED",
	watching: "WATCHING",
	completed: "FINISHED",
};

function myAnimeList(text: string): ImportedList[] {
	const doc = new DOMParser().parseFromString(text.trim(), "application/xml");
	if (doc.querySelector("parsererror")) {
		throw new Error(tr("m.importFile.malUnreadable"));
	}
	const nodes = doc.documentElement.querySelectorAll("anime");
	if (nodes.length === 0) {
		throw new Error(tr("m.importFile.noAnime"));
	}
	const out: ImportedList[] = [];
	for (const n of Array.from(nodes)) {
		const title = n.querySelector("series_title")?.textContent;
		if (!title) continue;
		const l: ImportedList = { name: title };
		const score = n.querySelector("my_score")?.textContent;
		if (score) l.rating = Number(score);
		const st = n.querySelector("my_status")?.textContent?.toLowerCase();
		if (st && MAL_STATUSES[st]) l.status = MAL_STATUSES[st];
		const type = n.querySelector("series_type")?.textContent?.toLowerCase();
		if (type === "tv" || type === "movie") l.type = type;
		const start = n.querySelector("my_start_date")?.textContent;
		const finish = n.querySelector("my_finish_date")?.textContent;
		if (start && start !== "0000-00-00") {
			l.activity = [
				// The server only reads these three fields of an imported activity.
				{
					type: "STATUS_CHANGED",
					data: "WATCHING",
					customDate: new Date(start),
				},
				// eslint-disable-next-line @typescript-eslint/no-explicit-any
			] as any[];
		}
		if (finish && finish !== "0000-00-00") l.datesWatched = [new Date(finish)];
		out.push(l);
	}
	return out;
}

/** Ryot scores out of 100, Watcharr out of 10. */
function ryotRating(v: unknown): number {
	const r = Number(v);
	return isNaN(r) ? 0 : Math.floor(r / 10);
}

/** Ryot can file one title in several collections: the furthest along wins. */
const RYOT_RANKS: [string, WatchedStatus][] = [
	["", "DROPPED"],
	["Watchlist", "PLANNED"],
	["Monitoring", "PLANNED"],
	["In Progress", "WATCHING"],
	["Completed", "FINISHED"],
];

/* eslint-disable @typescript-eslint/no-explicit-any */
function ryot(text: string): ImportedList[] {
	const data = (parseJson(text, "m.importFile.json.Ryot") as any)?.metadata;
	if (!Array.isArray(data)) {
		throw new Error(tr("m.importFile.notRyot"));
	}
	const out: ImportedList[] = [];
	for (const v of data) {
		if (
			!v.source_id ||
			!v.identifier ||
			!(v.lot == "show" || v.lot == "movie")
		) {
			continue;
		}
		let rank = 0;
		for (const c of v.collections ?? []) {
			rank = Math.max(
				rank,
				RYOT_RANKS.findIndex((p) => p[0] == c),
			);
		}
		const show = v.lot === "show";
		out.push({
			tmdbId: Number(v.identifier),
			name: v.source_id,
			type: show ? "tv" : "movie",
			status: RYOT_RANKS[rank][1],
			// Ryot keeps one review per episode for a show - Watcharr has no place
			// for them, so only a movie's review is carried.
			thoughts: !show && v.reviews?.length ? v.reviews[0].review?.text : "",
			rating: v.reviews?.length ? ryotRating(v.reviews[0].rating) : undefined,
			datesWatched:
				!show && v.seen_history?.length
					? v.seen_history.map((s: any) => new Date(s.ended_on))
					: [],
			watchedEpisodes: show
				? v.seen_history?.map((e: any) => ({
						status: e.progress === "100" ? "FINISHED" : "WATCHING",
						rating:
							ryotRating(
								v.reviews?.find(
									(r: any) =>
										r.show_season_number === e.show_season_number &&
										r.show_episode_number === e.show_episode_number,
								)?.rating,
							) || null,
						seasonNumber: e.show_season_number,
						episodeNumber: e.show_episode_number,
						createdAt: e.ended_on ? new Date(e.ended_on) : undefined,
					}))
				: undefined,
		});
	}
	return out;
}
/* eslint-enable @typescript-eslint/no-explicit-any */

function todoMovies(text: string): ImportedList[] {
	const data = parseJson(text, "m.importFile.json.Todo") as TodoMoviesExport;
	const movies = data?.Movie ?? [];
	const lists: TodoMoviesCustomList[] = data?.MovieList ?? [];
	// NSDate counts seconds from 2001-01-01.
	const epoch = new Date(2001, 0, 1).getTime();
	const out: ImportedList[] = [];
	for (const m of movies) {
		if (!m.Attrs.tmdbID) continue;
		if (out.some((o) => o.tmdbId == Number(m.Attrs.tmdbID))) continue;
		out.push({
			name: m.Attrs.title,
			tmdbId: Number(m.Attrs.tmdbID),
			status: m.Attrs.isWatched == 1 ? "FINISHED" : "PLANNED",
			type: "movie",
			datesWatched: [new Date(epoch + m.Attrs.insertionDate.Value * 1000)],
			thoughts: "",
			rating: m.Attrs.myScore,
			tags: m.Rels.lists.Items.map((id) => {
				const l = lists.find((x) => x.ObjectID == id);
				return {
					name: "TodoMovies list: " + l?.Attrs.name,
					color: "#000000",
					bgColor: l?.Attrs.colorInHex,
				} as TagAddRequest;
			}),
		});
	}
	return out;
}

const YEAR = /\(([0-9]{4})\)/;
// [6], [6.5] or [10].
const RATING = /\[([0-9](?:\.[0-9])?|10)\]/;

function textList(text: string): ImportedList[] {
	const out: ImportedList[] = [];
	for (const line of text.split("\n")) {
		let name = line.trim();
		if (!name) continue;
		const l: ImportedList = {};
		const y = name.match(YEAR);
		if (y) {
			l.year = Number(y[1]);
			name = name.replace(YEAR, "");
		}
		const r = name.match(RATING);
		if (r && typeof r.index === "number") {
			l.rating = Number(r[1]);
			name = name.slice(0, r.index);
		}
		l.name = name.trim();
		out.push(l);
	}
	return out;
}
