<script lang="ts">
	import { onDestroy } from "svelte";
	import { page } from "$app/state";
	import { resolve } from "$app/paths";
	import UserAvatar from "@/lib/img/UserAvatar.svelte";
	import { req, updateWatched } from "@/lib/util/api";
	import { ReqerError } from "@/lib/util/fetch";
	import { notify } from "@/lib/util/notify";
	import { t } from "@/lib/i18n";
	import { store } from "@/store.svelte";
	import {
		getContentTypeFromMedia,
		type Follow,
		type Media,
		type PaginationResponse,
		type PublicUser,
		type WatchedStatus,
	} from "@/types";

	/**
	 * Someone else's list, read only. Nothing here writes to THEIR data: the one
	 * button on a card adds the title to MY list, in "Prévu", exactly like the
	 * add screen - their status is shown, never copied.
	 */

	type Kind = "tv" | "movie";
	type View = "all" | WatchedStatus;

	/** Chip order per tab. Only the non-empty ones are drawn. */
	const ORDER: Record<Kind, WatchedStatus[]> = {
		tv: ["WATCHING", "PLANNED", "FINISHED", "HOLD", "DROPPED"],
		movie: ["FINISHED", "PLANNED", "WATCHING", "HOLD", "DROPPED"],
	};

	function labelOf(k: Kind, s: WatchedStatus): string {
		return k === "movie" && s === "FINISHED"
			? t("m.status.seen")
			: t(`m.status.${s}`);
	}

	const POSTER_WIDTHS = [185, 342, 500];

	function posterSrcset(path: string): string {
		return POSTER_WIDTHS.map(
			(w) => `https://image.tmdb.org/t/p/w${w}${path} ${w}w`,
		).join(", ");
	}

	let id = $derived(Number(page.params.id));
	let username = $derived(page.params.username ?? "");

	let user = $state<PublicUser | undefined>(undefined);
	let items = $state<Media[]>([]);
	let loading = $state(true);
	/** Why the list is not shown, if it is not. */
	let listError = $state<"private" | "failed" | undefined>(undefined);
	/** `${kind}-${tmdbId}` of every title already in MY list. */
	let mine = $state<Set<string>>(new Set());
	let kind = $state<Kind>("tv");
	let view = $state<View>("all");
	/** The one card being added, so only its own button says so. */
	let adding = $state<string | undefined>(undefined);
	let followBusy = $state(false);
	/** Bumped on every (re)load and on destroy: a late answer from the previous
	    profile must not land on this one. */
	let gen = 0;

	let isFollowing = $derived(
		!!store.follows?.some((f) => f.followedUser.id === id),
	);

	function keyOf(m: Media): string | undefined {
		const k = getContentTypeFromMedia(m);
		const t = m.ids?.tmdb;
		if ((k !== "tv" && k !== "movie") || !t) return undefined;
		return `${k}-${t}`;
	}

	function kindOf(m: Media): Kind | undefined {
		const k = getContentTypeFromMedia(m);
		return k === "tv" || k === "movie" ? k : undefined;
	}

	/** Most recently added first. The server is asked for the same order, this
	    only guarantees it across page boundaries. */
	function byAdded(a: Media, b: Media): number {
		const ta = Date.parse(a.watched?.createdAt ?? "") || 0;
		const tb = Date.parse(b.watched?.createdAt ?? "") || 0;
		return tb - ta;
	}

	/** Both lists are paginated; small enough here to be read whole. */
	async function allPages(
		path: string,
		extra: Record<string, string>,
	): Promise<Media[]> {
		const all: Media[] = [];
		let p = 1;
		let totalPages = 1;
		do {
			const r = await req.get<PaginationResponse<Media, undefined>>(path, {
				params: { page: p, ...extra },
			});
			if (!r) break;
			totalPages = r.totalPages ?? 1;
			if (r.results) all.push(...r.results);
			p++;
		} while (p <= totalPages && p < 50);
		return all;
	}

	async function loadTheirs(mygen: number) {
		loading = true;
		listError = undefined;
		items = [];
		try {
			const all = await allPages(
				`/watched/${id}/${encodeURIComponent(username)}`,
				{ sort: "DATEADDED", sortDir: "desc" },
			);
			if (mygen !== gen) return;
			// Games are ignored: no mobile page to open them on.
			items = all.filter((m) => keyOf(m) !== undefined).sort(byAdded);
			// Open on the tab that has something in it.
			const tv = items.some((m) => kindOf(m) === "tv");
			kind = tv || !items.some((m) => kindOf(m) === "movie") ? "tv" : "movie";
			view = "all";
		} catch (e) {
			if (mygen !== gen) return;
			console.error("m/people: list load failed", e);
			// The server answers 403 both for a private list and for an id/name
			// pair that does not exist - which, from here, is the same thing.
			listError =
				e instanceof ReqerError && e.response?.status === 403
					? "private"
					: "failed";
		} finally {
			if (mygen === gen) loading = false;
		}
	}

	async function loadUser(mygen: number) {
		user = undefined;
		try {
			const u = await req.get<PublicUser>(
				`/user/public/${id}/${encodeURIComponent(username)}`,
			);
			if (mygen === gen) user = u;
		} catch (e) {
			// Not fatal: the header falls back to the name in the URL.
			console.error("m/people: user load failed", e);
		}
	}

	/** What I already own. A failure only costs the "Dans ma liste" badges. */
	async function loadMine(mygen: number) {
		try {
			const all = await allPages(`/watched`, {});
			if (mygen !== gen) return;
			const s = new Set<string>();
			for (const m of all) {
				const k = keyOf(m);
				if (k) s.add(k);
			}
			mine = s;
		} catch (e) {
			console.error("m/people: own list load failed", e);
		}
	}

	$effect(() => {
		// Reruns when the params change (one profile to another).
		if (!id || !username) return;
		const mygen = ++gen;
		void loadUser(mygen);
		void loadTheirs(mygen);
		void loadMine(mygen);
	});

	onDestroy(() => {
		gen++;
	});

	let ofKind = $derived(items.filter((m) => kindOf(m) === kind));

	let kindCounts = $derived({
		tv: items.filter((m) => kindOf(m) === "tv").length,
		movie: items.filter((m) => kindOf(m) === "movie").length,
	});

	let statusCounts = $derived.by(() => {
		const c: Record<WatchedStatus, number> = {
			PLANNED: 0,
			WATCHING: 0,
			FINISHED: 0,
			HOLD: 0,
			DROPPED: 0,
		};
		for (const m of ofKind) {
			const s = m.watched?.status;
			if (s && s in c) c[s]++;
		}
		return c;
	});

	let chips = $derived(ORDER[kind].filter((s) => statusCounts[s] > 0));

	let rows = $derived(
		view === "all" ? ofKind : ofKind.filter((m) => m.watched?.status === view),
	);

	function switchKind(k: Kind) {
		if (k === kind) return;
		kind = k;
		view = "all";
	}

	function href(m: Media): string {
		const t = m.ids?.tmdb ?? 0;
		return kindOf(m) === "tv"
			? resolve(`/m/tv/${t}`)
			: resolve(`/m/movie/${t}`);
	}

	function year(m: Media): number | undefined {
		if (!m.releaseDate) return undefined;
		const y = new Date(m.releaseDate).getFullYear();
		// A zero date from the server comes back as year 1.
		return Number.isFinite(y) && y > 1800 ? y : undefined;
	}

	/** Year, and their status while "Tout" mixes them - under a status chip it
	    would only repeat the chip. */
	function subOf(m: Media): string {
		const parts: string[] = [];
		const y = year(m);
		if (y) parts.push(String(y));
		const s = m.watched?.status;
		if (view === "all" && s) parts.push(labelOf(kind, s));
		return parts.join(" · ");
	}

	async function add(m: Media) {
		const k = kindOf(m);
		const tmdb = m.ids?.tmdb;
		const key = keyOf(m);
		if (!k || !tmdb || !key || mine.has(key) || adding) return;
		adding = key;
		try {
			// `undefined` and never `m.watched`: that entry is THEIRS, and passing
			// it would turn this add into an update of their row.
			const w = await updateWatched(undefined, {
				contentId: tmdb,
				contentType: k,
				status: "PLANNED",
			});
			if (w) mine = new Set([...mine, key]);
		} catch (e) {
			console.error("m/people: add failed", e);
			notify({ type: "error", text: t("m.add.addFailed") });
		} finally {
			adding = undefined;
		}
	}

	async function toggleFollow() {
		if (followBusy || !id) return;
		followBusy = true;
		try {
			if (isFollowing) {
				await req.delete(`/follow/${id}`);
				store.follows = store.follows.filter((f) => f.followedUser.id !== id);
			} else {
				const f = await req.post<Follow>(`/follow/${id}`);
				if (!store.follows.some((x) => x.followedUser.id === id)) {
					store.follows = [...store.follows, f];
				}
			}
		} catch (e) {
			console.error("m/people: follow toggle failed", e);
			notify({
				type: "error",
				text: isFollowing
					? t("m.people.unfollowFailed")
					: t("m.people.followFailed"),
			});
		} finally {
			followBusy = false;
		}
	}
