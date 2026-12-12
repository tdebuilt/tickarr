<script lang="ts">
	import { onMount } from "svelte";
	import { page } from "$app/state";
	import { goto } from "$app/navigation";
	import { req, removeWatched, updateWatched } from "@/lib/util/api";
	import { t } from "@/lib/i18n";
	import ProviderIcon from "@/lib/content/ProviderIcon.svelte";
	import VideoEmbedModal from "@/lib/content/VideoEmbedModal.svelte";
	import { ratingOutOfTen } from "@/lib/m/progress";
	import {
		LOGOS,
		activityLine,
		IMPORT_CREATORS,
		plainDate,
		posterSrcset,
		recentActivity,
		stamp,
	} from "@/lib/m/detail";
	import { MediaVideoType } from "@/types";
	import type {
		Activity,
		Media,
		TMDBContentCredits,
		WatchedStatus,
	} from "@/types";

	/**
	 * Unlike a show, nothing here can be derived: a movie has no episodes to
	 * tick, so every status is the user's own statement and all five are
	 * offered. Same order as the list's movie tab reads them: the two chips
	 * first, then its "Plus" sheet.
	 */
	const STATUSES: WatchedStatus[] = [
		"FINISHED",
		"PLANNED",
		"WATCHING",
		"HOLD",
		"DROPPED",
	];

	let tmdbId = $derived(Number(page.params.id));
	let media = $state<Media | undefined>(undefined);
	let loading = $state(true);
	let loadError = $state(false);
	let working = $state(false);

	let watched = $derived(media?.watched);
	let status = $derived(watched?.status);

	let providers = $derived([
		...new Map((media?.providers ?? []).map((p) => [p.name, p])).values(),
	]);

	let trailer = $derived.by(() => {
		const v = (media?.videos ?? [])
			.filter((x) => x.type === MediaVideoType.trailer)
			.sort((a, b) => (a.best === b.best ? 0 : a.best ? -1 : 1));
		return v[0]?.id
			? `https://www.youtube-nocookie.com/embed/${v[0].id}`
			: undefined;
	});

	let sheet = $state<"status" | "actions" | undefined>(undefined);
	let confirmDelete = $state(false);
	let trailerShown = $state(false);
	let summaryOpen = $state(false);
	let credits = $state<TMDBContentCredits | undefined>(undefined);

	/**
	 * At movie level tmdb's crew does carry the director - the reverse of a
	 * show, where the same filter comes back empty and `createdBy` has to
	 * stand in. Several names for a duo, deduplicated because one person can
	 * be listed once per department.
	 */
	let directors = $derived([
		...new Map(
			(credits?.crew ?? [])
				.filter((c) => c.job === "Director")
				.map((c) => [c.id, c.name] as const),
		),
	]);

	let activity = $derived(recentActivity(watched?.activity));

	/**
	 * "FINISHED" is the same stored value as for a show, but a movie is not
	 * "terminé", it is seen - the list's movie tab says "Vu" for the same
	 * reason. One substitution point, not a second table of labels.
	 */
	let statusLabels = $derived<Record<WatchedStatus, string>>({
		PLANNED: t("status.planned"),
		WATCHING: t("status.watching"),
		FINISHED: t("m.detail.seen"),
		HOLD: t("status.hold"),
		DROPPED: t("status.dropped"),
		PLAYING: t("status.playing"),
		PLAYED: t("status.played"),
	} as Record<WatchedStatus, string>);

	/**
	 * When the movie was marked seen, read back from the journal: the watched
	 * row only keeps its last update, which a later pin or rating would move.
	 * Imports are left out on purpose - their date is the day of the import,
	 * not the day of the viewing, and a wrong date is worse than none.
	 */
	let seenOn = $derived.by(() => {
		if (status !== "FINISHED") return undefined;
		const hits = (watched?.activity ?? []).filter(setFinished);
		hits.sort((a, b) => when(b).localeCompare(when(a)));
		return hits[0] ? when(hits[0]) : undefined;
	});

	function when(a: Activity): string {
		return a.customDate || a.createdAt || "";
	}

	function setFinished(a: Activity): boolean {
		if (!a.data || IMPORT_CREATORS.has(a.createdBy)) return false;
		if (a.type !== "STATUS_CHANGED" && a.type !== "ADDED_WATCHED") return false;
		// STATUS_CHANGED holds the bare status, or JSON when an automation
		// wrote it; ADDED_WATCHED always JSON.
		if (a.data === "FINISHED") return true;
		try {
			return JSON.parse(a.data)?.status === "FINISHED";
		} catch {
			return false;
		}
	}

	/** 136 -> "2 h 16". Under an hour stays in minutes. */
	function duration(min: number | undefined): string {
		if (!min) return "";
		if (min < 60) return `${min} min`;
		const m = min % 60;
		return `${Math.floor(min / 60)} h${m ? ` ${String(m).padStart(2, "0")}` : ""}`;
	}

	async function load() {
		loading = true;
		loadError = false;
		try {
			media = await req.get<Media>(`/content/movie/${tmdbId}`);
		} catch (e) {
			console.error("m/movie: load failed", e);
			loadError = true;
		} finally {
			loading = false;
		}
	}

	/** One extra request, fired after the page has painted. */
	async function loadCredits() {
		try {
			credits = await req.get<TMDBContentCredits>(
				`/content/movie/${tmdbId}/credits`,
			);
		} catch (e) {
			// Cast and director are a bonus: a failure must not colour the page.
			console.error("m/movie: credits failed", e);
		}
	}

	onMount(() => {
		load().then(loadCredits);
	});

	/**
	 * Adds the movie when it is not in the list yet: `updateWatched` creates
	 * the row on a missing id, so the page needs no separate "add" path.
	 */
	async function setStatus(next: WatchedStatus) {
		if (working) return;
		working = true;
		try {
			const w = await updateWatched(watched, {
				contentId: tmdbId,
				contentType: "movie",
				status: next,
			});
			if (w && media) media.watched = w;
		} finally {
			working = false;
		}
	}

	async function removeFromList() {
		const id = watched?.id;
		if (!id) return;
		working = true;
		try {
			if (await removeWatched(id)) goto("/m");
		} finally {
			working = false;
		}
	}
