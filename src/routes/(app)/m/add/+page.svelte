<script lang="ts">
	import { onMount } from "svelte";
	import { goto } from "$app/navigation";
	import { page } from "$app/state";
	import Icon from "@/lib/Icon.svelte";
	import { req } from "@/lib/util/api";
	import { updateWatched } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import { t, type TranslationKey } from "@/lib/i18n";
	import {
		DiscoverFilter,
		MediaTypeE,
		SearchType,
		getContentTypeFromMedia,
		type Media,
		type PaginationResponse,
		type WatchedStatus,
	} from "@/types";

	/**
	 * Adding never asks where. This screen is where a title ENTERS the list, and
	 * a title one has just found is a title one plans to watch - the five other
	 * statuses all describe something already begun, which is the list's job and
	 * the show page's, not this one's. One tap, and it lands in "Prévu".
	 */
	const ON_ADD: WatchedStatus = "PLANNED";

	/**
	 * Every chip is a (type, filter) pair the server actually answers: `multi`
	 * serves trending and theatres only, a show has no theatre and a film no
	 * upcoming season. Upstream offers the two axes apart and then has to say
	 * "Must select a type first" - an option that means nothing where it is
	 * offered is worse than one that is not there. Flattened, none can be wrong.
	 *
	 * `streaming` is in the enum and in no switch on the server: it answers
	 * "unsupported filter" for every type. It is not offered here.
	 */
	const DISCOVER: {
		id: string;
		label: TranslationKey;
		type: SearchType;
		filter: DiscoverFilter;
	}[] = [
		{
			id: "trending",
			label: "m.add.trending",
			type: SearchType.multi,
			filter: DiscoverFilter.trending,
		},
		{
			id: "movie-popular",
			label: "m.add.moviePopular",
			type: SearchType.movie,
			filter: DiscoverFilter.popular,
		},
		{
			id: "tv-popular",
			label: "m.add.tvPopular",
			type: SearchType.show,
			filter: DiscoverFilter.popular,
		},
		{
			id: "intheatres",
			label: "m.add.inTheatres",
			type: SearchType.movie,
			filter: DiscoverFilter.inTheatres,
		},
		{
			id: "movie-upcoming",
			label: "m.add.movieUpcoming",
			type: SearchType.movie,
			filter: DiscoverFilter.upcoming,
		},
		{
			id: "tv-upcoming",
			label: "m.add.tvUpcoming",
			type: SearchType.show,
			filter: DiscoverFilter.upcoming,
		},
	];

	let query = $state("");
	let results = $state<Media[]>([]);
	let searching = $state(false);
	let searched = $state(false);
	/** The one card being added, so only its own button says so. */
	let adding = $state<number | undefined>(undefined);
	let timer: ReturnType<typeof setTimeout> | undefined;
	let controller: AbortController | undefined;

	/**
	 * The empty state of this screen was blank, and the only way to browse was
	 * the desktop page. Now it is what you see before typing: the same rows, the
	 * same add button, nothing new to learn - and no fifth tab for it.
	 */
	let pick = $state(DISCOVER[0]);
	let browse = $state<Media[]>([]);
	let browsing = $state(false);
	let browseError = $state(false);
	let browsePage = $state(0);
	let browsePages = $state(1);
	let browseController: AbortController | undefined;

	/** Two words is also what fires the search: one condition, one switch. */
	let searchMode = $derived(query.trim().length >= 2);
	let rows = $derived(searchMode ? results : browse);
	let hasMore = $derived(browsePage > 0 && browsePage < browsePages);

	/** Debounced so typing does not fire one request per keystroke. */
	function onInput() {
		if (timer) clearTimeout(timer);
		const q = query.trim();
		if (q.length < 2) {
			results = [];
			searched = false;
			return;
		}
		timer = setTimeout(() => search(q), 350);
	}

	/** Cards are drawn ~115px wide on a phone and ~160px past the breakpoint,
	    so a single width would be upscaled on one of the two. Same reasoning as
	    the show page - and `sizes` has to follow the css if it changes. */
	const POSTER_WIDTHS = [185, 342, 500];

	function posterSrcset(path: string): string {
		return POSTER_WIDTHS.map(
			(w) => `https://image.tmdb.org/t/p/w${w}${path} ${w}w`,
		).join(", ");
	}

	/** Games need a configured provider and people are not added to a list:
	    keep both result sets to what this screen can actually draw. */
	function tracked(m: Media[] | null | undefined, people = false): Media[] {
		return (m ?? []).filter((x) => {
			const k = getContentTypeFromMedia(x);
			return k === "tv" || k === "movie" || (people && isPerson(x));
		});
	}

	/** A search for "nolan" answers the man as well as his films: he leads
	    to his page, and has no "+" since a person is not added to a list. */
	function isPerson(m: Media) {
		return m.type === MediaTypeE.tmdbPerson;
	}

	/**
	 * `reset` starts the chip over; otherwise this appends the next page.
	 * Paging is a button and not an infinite scroll: the tab bar is already
	 * pinned to the bottom of this screen, and a list that grows under a fixed
	 * bar as you reach for it is the one thing worse than one more tap.
	 */
	async function discover(reset: boolean) {
		browseController?.abort();
		browseController = new AbortController();
		browsing = true;
		if (reset) browseError = false;
		const next = reset ? 1 : browsePage + 1;
		try {
			const r = await req.get<PaginationResponse<Media, undefined>>(
				`/discover`,
				{
					params: { type: pick.type, filter: pick.filter, page: next },
					signal: browseController.signal,
				},
			);
			const got = tracked(r?.results);
			// tmdb repeats entries across pages of the same listing, and a
			// duplicate key is a crash, not a cosmetic glitch.
			const seen = new Set<string>();
			browse = (reset ? got : [...browse, ...got]).filter((m) => {
				const k = `${m.type}-${m.ids?.tmdb}`;
				if (seen.has(k)) return false;
				seen.add(k);
				return true;
			});
			browsePage = r?.page ?? next;
			browsePages = r?.totalPages ?? next;
			browseError = false;
		} catch (e) {
			if ((e as Error)?.name === "AbortError") return;
			console.error("m/add: discover failed", e);
			browseError = true;
		} finally {
			browsing = false;
		}
	}

	function pickDiscover(d: (typeof DISCOVER)[number]) {
		if (d.id === pick.id) return;
		pick = d;
		void discover(true);
	}

	function open(media: Media) {
		const tmdbId = media.ids?.tmdb;
		if (!tmdbId) return;
		const kind = getContentTypeFromMedia(media);
		if (isPerson(media)) {
			goto(`/m/person/${tmdbId}`);
		} else if (kind === "tv") {
			goto(`/m/tv/${tmdbId}`);
		} else if (kind === "movie") {
			goto(`/m/movie/${tmdbId}`);
		}
	}

	onMount(() => {
		// The import screen sends a title it could not match here, already typed.
		const q = page.url.searchParams.get("q")?.trim();
		if (q) {
			query = q;
			onInput();
		}
		void discover(true);
	});

	async function search(q: string) {
		controller?.abort();
		controller = new AbortController();
		searching = true;
		try {
			const r = await req.get<PaginationResponse<Media, unknown>>(`/search`, {
				params: { query: q, page: 1 },
				signal: controller.signal,
			});
			results = tracked(r?.results, true);
			searched = true;
		} catch (e) {
			if ((e as Error)?.name === "AbortError") return;
			console.error("m/add: search failed", e);
			notify({ type: "error", text: t("m.add.searchFailed") });
		} finally {
			searching = false;
		}
	}

	async function add(media: Media) {
		const tmdbId = media.ids?.tmdb;
		const kind = getContentTypeFromMedia(media);
		if (!tmdbId || media.watched || (kind !== "tv" && kind !== "movie")) return;
		adding = tmdbId;
		try {
			const w = await updateWatched(media.watched, {
				contentId: tmdbId,
				contentType: kind,
				status: ON_ADD,
			});
			if (w) media.watched = w;
			// The card is read out of whichever list it came from, and only that
			// one holds it - reassigning both would resurrect a stale search.
			if (searchMode) results = [...results];
			else browse = [...browse];
		} catch (e) {
			console.error("m/add: add failed", e);
			notify({ type: "error", text: t("m.add.addFailed") });
		} finally {
			adding = undefined;
		}
	}