</script>

<svelte:head
	><title>{t("m.otherList.title", { name: username })}</title></svelte:head
>

<div class="m">
	<a class="back" href={resolve("/m/people")}>{t("m.otherList.back")}</a>

	<header class="head">
		<!-- Keyed on the user: the avatar reads its image once, at mount. -->
		{#key user?.id}
			<div class="av"><UserAvatar img={user?.avatar} /></div>
		{/key}
		<div class="who">
			<h1 class="norm">{user?.username ?? username}</h1>
			{#if user?.bio}<p class="bio">{user.bio}</p>{/if}
			{#if listError !== "private"}
				<button
					class="plain follow"
					class:on={isFollowing}
					disabled={followBusy}
					onclick={toggleFollow}
				>
					{#if followBusy}…{:else if isFollowing}{t(
							"m.people.unfollow",
						)}{:else}{t("m.people.follow")}{/if}
				</button>
			{/if}
		</div>
	</header>

	{#if loading}
		<p class="msg">{t("m.common.loading")}</p>
	{:else if listError === "private"}
		<p class="msg">{t("m.otherList.private")}</p>
	{:else if listError}
		<p class="msg">{t("m.plex.loadFailed")}</p>
	{:else if items.length <= 0}
		<p class="msg">{t("m.otherList.empty")}</p>
	{:else}
		<div class="tabs">
			<button
				class="plain tab"
				class:active={kind === "tv"}
				onclick={() => switchKind("tv")}
				>{t("m.otherList.shows")} <span class="n">{kindCounts.tv}</span></button
			>
			<button
				class="plain tab"
				class:active={kind === "movie"}
				onclick={() => switchKind("movie")}
				>{t("m.otherList.movies")}
				<span class="n">{kindCounts.movie}</span></button
			>
		</div>

		{#if ofKind.length > 0}
			<div class="chips">
				<button
					class="plain chip"
					class:active={view === "all"}
					onclick={() => (view = "all")}
					>{t("m.otherList.all")} <span class="n">{ofKind.length}</span></button
				>
				{#each chips as s (s)}
					<button
						class="plain chip"
						class:active={view === s}
						onclick={() => (view = s)}
						>{labelOf(kind, s)} <span class="n">{statusCounts[s]}</span></button
					>
				{/each}
			</div>
		{/if}

		{#if rows.length <= 0}
			<p class="msg">
				{kind === "tv" ? t("m.otherList.noShows") : t("m.otherList.noMovies")}
			</p>
		{:else}
			<ul class="grid">
				<!-- Keyed on the type too: a film and a show can share a tmdb id. -->
				{#each rows as m (keyOf(m))}
					{@const key = keyOf(m) ?? ""}
					{@const owned = mine.has(key)}
					<li class="card">
						<div class="artwrap">
							<a class="art" href={href(m)} aria-label={m.name}>
								{#if m.extPosterPath}
									<img
										src={"https://image.tmdb.org/t/p/w342" + m.extPosterPath}
										srcset={posterSrcset(m.extPosterPath)}
										sizes="(min-width: 700px) 160px, 115px"
										alt=""
										loading="lazy"
									/>
								{:else}
									<span class="no-poster">?</span>
								{/if}
							</a>

							{#if owned}
								<span class="mine">{t("m.otherList.inMyList")}</span>
							{:else}
								<button
									class="plain plus"
									disabled={adding === key}
									aria-label={t("m.otherList.addPlanned")}
									title={t("m.otherList.addPlanned")}
									onclick={() => add(m)}
								>
									{adding === key ? "…" : "＋"}
								</button>
							{/if}
						</div>

						<a class="cap" href={href(m)}>
							<span class="name">{m.name}</span>
							<span class="sub">{subOf(m)}</span>
						</a>
					</li>
				{/each}
			</ul>
		{/if}
	{/if}
</div>

<style lang="scss">
	.m {
		display: flex;
		flex-flow: column;
		gap: 12px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	.back {
		align-self: flex-start;
		font-size: 14px;
		color: $text-color;
		opacity: 0.75;
		text-decoration: none;
	}

	.head {
		display: flex;
		align-items: center;
		gap: 14px;
	}

	.av {
		flex-shrink: 0;
	}

	.who {
		display: flex;
		flex-flow: column;
		align-items: flex-start;
		gap: 6px;
		min-width: 0;

		h1 {
			font-size: 22px;
			margin: 0;
			max-width: 100%;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}

		.bio {
			margin: 0;
			font-size: 14px;
			opacity: 0.8;
			display: -webkit-box;
			-webkit-line-clamp: 3;
			-webkit-box-orient: vertical;
			overflow: hidden;
		}
	}

	.follow {
		padding: 7px 16px;
		border: 1px solid $text-color;
		border-radius: 20px;
		background-color: $text-color;
		color: $bg-color;
		font-size: 14px;
		font-weight: bold;
		cursor: pointer;

		&.on {
			background-color: transparent;
			color: $text-color;
		}

		&:disabled {
			opacity: 0.5;
		}
	}

	.msg {
		text-align: center;
		opacity: 0.7;
		margin: 30px 0 0;
	}

	.tabs {
		display: flex;
		justify-content: center;
		gap: 10px;
		border-bottom: 1px solid rgba(128, 128, 128, 0.35);
	}

	.tab {
		padding: 9px 22px 8px;
		border: none;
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

	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 7px;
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
		aspect-ratio: 2 / 3;
	}

	.art {
		display: block;
		width: 100%;
		height: 100%;
		border-radius: 8px;
		background-color: $accent-color;
		overflow: hidden;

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
		color: $text-color;
		opacity: 0.5;
	}

	/* Dark disc, light glyph: it sits on artwork, not on the page. */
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
	}

	/* Green means "already mine", as the add screen's tick. A badge and not a
	   button: there is nothing left to do from here. */
	.mine {
		position: absolute;
		left: 5px;
		right: 5px;
		bottom: 5px;
		padding: 3px 6px;
		border-radius: 6px;
		background-color: $success;
		color: #fff;
		font-size: 11px;
		font-weight: bold;
		text-align: center;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
		pointer-events: none;
	}

	.cap {
		display: flex;
		flex-flow: column;
		align-items: flex-start;
		gap: 2px;
		min-width: 0;
		color: $text-color;
		text-decoration: none;

		.name {
			max-width: 100%;
			font-weight: bold;
			font-size: 13px;
			line-height: 1.25;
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

	@media (min-width: 700px) {
		.m {
			padding: 16px;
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

		.back:hover {
			opacity: 1;
		}

		.tab:hover,
		.chip:hover,
		.follow:hover:not(:disabled),
		.plus:hover:not(:disabled) {
			opacity: 0.82;
		}
	}
</style>
