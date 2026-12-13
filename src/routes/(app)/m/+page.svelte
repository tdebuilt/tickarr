<script lang="ts">
	import { onMount, tick } from "svelte";
	import { goto } from "$app/navigation";
	import { page } from "$app/state";
	import { resolve } from "$app/paths";
	import Icon from "@/lib/Icon.svelte";
	import { req } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import { updateWatchedEpisode } from "@/lib/season/api";
	import { t, locale, type TranslationKey } from "@/lib/i18n";
	import { getContentTypeFromMedia, MediaTypeE } from "@/types";
	import {
		LOADING,
		buildRaw,
		computeNext,
		derivedStatus,
		describe,
		from,
		intentOf,
		type Info,
		type Raw,
	} from "@/lib/m/progress";
	import { loadProgress, rememberProgress } from "@/lib/m/cache";
	import type { Media, PaginationResponse, TMDBSeasonDetails } from "@/types";

	/**
	 * "upToDate" is ours, not a Watcharr status: a show whose aired episodes are
	 * all watched stays WATCHING on the server. Inventing a status would break
	 * the importers and every other client.
	 */
	type View =
		| "toWatch"
		| "upToDate"
		| "PLANNED"
		| "WATCHING"
		| "FINISHED"
		| "HOLD"
		| "DROPPED";

	type Kind = "tv" | "movie";

	/**
	 * The chip row belongs to the tab, it is not a filter laid over it: a film
	 * has no episode to be behind on, so "À voir" and "À jour" would be two
	 * permanently empty chips - which is exactly what a type filter orthogonal
	 * to the views used to produce.
	 *
	 * PRIMARY carries the daily gesture, SECONDARY lives in the sheet.
	 */
	const PRIMARY: Record<Kind, View[]> = {
		tv: ["toWatch", "upToDate", "PLANNED"],
		movie: ["FINISHED", "PLANNED"],
	};
	const SECONDARY: Record<Kind, View[]> = {
		tv: ["FINISHED", "HOLD", "DROPPED"],
		movie: ["WATCHING", "HOLD", "DROPPED"],
	};
	/** Fixed, not derived from SECONDARY: "En cours" is a chip for films and a
	    computed pair of tabs for shows, and this must stay true for both. */
	const STATUS_VIEWS: View[] = [
		"PLANNED",
		"WATCHING",
		"FINISHED",
		"HOLD",
		"DROPPED",
	];

	/**
	 * Deliberately NOT a per-view sort: "le plus en retard" would be inert in
	 * five of the seven views, which is the very trap the buried type filter
	 * fell into. Every option here means something in every view.
	 */
	type Sort = "name" | "added" | "changed" | "release";

	const SORT_LABELS: Record<Sort, TranslationKey> = {
		name: "m.list.sort.name",
		added: "m.list.sort.added",
		changed: "m.list.sort.changed",
		release: "m.list.sort.release",
	};
	const SORT_ORDER: Sort[] = ["name", "added", "changed", "release"];
	const DEFAULT_SORT: Sort = "name";
	const SORT_KEY = "m.sort";

	let items = $state<Media[]>([]);
	let loading = $state(true);
	let loadError = $state(false);
	let view = $state<View>("toWatch");
	let kind = $state<Kind>("tv");
	/**
	 * Restored across visits, unlike `view` and `kind`, and that asymmetry is
	 * meant: a tab is where you are, a sort is how you like to read. One is
	 * worth forgetting between sessions, the other is not.
	 */
	let sort = $state<Sort>(readSort());
	/** Which sheet is up, if any. Only ever one at a time. */
	let sheet = $state<"views" | "sort" | null>(null);

	/**
	 * A search is not one more filter. It spans the whole list - both tabs, every
	 * view - because being told a title is absent when it merely sits in another
	 * tab is a dead end. So it REPLACES the tabs and the chip row rather than
	 * stacking on them: one mode at a time, and nothing left on screen that
	 * contradicts what is listed under it.
	 *
	 * Held in the URL and not in a local flag, because it is a tab of the bottom
	 * bar: the bar has to be able to light it up, and the back button has to
	 * leave it. Same pathname as the list, so the screen is never rebuilt and
	 * the loaded titles are never refetched.
	 */
	let searching = $derived(page.url?.searchParams.has("search") ?? false);
	let query = $state("");
	let searchEl = $state<HTMLInputElement | undefined>(undefined);

	function readSort(): Sort {
		// No SSR under (app), so localStorage is always there.
		const v = localStorage.getItem(SORT_KEY);
		return SORT_ORDER.includes(v as Sort) ? (v as Sort) : DEFAULT_SORT;
	}

	function pickSort(v: Sort) {
		sort = v;
		localStorage.setItem(SORT_KEY, v);
		sheet = null;
	}

	/**
	 * People are searched on tmdb, not in the list: nobody is "in" a list. The
	 * list results come first - that is what this tab is for - and the people
	 * found for the same words follow, so "nolan" also leads to the man.
	 */
	let people = $state<Media[]>([]);
	let peopleBusy = $state(false);
	let peopleTimer: ReturnType<typeof setTimeout> | undefined;
	let peopleController: AbortController | undefined;

	$effect(() => {
		const q = searching ? query.trim() : "";
		clearTimeout(peopleTimer);
		peopleController?.abort();
		if (q.length < 2) {
			people = [];
			peopleBusy = false;
			return;
		}
		peopleBusy = true;
		peopleTimer = setTimeout(() => void searchPeople(q), 350);
	});

	async function searchPeople(q: string) {
		peopleController = new AbortController();
		try {
			const r = await req.get<PaginationResponse<Media, unknown>>(`/search`, {
				params: { type: "person", query: q, page: 1 },
				signal: peopleController.signal,
			});
			people = (r?.results ?? [])
				.filter((m) => m.type === MediaTypeE.tmdbPerson && m.ids?.tmdb)
				.slice(0, 12);
			peopleBusy = false;
		} catch (e) {
			if ((e as Error)?.name === "AbortError") return;
			console.error("m: people search failed", e);
			people = [];
			peopleBusy = false;
		}
	}

	function closeSearch() {
		goto(resolve("/m"));
	}

	$effect(() => {
		if (!searching) {
			// Cleared on the way out, so the next visit starts blank rather than
			// on whatever was last looked for.
			query = "";
			return;
		}
		// The field only exists once the header has swapped over.
		void tick().then(() => searchEl?.focus());
	});

	/** Accent- and case-insensitive, so "etoile" finds "L'Etoile". The combining
	    marks are matched by range rather than by \p{Diacritic}: same result
	    here, without needing unicode property escapes. */
	function fold(s: string): string {
		return s
			.normalize("NFD")
			.replace(/[\u0300-\u036f]/g, "")
			.toLowerCase();
	}

	/** Missing or unparseable dates give 0, which sinks them to the bottom of
	    every descending sort rather than scattering them through it. */
	function time(iso: string | undefined): number {
		if (!iso) return 0;
		const t = new Date(iso).getTime();
		return isNaN(t) ? 0 : t;
	}

	function byName(a: Media, b: Media): number {
		return (a.name ?? "").localeCompare(b.name ?? "", locale());
	}

	/** Name is the tiebreak of every sort, so the undated block at the bottom
	    stays readable instead of landing in request order.
	    The mode is a parameter, not a read of `sort`: see `shown`. */
	function compare(a: Media, b: Media, mode: Sort): number {
		let r = 0;
		if (mode === "added") {
			r = time(b.watched?.createdAt) - time(a.watched?.createdAt);
		} else if (mode === "changed") {
			r = time(b.watched?.updatedAt) - time(a.watched?.updatedAt);
		} else if (mode === "release") {
			r = time(b.releaseDate) - time(a.releaseDate);
		}
		return r !== 0 ? r : byName(a, b);
	}
	// Items being marked, so the button cannot be tapped twice.
	let busy = $state<Record<number, boolean>>({});
	let info = $state<Record<number, Info>>({});
	// `updatedAt` each replayed answer was computed from, to spot the ones the
	// user has invalidated since. Not reactive: only read once, on load.
	let stamp: Record<number, string> = {};
	// Not reactive on purpose: these only guard against doing the work twice.
	const requested = new Set<number>();
	const titled = new Set<string>();
	const syncing = new Set<number>();

	// Derived, not const: t() reads the user language from the store, which is
	// not populated yet when this module runs.
	let labels = $derived<Record<View, string>>({
		toWatch: t("m.list.toWatch"),
		upToDate: t("m.list.upToDate"),
		WATCHING: t("status.watching"),
		PLANNED: t("status.planned"),
		FINISHED: t("status.finished"),
		HOLD: t("status.hold"),
		DROPPED: t("status.dropped"),
	});

	function labelOf(v: View): string {
		return kind === "movie" && v === "FINISHED" ? t("m.list.seen") : labels[v];
	}

	/** Views that are a plain Watcharr status: nothing to resolve, just filter. */
	function isStatusView(v: View): boolean {
		return STATUS_VIEWS.includes(v);
	}

	/** The chips above do not survive the tab, so the view falls back to the
	    one the new tab opens on rather than to an empty screen. */
	function switchKind(k: Kind) {
		if (k === kind) return;
		kind = k;
		view = PRIMARY[k][0];
		sheet = null;
	}

	/** The watched list is paginated; this view wants it whole. */
	async function loadAll() {
		loading = true;
		loadError = false;
		try {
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
			// Both assignments run in the same synchronous block on purpose: a
			// row whose remembered answer is dropped must never be painted with
			// it first.
			const stale: number[] = [];
			for (const m of all) {
				const w = m.watched;
				if (!w) continue;
				const s = stamp[w.id];
				// A new `updatedAt` means the user ticked something elsewhere:
				// the remembered answer is not old, it is WRONG - and replaying
				// it would offer an episode already watched.
				if (s !== undefined && s !== w.updatedAt) stale.push(w.id);
			}
			if (stale.length > 0) {
				const kept = { ...info };
				for (const id of stale) delete kept[id];
				info = kept;
			}
			items = all;
		} catch (e) {
			console.error("m: loadAll failed", e);
			loadError = true;
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		// Replay before anything is fetched: every row must render in its final
		// tab straight away. Without this they all land in "À voir" and leave
		// one by one as the answers arrive, which is the whole point of the
		// remembered answers.
		const cached = loadProgress();
		info = cached.info;
		stamp = cached.stamp;
		for (const [id, i] of Object.entries(cached.info)) {
			// The episode title came with it, so do not ask for it again.
			if (i.next && i.nextTitle) {
				titled.add(`${id}:${i.next.season}:${i.next.episode}`);
			}
		}
		void loadAll();
	});

	/** Shows asked about in one request. The server caps it at 300 anyway. */
	const BATCH = 100;

	/**
	 * Fold one digest entry into the row it belongs to.
	 *
	 * The reasoning stays here rather than on the server: `progress.ts` is
	 * shared with the show page, and a show cannot be up to date on one screen
	 * and behind on the other.
	 */
	function apply(media: Media, details: Media) {
		const w = media.watched;
		if (!w) return;
		let next = describe(buildRaw(details), computeNext(details));
		const prev = info[w.id];
		// Carry the episode title over when the episode itself has not moved:
		// it costs a request of its own, and a replayed row already has it.
		if (
			prev?.nextTitle &&
			prev.next &&
			next.next &&
			prev.next.season === next.next.season &&
			prev.next.episode === next.next.episode
		) {
			next = { ...next, nextTitle: prev.nextTitle, nextAired: prev.nextAired };
		}
		info = { ...info, [w.id]: next };
		rememberProgress(w.id, w.updatedAt, next);
		void sync(media);
	}

	/** Let a show be retried rather than freezing it on a wrong answer. */
	function fail(media: Media) {
		const w = media.watched;
		if (!w) return;
		requested.delete(w.id);
		// A remembered answer is kept: it is old, not wrong. Only a row with
		// nothing to show falls back to the dash.
		if (!info[w.id] || info[w.id].state === "loading") {
			info = { ...info, [w.id]: { ...LOADING, state: "error" } };
		}
	}

	/**
	 * Second call, only for shows that actually have something to watch: the
	 * season details carry the episode title and its air date. Shows that are up
	 * to date never pay for it.
	 */
	async function fetchTitle(media: Media) {
		const tmdbId = media.ids?.tmdb;
		const w = media.watched;
		if (!tmdbId || !w) return;
		const i = info[w.id];
		const n = i?.next;
		if (!n) return;
		const key = `${w.id}:${n.season}:${n.episode}`;
		if (titled.has(key)) return;
		titled.add(key);
		try {
			const sd = await req.get<TMDBSeasonDetails>(
				`/content/tv/${tmdbId}/season/${n.season}`,
			);
			const ep = sd?.episodes?.find((e) => e.episode_number === n.episode);
			if (!ep) return;
			const cur = info[w.id];
			// The user may have marked something while this was in flight.
			if (cur?.next?.season !== n.season || cur?.next?.episode !== n.episode) {
				return;
			}
			const withTitle = {
				...cur,
				nextTitle: ep.name,
				nextAired: ep.air_date,
			};
			info = { ...info, [w.id]: withTitle };
			rememberProgress(w.id, w.updatedAt, withTitle);
		} catch (e) {
			console.error("m: resolving episode title failed", e);
		}
	}

	/**
	 * Write the status the facts call for. BOTH WAYS: a show that gains a season
	 * has to come back out of "Terminé" on its own, otherwise that status is a
	 * dead end - which is exactly how an import stranded four shows and a button
	 * stranded two more.
	 *
	 * Hold and dropped are never touched: they are the user's intent, and no
	 * number of watched episodes contradicts them.
	 */
	async function sync(media: Media) {
		const w = media.watched;
		if (!w) return;
		const i = info[w.id];
		if (!i?.raw || i.state !== "ready") return;
		if (i.next) void fetchTitle(media);
		if (intentOf(w.status) !== "active") return;
		const want = derivedStatus(i, w.status);
		if (want === w.status || syncing.has(w.id)) return;
		syncing.add(w.id);
		try {
			await req.put(`/watched/${w.id}`, { status: want });
			w.status = want;
			items = [...items];
		} catch (e) {
			console.error("m: status sync failed", e);
			syncing.delete(w.id);
		}
	}

	/**
	 * Resolve a whole wave in ONE request.
	 *
	 * The watched list carries no per-season episode count and no air dates, so
	 * the facts have to be fetched - but asking for the full tv details of each
	 * show meant one round trip per show, every one of them carrying similar
	 * shows, trailers and keywords this screen never reads.
	 */
	async function resolveAll(list: Media[]) {
		// Several rows can point at the same show (a duplicate import), so the
		// id is asked for once and the answer fans back out to all of them.
		const byTmdb = new Map<number, Media[]>();
		for (const m of list) {
			if (getContentTypeFromMedia(m) !== "tv") continue;
			const tmdbId = m.ids?.tmdb;
			const w = m.watched;
			if (!tmdbId || !w || requested.has(w.id)) continue;
			requested.add(w.id);
			// Only where nothing is remembered: a replayed row must not flash
			// back to "…" while it is being checked.
			if (!info[w.id]) info = { ...info, [w.id]: LOADING };
			const same = byTmdb.get(tmdbId);
			if (same) same.push(m);
			else byTmdb.set(tmdbId, [m]);
		}
		const ids = [...byTmdb.keys()];
		for (let i = 0; i < ids.length; i += BATCH) {
			const chunk = ids.slice(i, i + BATCH);
			try {
				const digest = await req.post<Media[]>("/content/tv/progress", {
					ids: chunk,
				});
				const answered = new Set<number>();
				for (const d of digest ?? []) {
					const tmdbId = d.ids?.tmdb;
					if (!tmdbId) continue;
					answered.add(tmdbId);
					for (const m of byTmdb.get(tmdbId) ?? []) apply(m, d);
				}
				// The server leaves out a show tmdb refused rather than faking
				// it, so anything missing from the answer is a failure.
				for (const tmdbId of chunk) {
					if (answered.has(tmdbId)) continue;
					for (const m of byTmdb.get(tmdbId) ?? []) fail(m);
				}
			} catch (e) {
				console.error("m: resolving shows failed", e);
				for (const tmdbId of chunk) {
					for (const m of byTmdb.get(tmdbId) ?? []) fail(m);
				}
			}
		}
	}

	// Every WATCHING show must be resolved before it can be sorted into "À voir"
	// or "À jour", whichever tab is on screen.
	let watching = $derived(
		items.filter((m) => m.watched?.status === "WATCHING"),
	);

	// Second wave: planned and finished shows are resolved too, or nothing would
	// ever bring back a show that has gained a season. Deliberately AFTER the
	// first wave - the screen is usable before these land, and they change
	// nothing in the common case.
	let settled = $derived(
		items.filter(
			(m) =>
				m.watched?.status === "PLANNED" || m.watched?.status === "FINISHED",
		),
	);

	$effect(() => {
		const first = watching;
		const second = settled;
		// Deferred: resolve() reads `info` synchronously, and a read inside the
		// effect body would register as a dependency of the effect that writes it.
		queueMicrotask(async () => {
			await resolveAll(first);
			await resolveAll(second);
		});
	});

	function infoOf(media: Media): Info | undefined {
		const id = media.watched?.id;
		return id === undefined ? undefined : info[id];
	}

	/**
	 * One predicate for the list AND the counters. Two copies of this rule would
	 * drift, and a tab whose number disagrees with its own content is worse than
	 * no number at all.
	 */
	function inView(m: Media, v: View): boolean {
		const st = m.watched?.status;
		if (isStatusView(v)) return st === v;
		if (st !== "WATCHING") return false;
		if (getContentTypeFromMedia(m) !== "tv") return v === "toWatch";
		const i = infoOf(m);
		// Still resolving: keep it under "À voir" rather than hiding it.
		if (!i || i.state !== "ready") return v === "toWatch";
		return v === "upToDate" ? i.upToDate : !i.upToDate;
	}

	// The tab applies before anything else, counters included: a number that
	// ignored it would contradict the list right under it.
	let typed = $derived(
		items.filter((m) => getContentTypeFromMedia(m) === kind),
	);

	// Counted over the whole list on purpose: a tab announcing how much it holds
	// is the only thing on screen that does not depend on the current tab.
	let kindCounts = $derived.by(() => {
		const c = { tv: 0, movie: 0 };
		for (const m of items) {
			const k = getContentTypeFromMedia(m);
			if (k === "tv" || k === "movie") c[k]++;
		}
		return c;
	});

	let shown = $derived.by(() => {
		// Read here, outside the comparator: .sort() never calls it on a list of
		// one, so a dependency taken inside would go missing exactly there - the
		// list would then keep the previous order until it grew again.
		const mode = sort;
		return typed
			.filter((m) => inView(m, view))
			.sort((a, b) => compare(a, b, mode));
	});

	let needle = $derived(fold(query.trim()));

	/** The whole list, whatever the tab or the view - see `searching`. Games are
	    left out as they are everywhere else here: the rows cannot draw one. */
	let found = $derived.by(() => {
		if (!needle) return [];
		// Read outside the comparator, same reason as `shown`.
		const mode = sort;
		return items
			.filter((m) => {
				const k = getContentTypeFromMedia(m);
				return (
					(k === "tv" || k === "movie") && fold(m.name ?? "").includes(needle)
				);
			})
			.sort((a, b) => compare(a, b, mode));
	});

	/** What the rows actually draw, in either mode. */
	let listed = $derived(searching ? found : shown);

	/** The sheet's own contents, which is what the "Plus" button stands for. */
	let inSheet = $derived(SECONDARY[kind].includes(view));

	let counts = $derived.by(() => {
		const c = {} as Record<View, number>;
		for (const v of [...PRIMARY[kind], ...SECONDARY[kind]]) {
			c[v] = typed.filter((m) => inView(m, v)).length;
		}
		return c;
	});

	function shortDate(iso: string | undefined): string {
		if (!iso) return "";
		const d = new Date(iso);
		if (isNaN(d.getTime())) return "";
		const now = new Date();
		return d.toLocaleDateString(locale(), {
			day: "numeric",
			month: "long",
			year: d.getFullYear() === now.getFullYear() ? undefined : "numeric",
		});
	}

	/** `labelOf` reads the current tab, which a search does not have. */
	function statusName(media: Media, st: string): string {
		if (st === "FINISHED" && getContentTypeFromMedia(media) === "movie") {
			return t("m.list.seen");
		}
		return labels[st as View] ?? "";
	}

	/**
	 * Second line: the episode to watch, or why there is none.
	 *
	 * A search result cannot borrow the current view - it may come from any of
	 * them. And a paused or dropped show is never resolved, so it would sit on
	 * "…" for ever; those wear their status instead.
	 */
	function line(media: Media): string {
		if (searching) {
			const st = media.watched?.status;
			if (st !== "WATCHING") return st ? statusName(media, st) : "";
		} else if (isStatusView(view)) {
			const w = media.watched?.watchingSeason;
			return w ? t("m.list.seenUpTo", { season: w }) : "";
		}
		const i = infoOf(media);
		if (!i || i.state === "loading") return "…";
		if (i.state === "error") return "—";
		if (i.next) {
			const num = `S${i.next.season}E${i.next.episode}`;
			return i.nextTitle ? `${num} — ${i.nextTitle}` : num;
		}
		return i.covered ? t("m.list.allSeen") : t("m.list.upToDate");
	}

	/** Third line: air dates, which is the whole point of the two tabs. */
	function aired(media: Media): string {
		const i = infoOf(media);
		if (!i || i.state !== "ready") return "";
		if (i.next) {
			const d = shortDate(i.nextAired);
			return d ? t("m.list.airedOn", { date: d }) : "";
		}
		const d = shortDate(i.raw?.nextAirDate);
		const ep = i.raw?.nextAirEpisode;
		if (d) {
			return ep
				? t("m.list.epOn", { ep: `S${ep.season}E${ep.episode}`, date: d })
				: t("m.list.nextOn", { date: d });
		}
		if (i.covered && i.raw?.ended) return t("m.list.showEnded");
		return t("m.list.noDate");
	}

	async function markNext(media: Media) {
		const w = media.watched;
		if (!w || busy[w.id]) return;
		const i = info[w.id];
		const n = i?.next;
		if (!i?.raw || !n) return;
		busy = { ...busy, [w.id]: true };
		try {
			await updateWatchedEpisode(w, n.season, n.episode, {
				status: "FINISHED",
			});
			const raw: Raw = {
				...i.raw,
				epDone: new Set(i.raw.epDone).add(`${n.season}:${n.episode}`),
			};
			const marked = describe(raw, from(raw.seasons, n.season, n.episode + 1));
			info = { ...info, [w.id]: marked };
			// Remembered with the `updatedAt` we still hold, which the server has
			// just bumped: the next load will find it stale and refetch this one
			// row. That is on purpose - a tick must never be replayed as fact.
			rememberProgress(w.id, w.updatedAt, marked);
			void sync(media);
		} catch (e) {
			console.error("m: markNext failed", e);
			notify({ type: "error", text: t("m.list.markFailed") });
		} finally {
			busy = { ...busy, [w.id]: false };
		}
	}

	/** Whether a row offers its "vu" button. Outside a search the current view
	    answers that; a search has no view, so the row's own facts do. */
	function canMark(media: Media, i: Info | undefined): boolean {
		if (getContentTypeFromMedia(media) !== "tv") return false;
		if (searching) return media.watched?.status === "WATCHING" && !!i?.next;
		return view === "toWatch" && (!i || i.state === "loading" || !!i.next);
	}

	function open(media: Media) {
		const tmdbId = media.ids?.tmdb;
		if (!tmdbId) return;
		const kind = getContentTypeFromMedia(media);
		if (kind === "tv") {
			goto(`/m/tv/${tmdbId}`);
		} else if (kind === "movie") {
			goto(`/m/movie/${tmdbId}`);
		}
	}
