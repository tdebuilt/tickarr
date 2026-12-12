<script lang="ts">
	import { t, locale } from "@/lib/i18n";
	import { onMount } from "svelte";
	import { req } from "@/lib/util/api";
	import {
		buildRaw,
		computeNext,
		describe,
		intentOf,
		type Raw,
	} from "@/lib/m/progress";
	import { rememberProgress } from "@/lib/m/cache";
	import { getContentTypeFromMedia } from "@/types";
	import type { Media, PaginationResponse, TMDBSeasonDetails } from "@/types";

	/** One announced airing. Never built without a date: that is the whole point. */
	type Slot = {
		/** Show, season and episode - stable across a refresh. */
		key: string;
		media: Media;
		season: number;
		episode: number;
		/** Local calendar day, `yyyy-mm-dd`. */
		day: string;
		name?: string;
	};

	type Group = { day: string; label: string; rows: Slot[] };

	let shows = $state<Media[]>([]);
	let loading = $state(true);
	let loadError = $state(false);
	/**
	 * Keyed by tmdb id, and each show owns its whole array: the second pass
	 * replaces a show's single announced episode with its remaining season, so
	 * the two passes can never leave a duplicate behind.
	 *
	 * ⛔ Assigned ONCE, when both passes are done. Painting each pass as it
	 * landed made the page fill in three times - remembered answers, then the
	 * digest, then the extra episodes arriving row by row - and a calendar that
	 * grows under the reader's eyes cannot be read. Both passes build `draft`,
	 * which is plain and not reactive, and only the finished result is shown.
	 */
	let byShow = $state<Record<number, Slot[]>>({});
	type Draft = Record<number, Slot[]>;

	/**
	 * How far ahead the second pass bothers to look.
	 *
	 * Tmdb dates a whole season the day it is announced, so without a horizon a
	 * daily show would bury every other title. Past this, a show still appears -
	 * with the single episode the digest already carries. Nothing is hidden,
	 * only thinned out where tmdb is least reliable anyway.
	 */
	const EXPAND_DAYS = 60;

	/** Shows asked about in one request, same ceiling as the list. */
	const BATCH = 100;

	/**
	 * Season lookups in flight. The page now waits for the last of them before
	 * showing anything, so this is the wait itself: eight matches the server's
	 * own tmdb concurrency (progress.go), beyond which the queue only moves.
	 */
	const LANES = 8;

	function today(): Date {
		const d = new Date();
		d.setHours(0, 0, 0, 0);
		return d;
	}

	/**
	 * The calendar day of an air date.
	 *
	 * ⛔ Kept as a STRING and never passed through `new Date(iso)` for grouping:
	 * the server marshals the date as midnight UTC, so a browser west of
	 * Greenwich would read it back as the previous evening and file the episode
	 * a day early. The season endpoint answers a plain `yyyy-mm-dd` and the
	 * digest an RFC 3339 stamp - the first ten characters are the day in both.
	 */
	function dayOf(iso: string | undefined): string | undefined {
		if (!iso || iso.length < 10) return undefined;
		const d = iso.slice(0, 10);
		return /^\d{4}-\d{2}-\d{2}$/.test(d) ? d : undefined;
	}

	/** Midday local, so no timezone can push the label onto its neighbour. */
	function dateOf(day: string): Date {
		const [y, m, d] = day.split("-").map(Number);
		return new Date(y, m - 1, d, 12);
	}

	function daysFromToday(day: string): number {
		return Math.round((dateOf(day).getTime() - today().getTime()) / 86400000);
	}

	function label(day: string): string {
		const n = daysFromToday(day);
		if (n <= 0) return t("m.schedule.today");
		if (n === 1) return t("m.schedule.tomorrow");
		const d = dateOf(day);
		const txt = d.toLocaleDateString(locale(), {
			weekday: "long",
			day: "numeric",
			month: "long",
			...(d.getFullYear() === new Date().getFullYear()
				? {}
				: { year: "numeric" }),
		});
		return txt.charAt(0).toUpperCase() + txt.slice(1);
	}

	let slots = $derived(
		Object.values(byShow)
			.flat()
			.sort(
				(a, b) =>
					a.day.localeCompare(b.day) ||
					(a.media.name ?? "").localeCompare(b.media.name ?? "", locale()) ||
					a.season - b.season ||
					a.episode - b.episode,
			),
	);

	let groups = $derived.by(() => {
		const out: Group[] = [];
		for (const s of slots) {
			const last = out[out.length - 1];
			if (last && last.day === s.day) last.rows.push(s);
			else out.push({ day: s.day, label: label(s.day), rows: [s] });
		}
		return out;
	});

	function slotOf(media: Media, raw: Raw): Slot | undefined {
		const tmdbId = media.ids?.tmdb;
		const ep = raw.nextAirEpisode;
		const day = dayOf(raw.nextAirDate);
		if (!tmdbId || !ep || !day) return undefined;
		return {
			key: `${tmdbId}:${ep.season}:${ep.episode}`,
			media,
			season: ep.season,
			episode: ep.episode,
			day,
		};
	}

	function place(draft: Draft, media: Media, raw: Raw) {
		const tmdbId = media.ids?.tmdb;
		if (!tmdbId) return;
		const s = slotOf(media, raw);
		if (s) draft[tmdbId] = [s];
	}

	/** The watched list is paginated; this view wants it whole. */
	async function loadAll() {
		const all: Media[] = [];
		let page = 1;
		let totalPages = 1;
		do {
			const r = await req.get<PaginationResponse<Media, undefined>>(
				`/watched`,
				{ params: { page } },
			);
			if (!r) break;
			totalPages = r.totalPages ?? 1;
			if (r.results) all.push(...r.results);
			page++;
		} while (page <= totalPages && page < 50);
		// Hold and dropped are an explicit "not now": an episode of a show the
		// user walked away from is not an appointment. Planned and finished stay
		// in - a finished show that comes back is exactly what one wants told.
		const seen = new Set<number>();
		shows = all.filter((m) => {
			const tmdbId = m.ids?.tmdb;
			if (!tmdbId || getContentTypeFromMedia(m) !== "tv") return false;
			if (intentOf(m.watched?.status) !== "active") return false;
			// A duplicate import points two rows at one show.
			if (seen.has(tmdbId)) return false;
			seen.add(tmdbId);
			return true;
		});
	}

	/**
	 * One request for every show, the same digest the list uses - which means a
	 * visit here also warms the list's remembered progress, and the other way
	 * round.
	 */
	async function resolveAll(draft: Draft) {
		const byTmdb = new Map<number, Media>();
		for (const m of shows) byTmdb.set(m.ids!.tmdb!, m);
		const ids = [...byTmdb.keys()];
		for (let i = 0; i < ids.length; i += BATCH) {
			const chunk = ids.slice(i, i + BATCH);
			const digest = await req.post<Media[]>("/content/tv/progress", {
				ids: chunk,
			});
			for (const d of digest ?? []) {
				const tmdbId = d.ids?.tmdb;
				const media = tmdbId ? byTmdb.get(tmdbId) : undefined;
				if (!media) continue;
				const raw = buildRaw(d);
				place(draft, media, raw);
				// Same answer the list computes, stored under the same key: two
				// screens disagreeing on where a show stands is worse than
				// either of them being slow.
				const w = media.watched;
				if (w)
					rememberProgress(w.id, w.updatedAt, describe(raw, computeNext(d)));
			}
		}
	}

	/**
	 * Second pass: fill in the rest of a running season.
	 *
	 * The digest carries ONE upcoming episode per show - tmdb's
	 * `next_episode_to_air` - which is right for a show between seasons and
	 * badly short for one in the middle of one: six sundays of Dark Matter
	 * collapse to a single line.
	 *
	 * ⛔ No `watchedId` on these calls. That same route writes LastViewedSeason
	 * when it carries one, so opening the calendar would silently retarget
	 * "reprendre où j'en étais" onto whichever season happens to be airing.
	 */
	async function expandAll(draft: Draft) {
		const queue = Object.values(draft)
			.map((arr) => arr[0])
			.filter((s): s is Slot => !!s && daysFromToday(s.day) <= EXPAND_DAYS);
		let i = 0;
		const lane = async () => {
			for (;;) {
				const s = queue[i++];
				if (!s) return;
				await expand(draft, s);
			}
		};
		await Promise.all(Array.from({ length: LANES }, lane));
	}

	async function expand(draft: Draft, slot: Slot) {
		const tmdbId = slot.media.ids?.tmdb;
		if (!tmdbId) return;
		try {
			const sd = await req.get<TMDBSeasonDetails>(
				`/content/tv/${tmdbId}/season/${slot.season}`,
			);
			const rest: Slot[] = [];
			for (const ep of sd?.episodes ?? []) {
				const day = dayOf(ep.air_date);
				if (!day) continue;
				const ahead = daysFromToday(day);
				if (ahead < 0 || ahead > EXPAND_DAYS) continue;
				// Anything before the one the digest named is already out, and
				// tmdb happily keeps a date on an episode it has aired.
				if (ep.episode_number < slot.episode) continue;
				rest.push({
					key: `${tmdbId}:${slot.season}:${ep.episode_number}`,
					media: slot.media,
					season: slot.season,
					episode: ep.episode_number,
					day,
					name: ep.name,
				});
			}
			// Keep the digest's line when the season brought nothing back: an
			// empty answer is not a cancellation.
			if (rest.length <= 0) return;
			draft[tmdbId] = rest;
		} catch (e) {
			// One season short only costs this show its extra lines.
			console.error("m/schedule: season lookup failed", tmdbId, slot.season, e);
		}
	}

	onMount(() => {
		void (async () => {
			// No replay of the remembered answers here, unlike the list: they
			// would paint a first calendar that the network then rewrites.
			try {
				await loadAll();
				const draft: Draft = {};
				await resolveAll(draft);
				await expandAll(draft);
				byShow = draft;
			} catch (e) {
				console.error("m/schedule: load failed", e);
				loadError = true;
			} finally {
				loading = false;
			}
		})();
	});