</script>

<svelte:head><title>{t("m.add.title")}</title></svelte:head>

<div class="m">
	<div class="searchbar">
		<span class="mag" aria-hidden="true"><Icon i="search" wh={16} /></span>
		<input
			type="search"
			bind:value={query}
			oninput={onInput}
			placeholder={t("m.add.placeholder")}
			autocomplete="off"
		/>
	</div>

	{#if !searchMode}
		<!-- Flat on purpose: see DISCOVER. Two tapped in a row is two requests,
		     which is why switching aborts the one in flight. -->
		<div class="chips">
			{#each DISCOVER as d (d.id)}
				<button
					class="plain chip"
					class:active={pick.id === d.id}
					onclick={() => pickDiscover(d)}>{t(d.label)}</button
				>
			{/each}
		</div>
	{/if}

	{#if searchMode && searching}
		<p class="msg">{t("m.add.searching")}</p>
	{:else if searchMode && searched && results.length <= 0}
		<p class="msg">{t("m.add.noResults")}</p>
	{:else if !searchMode && browse.length <= 0}
		<p class="msg">
			{#if browsing}{t("m.common.loading")}{:else if browseError}{t(
					"m.common.loadFailed",
				)}{:else}{t("m.add.nothing")}{/if}
		</p>
	{:else}
		<ul class="grid">
			<!-- Keyed on the type too: a film and a show can carry the same tmdb
			     id, and "Tendances" lists both. -->
			{#each rows as media (`${media.type}-${media.ids?.tmdb}`)}
				{@const kind = getContentTypeFromMedia(media)}
				{@const tmdbId = media.ids?.tmdb}
				{@const owned = !!media.watched}
				<li class="card">
					<div class="artwrap">
						<button
							class="plain art"
							onclick={() => open(media)}
							aria-label={media.name}
						>
							{#if media.extPosterPath}
								<img
									src={"https://image.tmdb.org/t/p/w342" + media.extPosterPath}
									srcset={posterSrcset(media.extPosterPath)}
									sizes="(min-width: 700px) 160px, 115px"
									alt=""
								/>
							{:else}
								<span class="no-poster">?</span>
							{/if}
						</button>

						<!-- On the artwork and not under it: the caption belongs to the
						     title, this button to the list. Stacked, the second would
						     read as a third line of the first. -->
						{#if !isPerson(media)}
							<button
								class="plain plus"
								class:done={owned}
								disabled={owned || adding === tmdbId}
								aria-label={owned ? t("m.add.owned") : t("m.add.addPlanned")}
								title={owned ? t("m.add.owned") : t("m.add.addPlanned")}
								onclick={() => add(media)}
							>
								{#if owned}✓{:else if adding === tmdbId}…{:else}＋{/if}
							</button>
						{/if}
					</div>

					<button class="plain cap" onclick={() => open(media)}>
						<span class="name">{media.name}</span>
						<span class="sub">
							{isPerson(media)
								? t("m.common.person")
								: kind === "tv"
									? t("m.common.show")
									: t(
											"m.common.movie",
										)}{#if media.releaseDate && !isPerson(media)}
								· {new Date(media.releaseDate).getFullYear()}{/if}
						</span>
					</button>
				</li>
			{/each}
		</ul>

		{#if !searchMode && hasMore}
			<button
				class="plain more"
				disabled={browsing}
				onclick={() => discover(false)}
			>
				{browsing ? t("m.common.loading") : t("m.common.more")}
			</button>
		{/if}

		{#if !searchMode && browseError}
			<p class="msg small">{t("m.add.moreFailed")}</p>
		{/if}
	{/if}
</div>

<style lang="scss">
	.m {
		display: flex;
		flex-flow: column;
		gap: 10px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	.searchbar {
		display: flex;
		align-items: center;
		gap: 8px;
		background-color: $accent-color;
		border-radius: 10px;
		padding: 0 12px;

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
	}

	.msg {
		text-align: center;
		opacity: 0.7;
		margin-top: 30px;

		&.small {
			margin-top: 10px;
			font-size: 13px;
		}
	}

	/* The same chip as the list screen wears for its views: both pick one thing
	   out of a short row, and the app should only teach that shape once. */
	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 7px;
	}

	.more {
		align-self: center;
		margin-top: 4px;
		padding: 10px 26px;
		border: 1px solid $text-color;
		border-radius: 20px;
		background-color: transparent;
		color: $text-color;
		font-weight: bold;
		font-size: 14px;
		cursor: pointer;

		&:disabled {
			opacity: 0.5;
		}
	}

	.grid {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(104px, 1fr));
		gap: 14px 10px;
	}

	.card {
		display: flex;
		flex-flow: column;
		gap: 6px;
		min-width: 0;
	}

	.artwrap {
		position: relative;
		/* Every poster is 2:3, so a card holds its height before its image
		   lands - without it the whole grid jumps as they arrive. */
		aspect-ratio: 2 / 3;
	}

	.art {
		display: block;
		width: 100%;
		height: 100%;
		padding: 0;
		border: none;
		border-radius: 8px;
		background-color: $accent-color;
		overflow: hidden;
		cursor: pointer;

		img {
			display: block;
			width: 100%;
			height: 100%;
			object-fit: cover;
		}
	}

	.no-poster {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 100%;
		height: 100%;
		opacity: 0.5;
	}

	/* Dark disc, light glyph, no theme variable: it sits on artwork and not on
	   the page, so the page's colours say nothing about what is under it. */
	.plus {
		position: absolute;
		right: 5px;
		bottom: 5px;
		width: 30px;
		height: 30px;
		border: none;
		border-radius: 50%;
		background-color: rgba(0, 0, 0, 0.6);
		color: #fff;
		font-size: 15px;
		line-height: 1;
		cursor: pointer;

		/* Green means done, as everywhere else in the app - and it overrides the
		   global :disabled dimming, which would read as "not yet". */
		&.done {
			background-color: $success;
			opacity: 1;
			cursor: default;
		}
	}

	.cap {
		display: flex;
		flex-flow: column;
		align-items: flex-start;
		gap: 2px;
		min-width: 0;
		padding: 0;
		border: none;
		background-color: transparent;
		color: $text-color;
		text-align: left;
		cursor: pointer;

		.name {
			max-width: 100%;
			font-weight: bold;
			font-size: 13px;
			line-height: 1.25;
			/* Two lines then ellipsis: clamped to one, most titles in a grid this
			   narrow are cut; unclamped, the rows go ragged. */
			display: -webkit-box;
			-webkit-line-clamp: 2;
			-webkit-box-orient: vertical;
			overflow: hidden;
		}

		.sub {
			font-size: 12px;
			opacity: 0.7;
		}
	}

	.chip {
		border: 1px solid $text-color;
		background-color: transparent;
		color: $text-color;
		border-radius: 20px;
		padding: 6px 12px;
		font-size: 13px;
		font-weight: bold;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}

		&:disabled {
			opacity: 0.5;
		}
	}

	/* Mobile first: the phone layout is above. */
	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		/* A field as wide as the grid reads as a banner, not as an input. */
		.searchbar {
			max-width: 520px;
		}

		.grid {
			grid-template-columns: repeat(auto-fill, minmax(132px, 1fr));
			gap: 18px 14px;
		}

		.cap .name {
			font-size: 14px;
		}

		.cap .sub {
			font-size: 13px;
		}
	}

	@media (min-width: 1150px) {
		.m {
			max-width: 1180px;
		}
	}

	@media (hover: hover) {
		.art:hover,
		.cap:hover {
			opacity: 0.82;
		}

		.chip:hover:not(:disabled),
		.more:hover:not(:disabled),
		.plus:hover:not(:disabled) {
			opacity: 0.82;
		}
	}
</style>
