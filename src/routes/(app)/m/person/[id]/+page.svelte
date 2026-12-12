<script lang="ts">
	import { page } from "$app/state";
	import { req } from "@/lib/util/api";
	import { t, type TranslationKey } from "@/lib/i18n";
	import { plainDate } from "@/lib/m/detail";
	import { getContentTypeFromMedia } from "@/types";
	import type {
		Media,
		PersonCreditsResponse,
		PersonDetailsResponse,
		WatchedStatus,
	} from "@/types";

	/**
	 * A credit once per title. Tmdb lists an actor once per character and a
	 * writer-director once per job - and a movie and a show can share an id,
	 * hence the type in the key.
	 */
	type Credit = Media & { roles: string[] };

	const JOBS: Record<string, TranslationKey> = {
		Director: "m.person.job.directing",
		Creator: "m.person.job.creator",
		Screenplay: "m.person.job.writing",
		Writer: "m.person.job.writing",
	};

	const DEPARTMENTS: Record<string, TranslationKey> = {
		Acting: "m.person.job.acting",
		Directing: "m.person.job.directing",
		Writing: "m.person.job.writing",
		Creator: "m.person.job.creator",
		Production: "m.person.job.production",
		Sound: "m.person.job.sound",
		Camera: "m.person.job.camera",
		Editing: "m.person.job.editing",
	};

	/**
	 * Talk shows and award nights file the guest as himself. On an actor with
	 * a career they are a third of the list and none of it is what one comes
	 * for; hidden by default, one tap away.
	 */
	const SELF = /^(self|himself|herself|themselves|lui-même|elle-même|narrat)/i;

	let personId = $derived(Number(page.params.id));
	let person = $state<PersonDetailsResponse | undefined>(undefined);
	let raw = $state<PersonCreditsResponse | undefined>(undefined);
	let loading = $state(true);
	let loadError = $state(false);

	let bioOpen = $state(false);
	let side = $state<"cast" | "crew">("cast");
	let kind = $state<"all" | "movie" | "tv">("all");
	let sort = $state<"popular" | "recent">("popular");
	let showSelf = $state(false);

	function merge(list: Media[] | undefined, label: (m: Media) => string) {
		const out = new Map<string, Credit>();
		for (const m of list ?? []) {
			const k = getContentTypeFromMedia(m);
			if (!m.ids?.tmdb || (k !== "movie" && k !== "tv")) continue;
			const key = `${k}-${m.ids.tmdb}`;
			const role = label(m);
			const had = out.get(key);
			if (had) {
				if (role && !had.roles.includes(role)) had.roles.push(role);
			} else {
				out.set(key, { ...m, roles: role ? [role] : [] });
			}
		}
		return [...out.values()];
	}

	let cast = $derived(merge(raw?.credits, (m) => m.role ?? ""));
	let crew = $derived(
		merge(raw?.crew, (m) => {
			const job = JOBS[m.role ?? ""];
			return job ? t(job) : (m.role ?? "");
		}),
	);

	/** Self only when every role on the title is one - a cameo inside a
	    film they also act in keeps the film. */
	function isSelf(c: Credit) {
		return c.roles.length > 0 && c.roles.every((r) => SELF.test(r));
	}

	let selfCount = $derived(side === "cast" ? cast.filter(isSelf).length : 0);

	let shown = $derived.by(() => {
		let l = side === "cast" ? cast : crew;
		if (side === "cast" && !showSelf) l = l.filter((c) => !isSelf(c));
		if (kind !== "all")
			l = l.filter((c) => getContentTypeFromMedia(c) === kind);
		return [...l].sort(sort === "popular" ? byVotes : byDate);
	});

	/** Everything this person touched that is in the list, both sides. */
	let mine = $derived.by(() => {
		const seen = new Set<string>();
		const out: Credit[] = [];
		for (const c of [...crew, ...cast]) {
			const key = `${c.type}-${c.ids.tmdb}`;
			if (!c.watched || seen.has(key)) continue;
			seen.add(key);
			out.push(c);
		}
		return out.sort(byDate);
	});

	let backdrop = $derived(
		[...cast, ...crew].filter((c) => c.extBackdropPath).sort(byVotes)[0]
			?.extBackdropPath,
	);

	function byVotes(a: Media, b: Media) {
		return (b.ratingCount ?? 0) - (a.ratingCount ?? 0);
	}

	/** Undated means announced: first when newest first. */
	function byDate(a: Media, b: Media) {
		if (!a.releaseDate && !b.releaseDate) return 0;
		if (!a.releaseDate) return -1;
		if (!b.releaseDate) return 1;
		return b.releaseDate.localeCompare(a.releaseDate);
	}

	function year(m: Media) {
		return m.releaseDate ? new Date(m.releaseDate).getFullYear() : "";
	}

	/** Same words as the list: a movie is "vu", a show "terminé". */
	function badge(c: Credit): string {
		const s = c.watched?.status as WatchedStatus | undefined;
		if (!s) return "";
		if (s === "FINISHED" && getContentTypeFromMedia(c) === "movie")
			return t("m.detail.seen");
		return t(`status.${s.toLowerCase()}` as TranslationKey);
	}

	function href(c: Credit) {
		return `/m/${getContentTypeFromMedia(c)}/${c.ids.tmdb}`;
	}

	async function load() {
		loading = true;
		loadError = false;
		try {
			const [p, c] = await Promise.all([
				req.get<PersonDetailsResponse>(`/content/person/${personId}`),
				// Cast only: since upstream 4.5 no type returns every crew
				// credit too; the few crew jobs worth showing come in `crew`.
				req.get<PersonCreditsResponse>(`/content/person/${personId}/credits`, {
					params: { type: "Acting" },
				}),
			]);
			person = p;
			raw = c;
			// Open on the side the person is known for: a director's acting
			// credits are cameos, an actor's writing credits are a footnote.
			const behind = (c?.crew?.length ?? 0) > 0;
			side =
				behind && (p?.knownForDepartment !== "Acting" || !c?.credits?.length)
					? "crew"
					: "cast";
		} catch (e) {
			console.error("m/person: load failed", e);
			loadError = true;
		} finally {
			loading = false;
		}
	}

	// Keyed on the id: a link from one person to another reuses this page.
	$effect(() => {
		if (personId) void load();
	});