</script>

<svelte:head><title>{t("m.schedule.title")}</title></svelte:head>

<div class="m">
	<h1 class="norm">{t("m.schedule.title")}</h1>

	{#if loading}
		<p class="msg">{t("m.common.loading")}</p>
	{:else if loadError}
		<p class="msg">{t("m.common.loadFailed")}</p>
	{:else if groups.length <= 0}
		<p class="msg">{t("m.schedule.empty")}</p>
	{:else}
		{#each groups as g (g.day)}
			<section class="day">
				<h2 class="norm">{g.label}</h2>
				<ul>
					{#each g.rows as r (r.key)}
						<li>
							<a href={`/m/tv/${r.media.ids?.tmdb}`}>
								{#if r.media.extPosterPath}
									<img
										src={"https://image.tmdb.org/t/p/w92" +
											r.media.extPosterPath}
										alt=""
									/>
								{:else}
									<span class="noart" aria-hidden="true">?</span>
								{/if}
								<span class="txt">
									<span class="who">{r.media.name}</span>
									<span class="ep">
										S{r.season}E{r.episode}{#if r.name}
											· {r.name}{/if}
									</span>
								</span>
							</a>
						</li>
					{/each}
				</ul>
			</section>
		{/each}
	{/if}
</div>

<style lang="scss">
	.m {
		display: flex;
		flex-flow: column;
		gap: 14px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	h1 {
		font-size: 22px;
		margin: 0;
	}

	.msg {
		text-align: center;
		opacity: 0.7;
		margin-top: 30px;
	}

	.day {
		display: flex;
		flex-flow: column;
		gap: 6px;

		// The global rule puts every h1-h5 in Shrikhand unless it carries
		// `norm`. Ours do, so they follow the body face.
		h2 {
			margin: 0;
			font-size: 12px;
			font-weight: bold;
			letter-spacing: 0.09em;
			text-transform: uppercase;
			opacity: 0.65;
		}
	}

	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 6px;
	}

	a {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px;
		border-radius: 10px;
		background-color: $accent-color;
		color: $text-color;
		text-decoration: none;
	}

	img,
	.noart {
		flex-shrink: 0;
		width: 38px;
		height: 57px;
		border-radius: 6px;
		object-fit: cover;
	}

	.noart {
		display: grid;
		place-items: center;
		background-color: $bg-color;
		opacity: 0.5;
	}

	.txt {
		display: flex;
		flex-flow: column;
		gap: 2px;
		min-width: 0;
	}

	.who {
		font-size: 15px;
		font-weight: bold;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	.ep {
		font-size: 12px;
		opacity: 0.7;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}
	}

	@media (hover: hover) {
		a:hover {
			opacity: 0.85;
		}
	}
</style>