</script>

<svelte:head><title>{t("m.list.title")}</title></svelte:head>

<div class="m">
	{#if searching}
		<div class="searchbar">
			<span class="mag" aria-hidden="true"><Icon i="search" wh={16} /></span>
			<input
				bind:this={searchEl}
				type="search"
				bind:value={query}
				onkeydown={(e) => e.key === "Escape" && closeSearch()}
				placeholder={t("m.list.searchPlaceholder")}
				aria-label={t("m.list.searchLabel")}
				autocomplete="off"
			/>
			<button
				class="plain close"
				aria-label={t("m.list.closeSearch")}
				onclick={closeSearch}>✕</button
			>
		</div>

		{#if needle}
			<!-- Spelled out because the tabs are gone: without them nothing on
			     screen says how wide this looked. -->
			<p class="scope">
				{t(found.length > 1 ? "m.list.resultsMany" : "m.list.resultsOne", {
					n: found.length,
				})}
			</p>
		{/if}
	{:else}
		<!-- First and centred: it governs everything under it, the chip row
		     included - that row is not the same set from one tab to the other. -->
		<div class="tabs">
			<button
				class="plain tab"
				class:active={kind === "tv"}
				onclick={() => switchKind("tv")}
				>{t("m.list.shows")} <span class="n">{kindCounts.tv}</span></button
			>
			<button
				class="plain tab"
				class:active={kind === "movie"}
				onclick={() => switchKind("movie")}
				>{t("m.list.movies")} <span class="n">{kindCounts.movie}</span></button
			>
		</div>

		<div class="filters">
			{#each PRIMARY[kind] as v (v)}
				<button
					class="plain chip"
					class:active={view === v}
					onclick={() => (view = v)}
					>{labelOf(v)} <span class="n">{counts[v]}</span></button
				>
			{/each}

			<!-- The current view is never hidden: when it is one of the statuses in
			     the sheet, the button wears its name instead of "Plus". -->
			<button
				class="plain chip"
				class:active={inSheet}
				aria-haspopup="menu"
				aria-expanded={sheet === "views"}
				onclick={() => (sheet = "views")}
			>
				{#if inSheet}
					{labelOf(view)} <span class="n">{counts[view]}</span>
				{:else}
					{t("m.list.more")}
				{/if}
				<span class="caret">▾</span>
			</button>

			<!-- Pushed to the far end: it does not choose WHAT is listed, only the
			     order, so it must not read as one more chip in the row. -->
			<button
				class="plain sort-btn"
				class:active={sort !== DEFAULT_SORT}
				aria-haspopup="menu"
				aria-expanded={sheet === "sort"}
				aria-label={t("m.list.sortBy", { sort: t(SORT_LABELS[sort]) })}
				title={t("m.list.sortBy", { sort: t(SORT_LABELS[sort]) })}
				onclick={() => (sheet = "sort")}
			>
				⇅
			</button>
		</div>
	{/if}

	{#if sheet}
		<button
			class="plain sheet-back"
			aria-label={t("m.detail.close")}
			onclick={() => (sheet = null)}
		></button>
		<div class="sheet">
			{#if sheet === "views"}
				{#each SECONDARY[kind] as v (v)}
					<button
						class="plain sheet-row"
						class:active={view === v}
						onclick={() => {
							view = v;
							sheet = null;
						}}
					>
						<span>{labelOf(v)}</span>
						<span class="n">{counts[v]}</span>
					</button>
				{/each}
			{:else}
				{#each SORT_ORDER as v (v)}
					<button
						class="plain sheet-row"
						class:active={sort === v}
						onclick={() => pickSort(v)}
					>
						<span>{t(SORT_LABELS[v])}</span>
					</button>
				{/each}
			{/if}
		</div>
	{/if}

	{#if loading}
		<p class="msg">{t("m.common.loading")}</p>
	{:else if loadError}
		<p class="msg">{t("m.list.loadFailed")}</p>
	{:else if searching && !needle}
		<p class="msg">
			{t("m.list.searchAmong", { n: kindCounts.tv + kindCounts.movie })}
		</p>
	{:else if listed.length <= 0}
		<p class="msg">{searching ? t("m.list.noMatch") : t("m.list.nothing")}</p>
	{:else}
		<ul class="rows">
			{#each listed as media (media.watched?.id ?? media.ids?.tmdb)}
				{@const isTv = getContentTypeFromMedia(media) === "tv"}
				{@const i = infoOf(media)}
				{@const progress =
					i && i.airedTotal > 0
						? Math.round(((i.airedTotal - i.behind) / i.airedTotal) * 100)
						: 0}
				<li class="row">
					<button
						class="plain poster"
						onclick={() => open(media)}
						aria-label={media.name}
					>
						{#if media.extPosterPath}
							<img
								src={"https://image.tmdb.org/t/p/w200" + media.extPosterPath}
								alt=""
							/>
						{:else}
							<span class="no-poster">?</span>
						{/if}
					</button>

					<button class="plain info" onclick={() => open(media)}>
						<span class="name">{media.name}</span>
						{#if isTv}
							<span class="sub">{line(media)}</span>
							{@const air = aired(media)}
							{#if air}<span class="air">{air}</span>{/if}
							{#if i?.state === "ready" && i.airedTotal > 0}
								<span class="track" aria-hidden="true">
									<span class="fill" style="width: {progress}%"></span>
								</span>
								{#if i.behind > 1}
									<span class="behind"
										>{t("m.list.behind", { n: i.behind })}</span
									>
								{/if}
							{/if}
						{:else if media.releaseDate}
							<span class="sub"
								>{new Date(media.releaseDate).getFullYear()}</span
							>
						{/if}
					</button>

					<!-- No button unless there is an AIRED episode left to watch. -->
					{#if canMark(media, i)}
						{@const label = i?.next
							? t("m.list.markEp", {
									ep: `S${i.next.season}E${i.next.episode}`,
								})
							: t("m.list.markNext")}
						<button
							class="plain next"
							disabled={!i?.next || !!busy[media.watched?.id ?? -1]}
							onclick={() => markNext(media)}
							aria-label={label}
							title={label}
						>
							<span class="tick"
								>{busy[media.watched?.id ?? -1] ? "…" : "✓"}</span
							>
							<span class="legend">{t("m.list.markShort")}</span>
						</button>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if searching && query.trim().length >= 2 && (people.length > 0 || peopleBusy)}
		<h2 class="norm people-h">{t("m.list.people")}</h2>
		{#if people.length <= 0}
			<p class="msg">{t("m.list.searching")}</p>
		{:else}
			<ul class="people">
				{#each people as p (p.ids.tmdb)}
					<li>
						<a href={resolve(`/m/person/${p.ids.tmdb}` as "/")}>
							{#if p.extPosterPath}
								<img
									src={`https://image.tmdb.org/t/p/w185${p.extPosterPath}`}
									alt=""
									loading="lazy"
								/>
							{:else}
								<span class="noface">{(p.name ?? "?").charAt(0)}</span>
							{/if}
							<span class="pname">{p.name}</span>
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</div>

<style lang="scss">
	.people-h {
		font-size: 15px;
		margin: 10px 0 0;
		opacity: 0.75;
	}

	/* One row that scrolls sideways: people are a detour from this tab, they
	   should not push the list results off the screen. */
	.people {
		list-style: none;
		margin: 0;
		padding: 0 0 6px;
		display: flex;
		gap: 12px;
		overflow-x: auto;
		scrollbar-width: thin;

		li {
			flex: 0 0 auto;
			width: 84px;
		}

		a {
			display: flex;
			flex-flow: column;
			align-items: center;
			gap: 6px;
			color: $text-color;
			text-decoration: none;
		}

		img,
		.noface {
			width: 72px;
			height: 72px;
			border-radius: 50%;
			object-fit: cover;
			background-color: $accent-color;
		}

		.noface {
			display: grid;
			place-items: center;
			font-size: 26px;
			font-weight: bold;
		}

		.pname {
			font-size: 13px;
			text-align: center;
			line-height: 1.2;
			display: -webkit-box;
			line-clamp: 2;
			-webkit-line-clamp: 2;
			-webkit-box-orient: vertical;
			overflow: hidden;
		}
	}
	.m {
		display: flex;
		flex-flow: column;
		gap: 10px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	.filters {
		display: flex;
		gap: 8px;
		flex-wrap: wrap;
		align-items: center;
	}

	.tabs {
		display: flex;
		/* Centred, not stretched: two targets half a screen wide read as a
		   split screen rather than as a choice. The hairline stays full width
		   - it is the line the whole header sits on. */
		justify-content: center;
		gap: 10px;
		border-bottom: 1px solid rgba(128, 128, 128, 0.35);
	}

	.tab {
		padding: 9px 22px 8px;
		border: none;
		/* On the container line, not above it. */
		border-bottom: 2px solid transparent;
		margin-bottom: -1px;
		background-color: transparent;
		color: $text-color;
		font-size: 15px;
		font-weight: bold;
		opacity: 0.55;
		cursor: pointer;

		&.active {
			opacity: 1;
			border-bottom-color: $text-color;
		}
	}

	.n {
		opacity: 0.6;
		font-weight: normal;
		margin-left: 2px;
	}

	.caret {
		margin-left: 3px;
		font-size: 11px;
	}

	// Full-screen catcher behind the sheet. A button and not a div, so closing
	// by tapping outside is reachable without a pointer.
	.sheet-back {
		position: fixed;
		inset: 0;
		border: none;
		background-color: rgba(0, 0, 0, 0.55);
		z-index: 60;
		cursor: pointer;
	}

	.sheet {
		position: fixed;
		left: 0;
		right: 0;
		bottom: 0;
		z-index: 61;
		display: flex;
		flex-flow: column;
		gap: 2px;
		padding: 10px 10px calc(10px + env(safe-area-inset-bottom));
		background-color: $accent-color;
		border-radius: 14px 14px 0 0;
		box-shadow: 0 -4px 20px rgba(0, 0, 0, 0.45);
	}

	.sheet-row {
		display: flex;
		justify-content: space-between;
		align-items: center;
		width: 100%;
		padding: 13px 10px;
		border: none;
		border-radius: 9px;
		background-color: transparent;
		color: $text-color;
		font-size: 16px;
		font-weight: bold;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;

			.n {
				opacity: 0.75;
			}
		}
	}

	/* Round, borderless and pushed right: everything the chips are not, because
	   it does not belong to the same choice. */
	.sort-btn {
		margin-left: auto;
		width: 34px;
		height: 34px;
		flex: none;
		border: none;
		border-radius: 50%;
		background-color: transparent;
		color: $text-color;
		font-size: 17px;
		line-height: 1;
		opacity: 0.65;
		cursor: pointer;

		&.active {
			opacity: 1;
			background-color: $text-color;
			color: $bg-color;
		}
	}

	/* Deliberately the same field as the add screen: one search box in the app,
	   even though one searches the list and the other tmdb. */
	.searchbar {
		display: flex;
		align-items: center;
		gap: 8px;
		background-color: $accent-color;
		border-radius: 10px;
		padding: 0 6px 0 12px;

		.mag {
			display: flex;
			align-items: center;
			/* The svg carries no fill of its own. */
			fill: $text-color;
			opacity: 0.7;
		}

		input {
			flex: 1;
			min-width: 0;
			border: none;
			background-color: transparent;
			color: $text-color;
			/* 16px keeps iOS from zooming the page on focus. */
			font-size: 16px;
			padding: 13px 0;
			outline: none;
		}

		.close {
			flex: none;
			width: 34px;
			height: 34px;
			border: none;
			border-radius: 50%;
			background-color: transparent;
			color: $text-color;
			font-size: 15px;
			line-height: 1;
			opacity: 0.7;
			cursor: pointer;
		}
	}

	.scope {
		margin: 0;
		font-size: 13px;
		opacity: 0.7;
	}

	.chip {
		border: 1px solid $text-color;
		background-color: transparent;
		color: $text-color;
		border-radius: 20px;
		padding: 7px 14px;
		font-size: 15px;
		font-weight: bold;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}
	}

	.msg {
		text-align: center;
		opacity: 0.7;
		margin-top: 30px;
	}

	.rows {
		display: flex;
		flex-flow: column;
		gap: 8px;
		list-style: none;
		padding: 0;
		margin: 0;
	}

	.row {
		display: flex;
		align-items: center;
		gap: 10px;
		background-color: $accent-color;
		border-radius: 10px;
		overflow: hidden;
	}

	.poster {
		flex-shrink: 0;
		width: 52px;
		height: 82px;
		padding: 0;
		border: none;
		background-color: $accent-color;
		cursor: pointer;

		img {
			width: 100%;
			height: 100%;
			object-fit: cover;
			display: block;
		}

		.no-poster {
			display: flex;
			align-items: center;
			justify-content: center;
			width: 100%;
			height: 100%;
			opacity: 0.5;
		}
	}

	.info {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-flow: column;
		align-items: flex-start;
		gap: 3px;
		padding: 6px 0;
		border: none;
		background-color: transparent;
		color: $text-color;
		text-align: left;
		cursor: pointer;

		.name {
			font-weight: bold;
			font-size: 15px;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
			max-width: 100%;
		}

		.sub {
			font-size: 13px;
			opacity: 0.85;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
			max-width: 100%;
		}

		.air {
			font-size: 12px;
			opacity: 0.6;
		}

		.behind {
			font-size: 12px;
			opacity: 0.6;
		}

		.track {
			display: block;
			width: 100%;
			max-width: 160px;
			height: 3px;
			margin-top: 2px;
			border-radius: 2px;
			background-color: rgba(127, 127, 127, 0.35);

			.fill {
				display: block;
				height: 100%;
				border-radius: 2px;
				background-color: #f0c040;
			}
		}
	}

	.next {
		flex-shrink: 0;
		display: flex;
		flex-flow: column;
		align-items: center;
		justify-content: center;
		width: 56px;
		height: 56px;
		padding: 0;
		margin-right: 8px;
		border-radius: 50%;
		border: 1px solid $text-color;
		background-color: transparent;
		color: $text-color;
		cursor: pointer;

		.tick {
			font-size: 20px;
			line-height: 1;
		}

		.legend {
			font-size: 11px;
			font-weight: bold;
			text-transform: uppercase;
			line-height: 1.2;
		}

		&:disabled {
			opacity: 0.4;
			cursor: default;
		}
	}

	/* Mobile first: everything above is the phone layout. The width a desktop
	   adds is spent on columns and on bigger posters, never on stretching one
	   column across the screen. */
	@media (min-width: 700px) {
		.m {
			padding: 16px;
			gap: 14px;
		}

		.rows {
			display: grid;
			grid-template-columns: repeat(auto-fill, minmax(340px, 1fr));
			gap: 10px;
		}

		.poster {
			width: 64px;
			height: 100px;
		}

		.info .track {
			max-width: 220px;
		}

		/* A sheet climbing from the bottom edge is a phone gesture. With a
		   pointer it is a dialog, so it is centred. */
		.sheet {
			left: 50%;
			right: auto;
			bottom: auto;
			top: 50%;
			transform: translate(-50%, -50%);
			width: min(420px, calc(100% - 32px));
			padding: 12px;
			border-radius: 14px;
			box-shadow: 0 10px 40px rgba(0, 0, 0, 0.5);
		}
	}

	@media (min-width: 1150px) {
		.m {
			max-width: 1180px;
		}
	}

	@media (hover: hover) {
		.row:hover,
		.row:hover .poster {
			/* Not $accent-color-hover: despite the name it is a foreground
			   colour (near black on the light theme), so a row wearing it
			   would lose its text. A neutral veil works on both themes. */
			background-color: rgba(128, 128, 128, 0.35);
		}

		.sort-btn:hover,
		.searchbar .close:hover,
		.chip:hover,
		.tab:hover,
		.sheet-row:hover,
		.next:hover:not(:disabled) {
			opacity: 0.82;
		}
	}
</style>