</script>

<svelte:head><title>{person?.name ?? t("m.common.person")}</title></svelte:head>

<div class="m">
	{#if loading}
		<p class="msg">{t("m.common.loading")}</p>
	{:else if loadError || !person}
		<p class="msg">{t("m.common.loadFailed")}</p>
	{:else}
		{#if backdrop}
			<img
				class="backdrop"
				src={"https://image.tmdb.org/t/p/w780" + backdrop}
				alt=""
			/>
		{/if}

		<div class="col left">
			<div class="head">
				{#if person.extPosterPath}
					<img
						class="photo"
						src={"https://image.tmdb.org/t/p/w185" + person.extPosterPath}
						srcset={`https://image.tmdb.org/t/p/w185${person.extPosterPath} 185w, https://image.tmdb.org/t/p/h632${person.extPosterPath} 421w`}
						sizes="(min-width: 1000px) 320px, (min-width: 700px) 120px, 90px"
						alt=""
					/>
				{/if}
				<div class="meta">
					<h1 class="norm">{person.name}</h1>
					{#if person.knownForDepartment}
						<p class="sub">
							{DEPARTMENTS[person.knownForDepartment]
								? t(DEPARTMENTS[person.knownForDepartment])
								: person.knownForDepartment}
						</p>
					{/if}
					{#if person.birthday}
						<p class="sub">
							{t("m.person.born", {
								date: plainDate(person.birthday),
							})}{#if person.age && !person.deathday}
								{t("m.person.age", { n: person.age })}{/if}
						</p>
					{/if}
					{#if person.placeOfBirth}
						<p class="sub">{person.placeOfBirth}</p>
					{/if}
					{#if person.deathday}
						<p class="sub">
							{t("m.person.died", {
								date: plainDate(person.deathday),
							})}{#if person.age}
								{t("m.person.age", { n: person.age })}{/if}
						</p>
					{/if}
				</div>
			</div>

			<!-- Where the movie page says "seen or not": here, what of this
			     person's work is already in the list. -->
			<div class="watch">
				<span class="tag">{t("m.person.inList")}</span>
				<span class="line">
					{#if mine.length}
						{t(mine.length > 1 ? "m.person.titlesMany" : "m.person.titlesOne", {
							n: mine.length,
						})}
					{:else}
						{t("m.person.noneOfTheirs")}
					{/if}
				</span>
				{#if mine.length}
					<ul class="rail">
						{#each mine as c (`${c.type}-${c.ids.tmdb}`)}
							<li>
								<a href={href(c)}>
									{#if c.extPosterPath}
										<img
											src={"https://image.tmdb.org/t/p/w185" + c.extPosterPath}
											alt=""
										/>
									{:else}
										<span class="noface">?</span>
									{/if}
									<span class="who">{c.name}</span>
									<span class="role">{badge(c)}</span>
								</a>
							</li>
						{/each}
					</ul>
				{/if}
			</div>

			{#if person.biography}
				<p class="summary" class:open={bioOpen}>{person.biography}</p>
				<button class="plain more" onclick={() => (bioOpen = !bioOpen)}>
					{bioOpen ? t("m.detail.collapse") : t("m.detail.readMore")}
				</button>
			{/if}
		</div>

		<div class="col right">
			<section class="strip">
				<h2 class="norm">{t("m.person.filmography")}</h2>

				{#if cast.length && crew.length}
					<div class="chips">
						<button
							class="plain chip"
							class:active={side === "crew"}
							onclick={() => (side = "crew")}
							>{t("m.person.crew")} <span class="n">{crew.length}</span></button
						>
						<button
							class="plain chip"
							class:active={side === "cast"}
							onclick={() => (side = "cast")}
							>{t("m.person.cast")} <span class="n">{cast.length}</span></button
						>
					</div>
				{/if}

				<div class="chips small">
					{#each [["all", t("m.person.all")], ["movie", t("m.person.movies")], ["tv", t("m.person.shows")]] as [k, l] (k)}
						<button
							class="plain chip"
							class:active={kind === k}
							onclick={() => (kind = k as typeof kind)}>{l}</button
						>
					{/each}
					<button
						class="plain chip sort"
						onclick={() => (sort = sort === "popular" ? "recent" : "popular")}
						>{sort === "popular" ? t("m.person.popular") : t("m.person.recent")} ⇅</button
					>
				</div>

				{#if shown.length}
					<ul class="grid">
						{#each shown as c (`${c.type}-${c.ids.tmdb}`)}
							<li>
								<a href={href(c)}>
									<span class="artwrap">
										{#if c.extPosterPath}
											<img
												src={"https://image.tmdb.org/t/p/w185" +
													c.extPosterPath}
												alt=""
												loading="lazy"
											/>
										{:else}
											<span class="noface">?</span>
										{/if}
										{#if c.watched}
											<span
												class="owned"
												class:done={c.watched.status === "FINISHED"}
												>{badge(c)}</span
											>
										{/if}
									</span>
									<span class="who">{c.name}</span>
									<span class="role">
										{getContentTypeFromMedia(c) === "tv"
											? t("m.common.show")
											: t("m.common.movie")}{#if year(c)}
											· {year(c)}{/if}
									</span>
									{#if c.roles.length}
										<span class="role">{c.roles.join(", ")}</span>
									{/if}
								</a>
							</li>
						{/each}
					</ul>
				{:else}
					<p class="empty">{t("m.person.empty")}</p>
				{/if}

				{#if selfCount}
					<button class="plain more" onclick={() => (showSelf = !showSelf)}>
						{showSelf
							? t("m.person.hideSelf")
							: t(
									selfCount > 1
										? "m.person.showSelfMany"
										: "m.person.showSelfOne",
									{
										n: selfCount,
									},
								)}
					</button>
				{/if}
			</section>
		</div>
	{/if}
</div>

<style lang="scss">
	/* Shell copied from the movie and show pages (backdrop, head, .watch,
	   summary, strip, rail, the 700/1000px steps): scoped styles cannot be
	   shared between routes, and the three pages have to read as one app.
	   A change to one belongs in all three. */
	.m {
		display: flex;
		flex-flow: column;
		gap: 12px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	.msg {
		text-align: center;
		opacity: 0.7;
		margin-top: 30px;
	}

	.backdrop {
		width: calc(100% + 20px);
		margin: -10px -10px 0;
		height: 130px;
		object-fit: cover;
		object-position: center 20%;
		opacity: 0.45;
		mask-image: linear-gradient(to bottom, black 30%, transparent);
	}

	.head {
		display: flex;
		gap: 12px;

		.photo {
			width: 90px;
			flex-shrink: 0;
			align-self: flex-start;
			aspect-ratio: 2 / 3;
			object-fit: cover;
			border-radius: 8px;
		}

		h1 {
			font-size: 21px;
			font-weight: bold;
			margin: 0 0 4px 0;
		}

		.sub {
			margin: 0;
			font-size: 13px;
			opacity: 0.75;
		}
	}

	.watch {
		display: flex;
		flex-flow: column;
		align-items: stretch;
		gap: 6px;
		padding: 10px 12px;
		border-radius: 10px;
		background-color: $accent-color;

		.tag {
			font-size: 11px;
			font-weight: bold;
			letter-spacing: 0.06em;
			text-transform: uppercase;
			opacity: 0.7;
		}

		.line {
			font-size: 15px;
			font-weight: bold;
		}

		.rail {
			margin-top: 4px;
		}
	}

	.summary {
		margin: 0;
		font-size: 13px;
		line-height: 1.5;
		white-space: pre-line;
		display: -webkit-box;
		-webkit-line-clamp: 4;
		line-clamp: 4;
		-webkit-box-orient: vertical;
		overflow: hidden;

		&.open {
			-webkit-line-clamp: unset;
			line-clamp: unset;
		}
	}

	.more {
		align-self: flex-start;
		border: none;
		background-color: transparent;
		color: $text-color;
		opacity: 0.7;
		font-size: 12px;
		font-weight: bold;
		padding: 0;
		margin-top: -6px;
		cursor: pointer;
	}

	.strip {
		display: flex;
		flex-flow: column;
		gap: 10px;

		h2 {
			margin: 0;
			font-size: 12px;
			font-weight: bold;
			letter-spacing: 0.09em;
			text-transform: uppercase;
			opacity: 0.65;
		}

		.more {
			margin-top: 0;
		}
	}

	.chips {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;

		&.small .chip {
			padding: 5px 11px;
			font-size: 13px;
		}

		.sort {
			margin-left: auto;
			border-color: transparent;
		}

		.n {
			opacity: 0.6;
			font-weight: normal;
			margin-left: 2px;
		}
	}

	.chip {
		border: 1px solid $text-color;
		background-color: transparent;
		color: $text-color;
		border-radius: 20px;
		padding: 7px 13px;
		font-size: 14px;
		font-weight: bold;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}
	}

	.rail {
		list-style: none;
		margin: 0;
		padding: 0 0 8px;
		display: flex;
		gap: 10px;
		overflow-x: auto;
		scrollbar-width: thin;
		scrollbar-color: rgba(128, 128, 128, 0.45) transparent;

		li {
			flex: 0 0 86px;
		}

		img,
		.noface {
			width: 86px;
			height: 116px;
		}
	}

	.grid {
		list-style: none;
		margin: 0;
		padding: 0;
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
		gap: 14px 10px;

		.artwrap {
			position: relative;
			display: block;
			line-height: 0;
		}

		img,
		.noface {
			width: 100%;
			height: auto;
			aspect-ratio: 2 / 3;
		}
	}

	.rail,
	.grid {
		a {
			display: flex;
			flex-flow: column;
			gap: 2px;
			color: $text-color;
			text-decoration: none;
		}

		img {
			object-fit: cover;
			border-radius: 8px;
		}

		.noface {
			border-radius: 8px;
			background-color: $accent-color;
			display: grid;
			place-items: center;
			opacity: 0.5;
			line-height: normal;
		}

		.who {
			font-size: 12px;
			font-weight: bold;
			line-height: 1.25;
			margin-top: 2px;
		}

		.role {
			font-size: 11px;
			opacity: 0.65;
			line-height: 1.25;
		}
	}

	/* The list's own marker, on the artwork: which of these are already mine
	   is the question this page answers first. */
	.owned {
		position: absolute;
		left: 5px;
		bottom: 5px;
		padding: 3px 7px;
		border-radius: 10px;
		background-color: rgba(0, 0, 0, 0.72);
		color: #fff;
		font-size: 10px;
		font-weight: bold;
		line-height: 1.2;

		&.done {
			background-color: $success;
		}
	}

	.empty {
		margin: 0;
		font-size: 13px;
		opacity: 0.6;
	}

	.col {
		display: contents;
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		.backdrop {
			width: calc(100% + 32px);
			margin: -16px -16px 0;
			height: 200px;
		}

		.head .photo {
			width: 120px;
		}

		.head h1 {
			font-size: 25px;
		}

		.grid {
			grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
		}
	}

	@media (min-width: 1000px) {
		.m {
			max-width: 1180px;
			display: grid;
			grid-template-columns: 320px minmax(0, 1fr);
			column-gap: 24px;
			row-gap: 14px;
			align-items: start;
		}

		.col {
			display: flex;
			flex-flow: column;
			gap: 12px;
			min-width: 0;
		}

		.msg,
		.backdrop {
			grid-column: 1 / -1;
		}

		.backdrop {
			height: 260px;
		}

		.head {
			flex-flow: column;
			gap: 10px;
		}

		.head .photo {
			width: 100%;
		}
	}

	@media (hover: hover) {
		.chip:hover,
		.grid a:hover,
		.rail a:hover {
			opacity: 0.82;
		}
	}
</style>