</script>

<svelte:head><title>{media?.name ?? t("m.common.movie")}</title></svelte:head>

<div class="m">
	{#if loading}
		<p class="msg">{t("m.common.loading")}</p>
	{:else if loadError || !media}
		<p class="msg">{t("m.common.loadFailed")}</p>
	{:else}
		{#if media.extBackdropPath}
			<img
				class="backdrop"
				src={"https://image.tmdb.org/t/p/w780" + media.extBackdropPath}
				alt=""
			/>
		{/if}

		<div class="col left">
			<div class="head">
				{#if media.extPosterPath}
					<div class="artwrap">
						<img
							class="poster"
							src={"https://image.tmdb.org/t/p/w342" + media.extPosterPath}
							srcset={posterSrcset(media.extPosterPath)}
							sizes="(min-width: 1000px) 320px, (min-width: 700px) 120px, 90px"
							alt=""
						/>
						{#if trailer}
							<button
								class="plain play"
								aria-label={t("m.detail.trailer")}
								title={t("m.detail.trailer")}
								onclick={() => (trailerShown = true)}>▶</button
							>
						{/if}
					</div>
				{/if}
				<div class="meta">
					<h1 class="norm">{media.name}</h1>
					<p class="sub">
						{#if media.releaseDate}{new Date(
								media.releaseDate,
							).getFullYear()}{/if}{#if media.releaseDate && media.runtime}
							·
						{/if}{duration(media.runtime)}
						{#if ratingOutOfTen(media.rating)}
							· ★ {ratingOutOfTen(media.rating)}{#if media.ratingCount}
								<span class="votes">({media.ratingCount})</span>{/if}
						{/if}
					</p>
					{#if media.genres?.length}
						<p class="sub">{media.genres.map((g) => g.name).join(" · ")}</p>
					{/if}
					{#if directors.length}
						<p class="sub">
							{t("m.detail.directedBy")}
							{#each directors as [pid, name], i (pid)}{#if i},
								{/if}<a class="person" href={`/m/person/${pid}`}>{name}</a
								>{/each}
						</p>
					{/if}
				</div>
			</div>

			<!-- Where the show page has its progress: for a movie the only fact
			     is "seen or not", and the gesture that changes it sits with it. -->
			<div class="watch">
				{#if !watched}
					<span class="tag">{t("m.detail.notInList")}</span>
					<div class="acts">
						<button
							class="plain act main"
							disabled={working}
							onclick={() => setStatus("FINISHED")}
							>{t("m.detail.alreadySeen")}</button
						>
						<button
							class="plain act"
							disabled={working}
							onclick={() => setStatus("PLANNED")}
							>{t("m.detail.toWatch")}</button
						>
					</div>
				{:else if status === "FINISHED"}
					<span class="tag done">{t("m.detail.seen")}</span>
					<span class="line"
						>{seenOn
							? t("m.detail.seenOn", { date: plainDate(seenOn) })
							: t("m.detail.inSeen")}</span
					>
				{:else}
					<span class="tag">{statusLabels[status!]}</span>
					<div class="acts">
						<button
							class="plain act main"
							disabled={working}
							onclick={() => setStatus("FINISHED")}
							>{t("m.detail.markSeen")}</button
						>
					</div>
				{/if}
			</div>

			{#if media.summary}
				<p class="summary" class:open={summaryOpen}>{media.summary}</p>
				<button class="plain more" onclick={() => (summaryOpen = !summaryOpen)}>
					{summaryOpen ? t("m.detail.collapse") : t("m.detail.readMore")}
				</button>
			{/if}

			{#if providers.length}
				<div class="providers">
					<span class="label">{t("m.detail.availableOn")}</span>
					{#each providers as p (p.name)}
						{#if LOGOS.has(p.name)}
							<ProviderIcon i={p.name} href={p.link} wh={28} />
						{:else}
							<span class="pname">{p.name}</span>
						{/if}
					{/each}
				</div>
			{/if}

			<div class="actions">
				{#if trailer && !media.extPosterPath}
					<button class="plain chip" onclick={() => (trailerShown = true)}
						>{t("m.detail.trailerChip")}</button
					>
				{/if}
				<button
					class="plain chip active"
					disabled={working}
					aria-haspopup="menu"
					onclick={() => (sheet = "status")}
				>
					{status ? statusLabels[status] : t("m.detail.add")}
					<span class="caret">▾</span>
				</button>
				<!-- Removal is the only thing left in this menu: a movie has no
				     "mark everything" to keep company with it. -->
				{#if watched}
					<button
						class="plain dots"
						disabled={working}
						aria-label={t("m.detail.otherActions")}
						onclick={() => {
							confirmDelete = false;
							sheet = "actions";
						}}>⋯</button
					>
				{/if}
			</div>
		</div>

		<!-- Two columns from 1000px; below that the wrappers are display:contents
		     and .m keeps the single flex column it has on a phone. -->
		<div class="col right">
			{#if credits?.cast?.length}
				<section class="strip">
					<h2 class="norm">{t("m.detail.cast")}</h2>
					<ul class="rail">
						{#each credits.cast.slice(0, 20) as c (c.credit_id)}
							<li>
								<a href={`/m/person/${c.id}`}>
									{#if c.profile_path}
										<img
											src={"https://image.tmdb.org/t/p/w185" + c.profile_path}
											alt=""
										/>
									{:else}
										<span class="noface">?</span>
									{/if}
									<span class="who">{c.name}</span>
									<span class="role">{c.character}</span>
								</a>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			{#if media.similar?.length}
				<section class="strip">
					<h2 class="norm">{t("m.detail.similar")}</h2>
					<ul class="rail">
						{#each media.similar.slice(0, 20) as sim (sim.ids?.tmdb)}
							<li>
								<a href={`/m/movie/${sim.ids?.tmdb}`}>
									{#if sim.extPosterPath}
										<img
											class="mini"
											src={"https://image.tmdb.org/t/p/w185" +
												sim.extPosterPath}
											alt=""
										/>
									{:else}
										<span class="noface">?</span>
									{/if}
									<span class="who">{sim.name}</span>
								</a>
							</li>
						{/each}
					</ul>
				</section>
			{/if}

			{#if activity.length}
				<section class="strip">
					<h2 class="norm">{t("m.detail.journal")}</h2>
					<ul class="log">
						{#each activity as a (a.id)}
							<li>
								<span class="when">{stamp(a.createdAt)}</span>
								<span class="what">{activityLine(a)}</span>
							</li>
						{/each}
					</ul>
				</section>
			{/if}
		</div>
	{/if}

	{#if sheet}
		<button
			class="plain sheet-back"
			aria-label={t("m.detail.close")}
			onclick={() => (sheet = undefined)}
		></button>
		<div class="sheet">
			{#if sheet === "status"}
				{#each STATUSES as st (st)}
					<button
						class="plain sheet-row"
						class:active={status === st}
						disabled={working}
						onclick={() => {
							sheet = undefined;
							if (st !== status) setStatus(st);
						}}
					>
						<span>{statusLabels[st]}</span>
					</button>
				{/each}
			{:else if watched}
				{#if confirmDelete}
					<button
						class="plain sheet-row danger"
						disabled={working}
						onclick={() => {
							sheet = undefined;
							removeFromList();
						}}>{t("m.detail.confirmRemove")}</button
					>
				{:else}
					<button
						class="plain sheet-row danger"
						onclick={() => (confirmDelete = true)}
						>{t("m.detail.remove")}</button
					>
				{/if}
			{/if}
		</div>
	{/if}

	{#if trailerShown && trailer}
		<VideoEmbedModal embed={trailer} closed={() => (trailerShown = false)} />
	{/if}
</div>

<style lang="scss">
	/* Rules copied from the show page, minus seasons and episodes: scoped
	   styles cannot be shared between two routes without a component, and the
	   two pages have to look like one app. A change to one belongs in both. */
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

	.head {
		display: flex;
		gap: 12px;

		.artwrap {
			position: relative;
			width: 90px;
			flex-shrink: 0;
			line-height: 0;
		}

		.poster {
			width: 100%;
			border-radius: 8px;
		}

		.play {
			position: absolute;
			right: 5px;
			bottom: 5px;
			width: 30px;
			height: 30px;
			border: none;
			border-radius: 50%;
			background-color: rgba(0, 0, 0, 0.62);
			color: #fff;
			font-size: 12px;
			line-height: 1;
			padding-left: 3px;
			cursor: pointer;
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

		/* A name that leads to the person's page: underlined, never coloured -
		   a blue link would be the only colour in the header. */
		.person {
			color: inherit;
			text-decoration: underline;
			text-decoration-color: rgba(128, 128, 128, 0.6);
			text-underline-offset: 2px;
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

		&:disabled {
			opacity: 0.5;
		}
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

	.votes {
		opacity: 0.6;
	}

	/* Same block as the show page's progress, so the two identities line up. */
	.watch {
		display: flex;
		flex-flow: column;
		align-items: flex-start;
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

			&.done {
				color: #7ac77a;
				opacity: 1;
			}
		}

		.line {
			font-size: 15px;
			font-weight: bold;
		}

		.acts {
			display: flex;
			gap: 8px;
			flex-wrap: wrap;
		}

		.act {
			border: 1px solid $text-color;
			background-color: transparent;
			color: $text-color;
			border-radius: 16px;
			padding: 7px 14px;
			font-size: 13px;
			font-weight: bold;
			cursor: pointer;

			/* Seen is the green of the show page's ticks: the same meaning
			   gets the same colour on every screen. */
			&.main {
				border-color: $success;
				background-color: $success;
				color: white;
			}

			&:disabled {
				opacity: 0.4;
			}
		}
	}

	.summary {
		margin: 0;
		font-size: 13px;
		line-height: 1.5;
		display: -webkit-box;
		-webkit-line-clamp: 3;
		line-clamp: 3;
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

	.providers {
		display: flex;
		align-items: center;
		flex-wrap: wrap;
		gap: 8px 12px;
		font-size: 13px;

		.label {
			opacity: 0.6;
		}

		.pname {
			font-weight: bold;
		}
	}

	.actions {
		display: flex;
		align-items: center;
		gap: 8px;

		.caret {
			margin-left: 3px;
			font-size: 11px;
		}
	}

	.dots {
		margin-left: auto;
		width: 42px;
		height: 38px;
		border: 1px solid $text-color;
		border-radius: 20px;
		background-color: transparent;
		color: $text-color;
		font-size: 18px;
		line-height: 1;
		cursor: pointer;

		&:disabled {
			opacity: 0.4;
		}
	}

	.strip {
		display: flex;
		flex-flow: column;
		gap: 8px;

		h2 {
			margin: 0;
			font-size: 12px;
			font-weight: bold;
			letter-spacing: 0.09em;
			text-transform: uppercase;
			opacity: 0.65;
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

		@supports selector(::-webkit-scrollbar) {
			&::-webkit-scrollbar {
				height: 6px;
			}

			&::-webkit-scrollbar-track {
				background: transparent;
			}

			&::-webkit-scrollbar-thumb {
				background-color: rgba(128, 128, 128, 0.45);
				border-radius: 20px;
			}
		}

		li {
			flex: 0 0 86px;
			display: flex;
			flex-flow: column;
			gap: 2px;
		}

		a {
			display: flex;
			flex-flow: column;
			gap: 2px;
			color: $text-color;
			text-decoration: none;
		}

		img {
			width: 86px;
			height: 116px;
			object-fit: cover;
			border-radius: 8px;
		}

		.noface {
			width: 86px;
			height: 116px;
			border-radius: 8px;
			background-color: $accent-color;
			display: grid;
			place-items: center;
			opacity: 0.5;
		}

		.who {
			font-size: 12px;
			font-weight: bold;
			line-height: 1.25;
		}

		.role {
			font-size: 11px;
			opacity: 0.65;
			line-height: 1.25;
		}
	}

	.log {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 4px;

		li {
			display: flex;
			gap: 10px;
			font-size: 12px;
		}

		.when {
			flex: 0 0 96px;
			opacity: 0.6;
		}
	}

	// MobileNav sits at z-index 50; the sheet has to cover it.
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
		flex-flow: column;
		align-items: flex-start;
		gap: 2px;
		width: 100%;
		padding: 13px 10px;
		border: none;
		border-radius: 9px;
		background-color: transparent;
		color: $text-color;
		font-size: 16px;
		font-weight: bold;
		text-align: left;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}

		&.danger {
			color: #e06c6c;
		}

		&:disabled {
			opacity: 0.5;
		}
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

		.head .artwrap {
			width: 120px;
		}

		.head h1 {
			font-size: 25px;
		}

		.sheet {
			left: 50%;
			right: auto;
			bottom: auto;
			top: 50%;
			transform: translate(-50%, -50%);
			width: min(440px, calc(100% - 32px));
			padding: 12px;
			border-radius: 14px;
			box-shadow: 0 10px 40px rgba(0, 0, 0, 0.5);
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

		.head .artwrap {
			width: 100%;
		}

		.head .play {
			right: 10px;
			bottom: 10px;
			width: 46px;
			height: 46px;
			font-size: 18px;
			padding-left: 4px;
		}
	}

	@media (hover: hover) {
		.head .play:hover {
			background-color: rgba(0, 0, 0, 0.8);
		}

		.rail:hover {
			scrollbar-color: rgba(128, 128, 128, 0.7) transparent;
		}

		.rail:hover::-webkit-scrollbar-thumb {
			background-color: rgba(128, 128, 128, 0.7);
		}

		.chip:hover:not(:disabled),
		.act:hover:not(:disabled),
		.dots:hover:not(:disabled),
		.sheet-row:hover:not(:disabled) {
			opacity: 0.82;
		}
	}
</style>
