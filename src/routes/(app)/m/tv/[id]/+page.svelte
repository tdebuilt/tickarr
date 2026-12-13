<script lang="ts">
	import { onMount } from "svelte";
	import { page } from "$app/state";
	import { req } from "@/lib/util/api";
	import { updateWatched } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import {
		removeWatchedEpisode,
		updateWatchedEpisode,
		updateWatchedSeason,
	} from "@/lib/season/api";
	import { t, locale } from "@/lib/i18n";
	import { goto } from "$app/navigation";
	import { removeWatched } from "@/lib/util/api";
	import ProviderIcon from "@/lib/content/ProviderIcon.svelte";
	import VideoEmbedModal from "@/lib/content/VideoEmbedModal.svelte";
	import {
		buildRaw,
		computeNext,
		derivedStatus,
		describe,
		intentOf,
		ratingOutOfTen,
		type Intent,
	} from "@/lib/m/progress";
	import {
		LOGOS,
		activityLine,
		plainDate,
		posterSrcset,
		recentActivity,
		stamp,
	} from "@/lib/m/detail";
	import { MediaVideoType } from "@/types";
	import type {
		Media,
		TMDBContentCredits,
		TMDBSeasonDetails,
		TMDBSeasonDetailsEpisode,
		Watched,
		WatchedStatus,
	} from "@/types";

	/**
	 * Only three choices, because only three are the user's to make. Planned,
	 * watching and finished all follow from what has aired and what is ticked -
	 * offering them asks the user to restate a fact, and picking the wrong one
	 * strands the show in a status nothing brings it out of.
	 */
	const INTENTS: Intent[] = ["active", "HOLD", "DROPPED"];

	let tmdbId = $derived(Number(page.params.id));
	let media = $state<Media | undefined>(undefined);
	let loading = $state(true);
	let loadError = $state(false);
	let openSeason = $state<number | undefined>(undefined);
	let seasonDetails = $state<Record<number, TMDBSeasonDetails>>({});
	/** The same seasons in english, fetched only when a french text came back empty. */
	let seasonFallback = $state<Record<number, TMDBSeasonDetails>>({});
	/** Episode whose card is unfolded, as "season:episode". */
	let openEpisode = $state<string | undefined>(undefined);
	let working = $state(false);

	let watched = $derived(media?.watched);
	let seasons = $derived(
		(media?.seasons ?? []).filter((s) => s.episodeCount > 0),
	);
	let ended = $derived(
		media?.status === "Ended" || media?.status === "Canceled",
	);

	// Same computation as the list screen, from the shared module: a show cannot
	// be up to date there and behind here.
	let info = $derived(
		media ? describe(buildRaw(media), computeNext(media)) : undefined,
	);
	let percent = $derived(
		info && info.airedTotal > 0
			? Math.round(((info.airedTotal - info.behind) / info.airedTotal) * 100)
			: 0,
	);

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

	/** One extra request, fired after the page has painted. */
	async function loadCredits() {
		try {
			credits = await req.get<TMDBContentCredits>(
				`/content/tv/${tmdbId}/credits`,
			);
		} catch (e) {
			// The cast is a bonus: a failure must not colour the page.
			console.error("m/tv: credits failed", e);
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

	let activity = $derived(recentActivity(watched?.activity));

	let intentLabels = $derived<Record<Intent, string>>({
		active: t("m.tv.active"),
		HOLD: t("status.hold"),
		DROPPED: t("status.dropped"),
	});

	let intent = $derived(intentOf(watched?.status));

	let statusLabels = $derived<Record<WatchedStatus, string>>({
		PLANNED: t("status.planned"),
		WATCHING: t("status.watching"),
		FINISHED: t("status.finished"),
		HOLD: t("status.hold"),
		DROPPED: t("status.dropped"),
		PLAYING: t("status.playing"),
		PLAYED: t("status.played"),
	} as Record<WatchedStatus, string>);

	async function load() {
		loading = true;
		loadError = false;
		try {
			media = await req.get<Media>(`/content/tv/${tmdbId}`);
			resumeSeason();
		} catch (e) {
			console.error("m/tv: load failed", e);
			loadError = true;
		} finally {
			loading = false;
		}
	}

	/**
	 * Reopen the season the user was last looking at.
	 *
	 * The server has been recording it all along: GetSeasonDetails writes
	 * LastViewedSeason whenever the request carries a `watchedId`, which
	 * `loadSeason` does - 40 of the 54 shows already had the value stored and
	 * nothing ever read it back.
	 *
	 * ⚠ This replaces "every season stays closed". That rule was right for the
	 * reason it gave - a long show opening on its LAST season buries the
	 * others - and wrong for the one it missed: reopening a season the user
	 * chose is not a default, and a show never opened still has none.
	 */
	function resumeSeason() {
		const n = media?.watched?.lastViewedSeason;
		if (typeof n !== "number") return;
		// A season that no longer exists, or one tmdb now lists as empty, would
		// open on a block that renders nothing.
		if (!seasons.some((x) => x.number === n)) return;
		openSeason = n;
		void loadSeason(n);
	}

	onMount(() => {
		load().then(syncStatus).then(loadCredits);
	});

	async function loadSeason(num: number) {
		if (seasonDetails[num]) return;
		try {
			const d = await req.get<TMDBSeasonDetails>(
				`/content/tv/${tmdbId}/season/${num}`,
				{ params: { watchedId: watched?.id } },
			);
			if (d) {
				seasonDetails = { ...seasonDetails, [num]: d };
				if (d.episodes?.some((e) => !e.overview)) loadFallback(num);
			}
		} catch (e) {
			console.error("m/tv: loadSeason failed", num, e);
			notify({ type: "error", text: t("m.tv.seasonLoadFailed") });
		}
	}

	/**
	 * Tmdb answers with an EMPTY overview when an episode has no translation: it
	 * never falls back on its own. One extra request per affected season, kept
	 * aside rather than merged so the french text always wins where it exists.
	 */
	async function loadFallback(num: number) {
		if (seasonFallback[num]) return;
		try {
			const d = await req.get<TMDBSeasonDetails>(
				`/content/tv/${tmdbId}/season/${num}`,
				{ params: { language: "en" } },
			);
			if (d) seasonFallback = { ...seasonFallback, [num]: d };
		} catch (e) {
			// A missing summary is not worth an error message.
			console.error("m/tv: loadFallback failed", num, e);
		}
	}

	function overviewOf(season: number, ep: TMDBSeasonDetailsEpisode): string {
		if (ep.overview) return ep.overview;
		return (
			seasonFallback[season]?.episodes?.find(
				(e) => e.episode_number === ep.episode_number,
			)?.overview ?? ""
		);
	}

	function airLabel(iso: string | undefined): string {
		if (!iso) return t("m.tv.unknownDate");
		const d = new Date(iso);
		if (isNaN(d.getTime())) return t("m.tv.unknownDate");
		const txt = d.toLocaleDateString(locale(), {
			day: "numeric",
			month: "long",
			year: "numeric",
		});
		return d.getTime() > Date.now() ? t("m.tv.upcoming", { date: txt }) : txt;
	}

	function toggleEpisode(season: number, episode: number) {
		const key = `${season}:${episode}`;
		openEpisode = openEpisode === key ? undefined : key;
	}

	function toggleSeason(num: number) {
		if (openSeason === num) {
			openSeason = undefined;
			return;
		}
		openSeason = num;
		loadSeason(num);
	}

	function episodeStatus(season: number, episode: number) {
		return watched?.watchedEpisodes?.find(
			(e) => e.seasonNumber === season && e.episodeNumber === episode,
		)?.status;
	}

	function seasonStatus(season: number) {
		return watched?.watchedSeasons?.find((s) => s.seasonNumber === season)
			?.status;
	}

	async function applyShowStatus(status: WatchedStatus) {
		const w = await updateWatched(watched, {
			contentId: tmdbId,
			contentType: "tv",
			status,
		});
		if (w && media) media.watched = w;
	}

	/**
	 * A show that is not in the list yet enters it first. Ticking an episode
	 * is how most shows get there, and every marking gesture below used to
	 * return on "no watched entry" - a tap that did nothing, silently.
	 */
	async function ensureWatched() {
		if (!watched) await applyShowStatus("WATCHING");
		return media?.watched;
	}

	/** Same landing as the add screen: found, not begun - "Prévu". */
	async function addToList() {
		if (working) return;
		working = true;
		try {
			await applyShowStatus("PLANNED");
		} catch (e) {
			console.error("m/tv: add failed", e);
			notify({ type: "error", text: t("m.add.addFailed") });
		} finally {
			working = false;
		}
	}

	/**
	 * "Actif" is not a stored value: it means "let the facts decide". The
	 * fallback is WATCHING and NOT the current status - handing back HOLD here
	 * would turn an explicit "make it active again" into a no-op.
	 */
	async function setIntent(next: Intent) {
		working = true;
		try {
			await applyShowStatus(
				next === "active" ? derivedStatus(info, "WATCHING") : next,
			);
		} finally {
			working = false;
		}
	}

	/**
	 * Silent catch-up on open: a show that gained a season while it sat in
	 * "Terminé" belongs back in the list, and this page already holds every
	 * fact needed to say so.
	 */
	async function syncStatus() {
		const w = watched;
		if (!w || !info || info.state !== "ready") return;
		if (intentOf(w.status) !== "active") return;
		const want = derivedStatus(info, w.status);
		if (want === w.status) return;
		await applyShowStatus(want);
	}

	/**
	 * Episodes of a season that have actually aired. Tmdb publishes a whole
	 * season the day it is announced, so "every episode" would tick some that
	 * do not exist yet - and the list would then never offer them.
	 * Same rule as the list screen, on purpose: two screens disagreeing on what
	 * has aired is how a show ends up up-to-date on one and behind on the other.
	 */
	function airedOf(num: number) {
		const eps = seasonDetails[num]?.episodes ?? [];
		const la = media?.lastEpisodeToAir;
		if (!la) return eps;
		if (num > la.seasonNumber) return [];
		if (num < la.seasonNumber) return eps;
		return eps.filter((e) => e.episode_number <= la.episodeNumber);
	}

	/** Mark every episode of a season, in order so the automation keeps up. */
	async function markSeasonInner(num: number, status: WatchedStatus) {
		await loadSeason(num);
		const all = seasonDetails[num]?.episodes ?? [];
		const eps = status === "FINISHED" ? airedOf(num) : all;
		// A season entirely ahead of us has nothing to mark.
		if (eps.length <= 0) return;
		for (const ep of eps) {
			await updateWatchedEpisode(watched!, num, ep.episode_number, {
				status,
			});
		}
		// The season is only done when nothing of it is still to come.
		const whole = eps.length === all.length;
		await updateWatchedSeason(watched!, num, {
			status: whole ? status : "WATCHING",
		});
	}

	async function markSeason(num: number, status: WatchedStatus) {
		if (working) return;
		working = true;
		try {
			if (!(await ensureWatched())) return;
			await markSeasonInner(num, status);
			media = media; // re-render from the mutated watched item
		} catch (e) {
			console.error("m/tv: markSeason failed", e);
			notify({ type: "error", text: t("m.tv.seasonMarkFailed") });
		} finally {
			working = false;
		}
	}

	async function markWholeShow() {
		if (working) return;
		working = true;
		try {
			if (!(await ensureWatched())) return;
			for (const s of seasons) {
				await markSeasonInner(s.number, "FINISHED");
			}
			// "I have seen everything" is NOT "the show is over", and it is not
			// "I changed my mind about pausing it" either: an explicit hold or
			// dropped survives the gesture.
			if (intent === "active") {
				await applyShowStatus(ended ? "FINISHED" : "WATCHING");
			}
			media = media;
		} catch (e) {
			console.error("m/tv: markWholeShow failed", e);
			notify({ type: "error", text: t("m.tv.showMarkFailed") });
		} finally {
			working = false;
		}
	}

	async function setEpisode(
		season: number,
		episode: number,
		status: WatchedStatus,
	) {
		const w = await ensureWatched();
		if (!w) return;
		await updateWatchedEpisode(w, season, episode, { status });
		media = media;
	}

	/**
	 * "I have not seen this one." Deleting the episode is not enough: a season
	 * marked watched AS A WHOLE is read as "every episode seen" by the list,
	 * which would leave the show up to date while its own checkbox says
	 * otherwise. The season mark, and a FINISHED show, have to come down with
	 * it - the server runs no such hook on a deletion.
	 */
	async function unmarkEpisode(season: number, episode: number) {
		if (!watched || working) return;
		working = true;
		try {
			const rec = watched.watchedEpisodes?.find(
				(e) => e.seasonNumber === season && e.episodeNumber === episode,
			);
			if (rec) await removeWatchedEpisode(watched, rec.id);
			const ws = watched.watchedSeasons?.find((x) => x.seasonNumber === season);
			if (ws?.status === "FINISHED")
				await updateWatchedSeason(watched, season, { status: "WATCHING" });
			if (watched.status === "FINISHED") await applyShowStatus("WATCHING");
			media = media;
		} catch (e) {
			console.error("m/tv: unmarkEpisode failed", e);
			notify({ type: "error", text: t("m.tv.unmarkFailed") });
		} finally {
			working = false;
		}
	}

	/** Mark everything up to and including this episode - the catch-up gesture. */
	async function markUpTo(season: number, episode: number) {
		if (working) return;
		working = true;
		try {
			const w = await ensureWatched();
			if (!w) return;
			const eps = (seasonDetails[season]?.episodes ?? []).filter(
				(e) => e.episode_number <= episode,
			);
			for (const ep of eps) {
				if (episodeStatus(season, ep.episode_number) === "FINISHED") continue;
				await updateWatchedEpisode(w, season, ep.episode_number, {
					status: "FINISHED",
				});
			}
			media = media;
		} catch (e) {
			console.error("m/tv: markUpTo failed", e);
			notify({ type: "error", text: t("m.tv.markFailed") });
		} finally {
			working = false;
		}
	}
</script>

<svelte:head><title>{media?.name ?? t("m.common.show")}</title></svelte:head>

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
						<!-- A trailer is the title's own video, so it belongs on the
						     artwork. It used to live in the "…" sheet, which one only
						     opens when already looking for something. -->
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
							).getFullYear()}{#if ended && media.releaseDateLast}–{new Date(
									media.releaseDateLast,
								).getFullYear()}{/if} ·{" "}
						{/if}{t(seasons.length > 1 ? "m.tv.seasons" : "m.tv.oneSeason", {
							n: seasons.length,
						})}
						{#if ratingOutOfTen(media.rating)}
							· ★ {ratingOutOfTen(media.rating)}{#if media.ratingCount}
								<span class="votes">({media.ratingCount})</span>{/if}
						{/if}
					</p>
					{#if media.genres?.length}
						<p class="sub">{media.genres.map((g) => g.name).join(" · ")}</p>
					{/if}
					<!-- ⛔ Not the credits crew: at series level tmdb carries no
					     Director/Writer/Story entry, so the filter the movie
					     pages use comes back empty on nearly every show. This
					     comes from the details, where it is filled for 52 of
					     our 54. -->
					{#if media.createdBy?.length}
						<p class="sub">
							{t("m.tv.createdBy")}
							{#each media.createdBy as p, i (p.id)}{#if i},
								{/if}<a class="person" href={`/m/person/${p.id}`}>{p.name}</a
								>{/each}
						</p>
					{/if}
				</div>
			</div>

			{#if info && info.airedTotal > 0}
				<div class="progress">
					{#if info.next}
						<span class="tag">{t("m.tv.upNext")}</span>
						<span class="ep">S{info.next.season}E{info.next.episode}</span>
					{:else if info.covered && ended}
						<span class="tag done">{t("m.tv.finished")}</span>
						<span class="ep">{t("m.tv.allSeen")}</span>
					{:else}
						<span class="tag done">{t("m.tv.upToDate")}</span>
						{#if info.raw?.nextAirDate}
							<span class="ep"
								>{t("m.tv.nextOn", {
									date: plainDate(info.raw.nextAirDate),
								})}</span
							>
						{:else}
							<span class="ep">{t("m.tv.noDate")}</span>
						{/if}
					{/if}
					<span class="track" aria-hidden="true">
						<span class="fill" style="width: {percent}%"></span>
					</span>
					<span class="count">
						{t("m.tv.aired", {
							seen: info.airedTotal - info.behind,
							total: info.airedTotal,
						})}{#if info.behind > 0}
							{t("m.tv.behind", { n: info.behind })}{/if}
					</span>
				</div>
			{/if}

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
				<!-- Only when the artwork the button normally sits on is missing:
				     tmdb nearly always has a poster, and "nearly" is how a page
				     ends up with no way to reach something it holds. -->
				{#if trailer && !media.extPosterPath}
					<button class="plain chip" onclick={() => (trailerShown = true)}
						>{t("m.detail.trailerChip")}</button
					>
				{/if}
				{#if watched}
					<button
						class="plain chip active"
						disabled={working}
						aria-haspopup="menu"
						onclick={() => (sheet = "status")}
					>
						{intentLabels[intent]}
						<span class="caret">▾</span>
					</button>
				{:else}
					<!-- Not in the list: "Actif ▾" read as a status the show did not
					     have. Ticking an episode below adds it too, as "En cours". -->
					<button
						class="plain chip active"
						disabled={working}
						onclick={addToList}>{t("m.tv.addToList")}</button
					>
				{/if}
				<button
					class="plain dots"
					disabled={working}
					aria-label={t("m.detail.otherActions")}
					onclick={() => {
						confirmDelete = false;
						sheet = "actions";
					}}>⋯</button
				>
			</div>
		</div>

		<!-- Two columns from 1000px; below that the wrappers are display:contents
		     and .m keeps the single flex column it has on a phone. -->
		<div class="col right">
			<ul class="seasons">
				{#each seasons as season (season.number)}
					{@const seasonDone = seasonStatus(season.number) === "FINISHED"}
					<li class="season">
						<div class="season-head">
							<button
								class="plain season-btn"
								onclick={() => toggleSeason(season.number)}
							>
								<span class="caret"
									>{openSeason === season.number ? "▾" : "▸"}</span
								>
								<span class="season-name"
									>{season.name ?? t("m.tv.season", { n: season.number })}</span
								>
								<span class="season-sub">
									{t("m.tv.eps", {
										n: season.episodeCount,
									})}{#if seasonStatus(season.number)}
										· {statusLabels[seasonStatus(season.number)!]}{/if}
								</span>
							</button>
							<button
								class="plain tick"
								class:done={seasonDone}
								disabled={working}
								aria-pressed={seasonDone}
								title={t("m.tv.markSeason")}
								aria-label={t("m.tv.markSeason")}
								onclick={() => markSeason(season.number, "FINISHED")}>✓</button
							>
						</div>

						{#if openSeason === season.number}
							{#if !seasonDetails[season.number]}
								<p class="msg small">{t("m.common.loading")}</p>
							{:else}
								<ul class="eps">
									{#each seasonDetails[season.number].episodes as ep (ep.id)}
										{@const done =
											episodeStatus(season.number, ep.episode_number) ===
											"FINISHED"}
										{@const unfolded =
											openEpisode === `${season.number}:${ep.episode_number}`}
										<li class="ep" class:open={unfolded}>
											<div class="ep-row">
												<!-- The episode number IS the control: a checkbox glyph
												     is a character, not a button, and its width moves
												     with whatever font the phone picks. -->
												<button
													class="plain pill"
													class:done
													disabled={working}
													aria-pressed={done}
													aria-label={done
														? t("m.tv.markUnseen")
														: t("m.tv.markSeen")}
													onclick={() =>
														done
															? unmarkEpisode(season.number, ep.episode_number)
															: setEpisode(
																	season.number,
																	ep.episode_number,
																	"FINISHED",
																)}>{done ? "✓" : ep.episode_number}</button
												>
												<button
													class="plain ep-main"
													aria-expanded={unfolded}
													onclick={() =>
														toggleEpisode(season.number, ep.episode_number)}
												>
													<span class="ep-name">{ep.name}</span>
													<span class="ep-air">{airLabel(ep.air_date)}</span>
												</button>
											</div>

											{#if unfolded}
												{@const text = overviewOf(season.number, ep)}
												<div class="ep-card">
													{#if ep.still_path}
														<img
															class="still"
															src={"https://image.tmdb.org/t/p/w300" +
																ep.still_path}
															alt=""
														/>
													{/if}
													{#if ep.runtime || ep.vote_average > 0}
														<p class="facts">
															{#if ep.runtime}{ep.runtime} min{/if}{#if ep.runtime && ep.vote_average > 0}
																·
															{/if}{#if ep.vote_average > 0}★ {ep.vote_average.toFixed(
																	1,
																)}{/if}
														</p>
													{/if}
													{#if text}
														<p class="text">{text}</p>
													{:else}
														<p class="text muted">{t("m.tv.noSummary")}</p>
													{/if}
													<div class="acts">
														<button
															class="plain act"
															disabled={working}
															onclick={() =>
																done
																	? unmarkEpisode(
																			season.number,
																			ep.episode_number,
																		)
																	: setEpisode(
																			season.number,
																			ep.episode_number,
																			"FINISHED",
																		)}
															>{done
																? t("m.tv.notSeen")
																: t("m.detail.markSeen")}</button
														>
														{#if !done}
															<button
																class="plain act"
																disabled={working}
																onclick={() =>
																	markUpTo(season.number, ep.episode_number)}
																>{t("m.tv.upToHere")}</button
															>
														{/if}
													</div>
												</div>
											{/if}
										</li>
									{/each}
								</ul>
							{/if}
						{/if}
					</li>
				{/each}
			</ul>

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
								<a href={`/m/tv/${sim.ids?.tmdb}`}>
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
				{#each INTENTS as it (it)}
					<button
						class="plain sheet-row"
						class:active={intent === it}
						disabled={working}
						onclick={() => {
							sheet = undefined;
							setIntent(it);
						}}
					>
						<span>{intentLabels[it]}</span>
						{#if it === "active"}
							<span class="hint">{t("m.tv.activeHint")}</span>
						{/if}
					</button>
				{/each}
			{:else}
				<button
					class="plain sheet-row"
					disabled={working}
					onclick={() => {
						sheet = undefined;
						markWholeShow();
					}}
				>
					<span>{t("m.tv.markAll")}</span>
					<span class="hint">{t("m.tv.markAllHint")}</span>
				</button>

				{#if watched}
					<div class="sheet-sep"></div>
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
			{/if}
		</div>
	{/if}

	{#if trailerShown && trailer}
		<VideoEmbedModal embed={trailer} closed={() => (trailerShown = false)} />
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

	.msg {
		text-align: center;
		opacity: 0.7;
		margin-top: 30px;

		&.small {
			margin: 10px 0;
			font-size: 13px;
		}
	}

	.head {
		display: flex;
		gap: 12px;

		/* The width moved off the image and onto this: the play badge has to be
		   positioned against something, and a button cannot sit inside one. */
		.artwrap {
			position: relative;
			width: 90px;
			flex-shrink: 0;
			/* Kills the baseline gap the img would leave under itself. */
			line-height: 0;
		}

		.poster {
			width: 100%;
			border-radius: 8px;
		}

		/* Dark disc, light glyph, no theme variable: it sits on artwork, so the
		   page's colours say nothing about what is under it. Same shape as the
		   add screen's button - the app should only teach it once. */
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
			/* The glyph's own bearing sits it left of its box. */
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

	.seasons {
		list-style: none;
		padding: 0;
		margin: 0;
		display: flex;
		flex-flow: column;
		gap: 8px;
	}

	.season {
		background-color: $accent-color;
		border-radius: 10px;
		overflow: hidden;
	}

	.season-head {
		display: flex;
		align-items: center;
	}

	.season-btn {
		flex: 1;
		min-width: 0;
		display: flex;
		align-items: baseline;
		gap: 8px;
		padding: 12px 10px;
		border: none;
		background-color: transparent;
		color: $text-color;
		text-align: left;
		cursor: pointer;

		.season-name {
			font-weight: bold;
			font-size: 15px;
			white-space: nowrap;
			overflow: hidden;
			text-overflow: ellipsis;
		}

		.season-sub {
			font-size: 12px;
			opacity: 0.75;
			white-space: nowrap;
		}
	}

	.tick {
		flex-shrink: 0;
		width: 30px;
		height: 30px;
		margin-right: 10px;
		border-radius: 50%;
		border: 1.5px solid rgba(128, 128, 128, 0.6);
		background-color: transparent;
		color: $text-color;
		font-size: 14px;
		line-height: 1;
		display: grid;
		place-items: center;
		cursor: pointer;

		&.done {
			border-color: $success;
			background-color: $success;
			color: white;
		}

		&:disabled {
			opacity: 0.4;
		}
	}

	.eps {
		list-style: none;
		margin: 0;
		padding: 0 10px 10px 10px;
		display: flex;
		flex-flow: column;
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

	.progress {
		display: flex;
		flex-flow: column;
		gap: 5px;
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

		.ep {
			font-size: 15px;
			font-weight: bold;
		}

		.count {
			font-size: 12px;
			opacity: 0.7;
		}

		.track {
			height: 4px;
			border-radius: 2px;
			background-color: rgba(255, 255, 255, 0.18);
			overflow: hidden;

			.fill {
				display: block;
				height: 100%;
				background-color: #e5b53c;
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

	.rail {
		list-style: none;
		margin: 0;
		/* Room for the bar below the posters rather than across their feet. */
		padding: 0 0 8px;
		display: flex;
		gap: 10px;
		overflow-x: auto;

		/* The native horizontal bar is a desktop widget - full-height track and
		   a stepper arrow at each end - sitting right under the posters. Thinned
		   and greyed to the same neutral veil the rest of the page uses: it names
		   no colour, so it holds on both themes.
		   Not the global `small-scrollbar`: it sizes `width`, which does nothing
		   to a horizontal bar, and it forces `scrollbar-width: auto` back on. */
		scrollbar-width: thin;
		scrollbar-color: rgba(128, 128, 128, 0.45) transparent;

		@supports selector(::-webkit-scrollbar) {
			/* Chromium ignores scrollbar-width as soon as these apply. */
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

		.hint {
			font-size: 11px;
			font-weight: normal;
			opacity: 0.6;
		}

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

	.sheet-sep {
		height: 1px;
		margin: 8px 10px;
		background-color: $text-color;
		opacity: 0.2;
	}

	.ep {
		display: flex;
		flex-flow: column;
		padding: 4px 0;

		// The open episode becomes a surface of its own: on the season block it
		// had none, so nothing said which line the card belonged to. Darker than
		// the block in the dark theme, lighter in the light one - both come from
		// the theme, no colour invented here.
		&.open {
			padding: 0;
			margin: 6px 0 10px;
			border-radius: 10px;
			overflow: hidden;
			background-color: $bg-color;
			border-left: 3px solid #e5b53c;

			.ep-row {
				padding: 10px 10px 6px 7px;
			}
		}
	}

	.ep-row {
		display: flex;
		align-items: center;
		gap: 8px;
	}

	.ep-main {
		flex: 1;
		min-width: 0;
		display: flex;
		flex-flow: column;
		align-items: flex-start;
		gap: 1px;
		border: none;
		background-color: transparent;
		color: $text-color;
		text-align: left;
		padding: 2px 0;
		cursor: pointer;
	}

	.ep-air {
		font-size: 11px;
		opacity: 0.65;
	}

	.ep-card {
		padding: 0 10px 12px;
		display: flex;
		flex-flow: column;
		gap: 7px;

		// Edge to edge inside the block: the 44px indent made the image look
		// like an afterthought hanging off the row.
		.still {
			width: calc(100% + 17px);
			margin: 0 -10px 3px -7px;
			display: block;
		}

		.facts {
			margin: 0;
			font-size: 12px;
			opacity: 0.7;
		}

		.text {
			margin: 0;
			font-size: 13px;
			line-height: 1.45;

			&.muted {
				opacity: 0.6;
				font-style: italic;
			}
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
			padding: 6px 12px;
			font-size: 12px;
			font-weight: bold;
			cursor: pointer;

			&:disabled {
				opacity: 0.4;
			}
		}
	}

	.pill {
		flex-shrink: 0;
		width: 26px;
		height: 26px;
		border-radius: 50%;
		border: 1.5px solid rgba(128, 128, 128, 0.6);
		background-color: transparent;
		color: $text-color;
		font-size: 12px;
		font-weight: bold;
		line-height: 1;
		display: grid;
		place-items: center;
		cursor: pointer;

		&.done {
			border-color: $success;
			background-color: $success;
			color: white;
			font-size: 13px;
		}

		&:disabled {
			opacity: 0.4;
		}
	}

	.ep-name {
		flex: 1;
		min-width: 0;
		font-size: 14px;
		white-space: nowrap;
		overflow: hidden;
		text-overflow: ellipsis;
	}

	/* The two wrappers are inert on a phone: `contents` removes them from the
	   box tree, so .m keeps exactly the flex column it has above. They only
	   become boxes at 1000px, where they turn into the two grid columns. */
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

		/* Edge to edge is right on a phone; over a wide column the still would
		   become the page, so it is capped and left aligned. */
		.ep-card .still {
			width: 100%;
			max-width: 380px;
			margin: 0 0 3px;
			border-radius: 8px;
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

	/* Identity on the left, episodes on the right. Deliberately not sticky: the
	   left column is taller than a 1080p viewport once the summary is open, and
	   a sticky block taller than the screen hides its own bottom for good. */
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

		/* Loading and failure states have no columns to sit in. */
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

		/* A 30px disc on a 320px poster reads as a speck. */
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
		.sheet-row:hover:not(:disabled),
		.tick:hover:not(:disabled),
		.pill:hover:not(:disabled) {
			opacity: 0.82;
		}

		.season-btn:hover,
		.ep-main:hover {
			opacity: 0.85;
		}
	}
</style>
