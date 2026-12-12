<script lang="ts">
	import { onDestroy } from "svelte";
	import { beforeNavigate } from "$app/navigation";
	import { resolve } from "$app/paths";
	import { req } from "@/lib/util/api";
	import { sleep } from "@/lib/util/helpers";
	import { t } from "@/lib/i18n";
	import { SOURCES, readSource, type SourceInfo } from "@/lib/m/import";
	import {
		ImportResponseType,
		getContentTypeFromMedia,
		type ImportResponse,
		type ImportedList,
		type Media,
		type WatchedStatus,
	} from "@/types";

	/**
	 * One screen, four steps: pick a file, review what it gave, import, and
	 * see what did not go through. Upstream spreads them over three pages and
	 * a table seven columns wide; the list it shows at the end says which
	 * titles failed but offers nothing to do about them - here they stay
	 * editable and can be tried again.
	 */
	type Step = "pick" | "review" | "run" | "done";

	/** A key of our own: an import can carry the same title twice. */
	type Row = { k: number; l: ImportedList };

	const STATUSES: WatchedStatus[] = [
		"PLANNED",
		"WATCHING",
		"FINISHED",
		"HOLD",
		"DROPPED",
	];

	/**
	 * Upstream waits this long between two titles and so do we: every import
	 * is one or more tmdb lookups on the server, and the pace was chosen there.
	 */
	const PACE_MS = 1500;

	/** Hundreds of rows of inputs are slow to draw on a phone. */
	const PAGE = 60;

	let step = $state<Step>("pick");
	let source = $state<SourceInfo | undefined>(undefined);
	let rows = $state<Row[]>([]);
	let reading = $state(false);
	let readError = $state("");
	let shown = $state(PAGE);
	let onlyUntyped = $state(false);

	let current = $state<number | undefined>(undefined);
	let cancelled = false;
	let wake: { release(): Promise<void> } | undefined;

	/** Set while the server hesitates between several titles. */
	let choice = $state<
		| { row: Row; results: Media[]; done: (m: Media | undefined) => void }
		| undefined
	>(undefined);

	let statusLabels = $derived<Record<string, string>>({
		PLANNED: t("status.planned"),
		WATCHING: t("status.watching"),
		FINISHED: t("status.finished"),
		HOLD: t("status.hold"),
		DROPPED: t("status.dropped"),
	});

	let untyped = $derived(rows.filter((r) => !r.l.type).length);
	let invalid = $derived(rows.filter((r) => !valid(r.l)).length);
	let visible = $derived(onlyUntyped ? rows.filter((r) => !r.l.type) : rows);

	let queue = $derived(rows.filter((r) => r.l.state === undefined));
	let count = $derived.by(() => {
		const c = { ok: 0, exists: 0, missing: 0, failed: 0 };
		for (const r of rows) {
			if (r.l.state === ImportResponseType.IMPORT_SUCCESS) c.ok++;
			else if (r.l.state === ImportResponseType.IMPORT_EXISTS) c.exists++;
			else if (r.l.state === ImportResponseType.IMPORT_NOTFOUND) c.missing++;
			else if (r.l.state === ImportResponseType.IMPORT_FAILED) c.failed++;
		}
		return c;
	});
	let processed = $derived(
		count.ok + count.exists + count.missing + count.failed,
	);
	let problems = $derived(rows.filter((r) => isProblem(r.l)));

	function isProblem(l: ImportedList) {
		return (
			l.state === ImportResponseType.IMPORT_NOTFOUND ||
			l.state === ImportResponseType.IMPORT_FAILED
		);
	}

	function valid(l: ImportedList) {
		if (!l.name?.trim()) return false;
		const r = l.rating;
		return r === undefined || r === null || (r >= 0 && r <= 10);
	}

	async function pickFiles(s: SourceInfo, input: HTMLInputElement) {
		const files = Array.from(input.files ?? []);
		// The same file picked twice in a row fires no second change event.
		input.value = "";
		if (files.length === 0) return;
		reading = true;
		readError = "";
		try {
			const list = await readSource(s.key, files);
			if (list.length === 0) {
				readError = t("m.import.noneImportable");
				return;
			}
			source = s;
			rows = list.map((l, k) => ({ k, l }));
			shown = PAGE;
			onlyUntyped = false;
			step = "review";
			window.scrollTo(0, 0);
		} catch (e) {
			console.error("m/import: read failed", e);
			readError = e instanceof Error ? e.message : t("m.import.readFailed");
		} finally {
			reading = false;
		}
	}

	function removeRow(r: Row) {
		rows = rows.filter((x) => x.k !== r.k);
	}

	function setAllStatuses(st: string) {
		if (!st) return;
		for (const r of rows) r.l.status = st as WatchedStatus;
	}

	async function keepAwake() {
		try {
			// A phone that locks its screen suspends the page, and the import
			// with it - a long list would stop at the first screen timeout.
			wake = await navigator.wakeLock?.request("screen");
		} catch {
			wake = undefined;
		}
	}

	function onVisible() {
		// The lock is dropped whenever the page is hidden; take it back.
		if (document.visibilityState === "visible" && step === "run") keepAwake();
	}

	async function run(only?: Row[]) {
		const todo = only ?? rows;
		for (const r of todo) r.l.state = undefined;
		cancelled = false;
		step = "run";
		window.scrollTo(0, 0);
		await keepAwake();
		for (const r of todo) {
			if (cancelled) break;
			current = r.k;
			try {
				await importOne(r);
			} catch (e) {
				console.error("m/import: import failed", r.l, e);
				r.l.state = ImportResponseType.IMPORT_FAILED;
			}
			if (!cancelled) await sleep(PACE_MS);
		}
		current = undefined;
		await wake?.release().catch(() => {});
		wake = undefined;
		step = "done";
		window.scrollTo(0, 0);
	}

	async function importOne(r: Row): Promise<void> {
		if (!r.l.name?.trim()) {
			r.l.state = ImportResponseType.IMPORT_NOTFOUND;
			return;
		}
		// Svelte state is a proxy: send the plain object.
		const resp = await req.post<ImportResponse>(
			"/import",
			$state.snapshot(r.l),
		);
		if (resp.type === ImportResponseType.IMPORT_MULTI) {
			const results = sortByYear(resp.results ?? [], r.l.year);
			if (results.length === 0) {
				r.l.state = ImportResponseType.IMPORT_NOTFOUND;
				return;
			}
			const picked = await new Promise<Media | undefined>((done) => {
				choice = { row: r, results, done };
			});
			choice = undefined;
			const kind = picked ? getContentTypeFromMedia(picked) : undefined;
			if (!picked || !kind) {
				r.l.state = ImportResponseType.IMPORT_NOTFOUND;
				return;
			}
			r.l.type = kind;
			if (kind === "game") r.l.igdbId = picked.ids.igdb;
			else r.l.tmdbId = picked.ids.tmdb;
			return importOne(r);
		}
		if (resp.type === ImportResponseType.IMPORT_SUCCESS) {
			const m = resp.watchedEntry?.media;
			const y = m?.releaseDate ? new Date(m.releaseDate).getFullYear() : NaN;
			if (!isNaN(y)) r.l.year = y;
			const kind = m ? getContentTypeFromMedia(m) : undefined;
			if (kind) r.l.type = kind;
		}
		r.l.state = resp.type;
	}

	/** The title of the right year first, as upstream does. */
	function sortByYear(results: Media[], year: number | undefined) {
		if (!year) return results;
		const y = (m: Media) =>
			m.releaseDate ? new Date(m.releaseDate).getFullYear() : undefined;
		return [...results].sort(
			(a, b) => Number(y(b) === year) - Number(y(a) === year),
		);
	}

	function stop() {
		cancelled = true;
		// Waiting on a choice is waiting on nobody once the user has left.
		choice?.done(undefined);
	}

	function kindLabel(m: Media) {
		const k = getContentTypeFromMedia(m);
		return k === "movie"
			? t("m.import.movie")
			: k === "tv"
				? t("m.import.show")
				: k === "game"
					? t("m.import.game")
					: "";
	}

	function yearLabel(m: Media) {
		return m.releaseDate ? String(new Date(m.releaseDate).getFullYear()) : "";
	}

	function glyph(l: ImportedList) {
		switch (l.state) {
			case ImportResponseType.IMPORT_SUCCESS:
				return "✓";
			case ImportResponseType.IMPORT_EXISTS:
				return "=";
			case ImportResponseType.IMPORT_NOTFOUND:
				return "?";
			case ImportResponseType.IMPORT_FAILED:
				return "✕";
		}
		return "·";
	}

	beforeNavigate((nav) => {
		if (step !== "run") return;
		if (!confirm(t("m.import.confirmLeave"))) {
			nav.cancel();
			return;
		}
		stop();
	});

	onDestroy(() => {
		stop();
		wake?.release().catch(() => {});
	});
</script>

<svelte:head><title>{t("m.import.title")}</title></svelte:head>
<svelte:document onvisibilitychange={onVisible} />
<svelte:window
	onbeforeunload={(e) => {
		if (step === "run") e.preventDefault();
	}}
/>

{#snippet editor(r: Row)}
	<li class="row" class:bad={!valid(r.l)}>
		<div class="line">
			<input
				class="name"
				bind:value={r.l.name}
				placeholder={t("m.import.name")}
				aria-label={t("m.import.name")}
			/>
			<button
				class="plain x"
				aria-label={t("m.import.remove")}
				onclick={() => removeRow(r)}>✕</button
			>
		</div>
		<div class="line fields">
			{#if r.l.type === "game" || r.l.type === "tv_episode"}
				<span class="fixed"
					>{r.l.type === "game"
						? t("m.import.game")
						: t("m.import.episode")}</span
				>
			{:else}
				<div class="seg" role="group" aria-label={t("m.import.type")}>
					<button
						class="plain"
						class:on={r.l.type === "movie"}
						onclick={() => (r.l.type = "movie")}>{t("m.import.movie")}</button
					>
					<button
						class="plain"
						class:on={r.l.type === "tv"}
						onclick={() => (r.l.type = "tv")}>{t("m.import.show")}</button
					>
				</div>
			{/if}
			<input
				class="year"
				type="number"
				inputmode="numeric"
				placeholder={t("m.import.year")}
				aria-label={t("m.import.year")}
				bind:value={r.l.year}
			/>
			<select bind:value={r.l.status} aria-label={t("m.import.status")}>
				<option value={undefined}>{t("m.import.noStatus")}</option>
				{#each STATUSES as st (st)}
					<option value={st}>{statusLabels[st]}</option>
				{/each}
			</select>
			<input
				class="rating"
				type="number"
				inputmode="decimal"
				min="0"
				max="10"
				step="0.1"
				placeholder={t("m.import.rating")}
				aria-label={t("m.import.ratingOutOf10")}
				bind:value={r.l.rating}
			/>
		</div>
		{#if r.l.tmdbId || r.l.imdbId}
			<span class="ids">
				{#if r.l.tmdbId}TMDB {r.l.tmdbId}{/if}
				{#if r.l.imdbId}{r.l.tmdbId ? " · " : ""}{r.l.imdbId}{/if}
			</span>
		{/if}
	</li>
{/snippet}

<div class="m">
	{#if step === "pick"}
		<h1 class="norm">{t("m.import.title")}</h1>
		<p class="lead">
			{t("m.import.lead")}
		</p>

		{#if reading}
			<p class="msg">{t("m.import.reading")}</p>
		{/if}
		{#if readError}
			<p class="error">{readError}</p>
		{/if}

		<ul class="sources">
			{#each SOURCES as s (s.key)}
				<li>
					<!-- A label, so the whole row opens the picker: a bare file
					     input cannot be styled, and a button would need a script
					     to reach it. -->
					<label class:busy={reading}>
						<span class="label">{t(s.label)}</span>
						<span class="desc">{t(s.desc)}</span>
						<input
							type="file"
							accept={s.accept}
							multiple={s.multiple}
							disabled={reading}
							onchange={(e) => pickFiles(s, e.currentTarget)}
						/>
					</label>
				</li>
			{/each}
		</ul>

		<div class="note">
			<b>Trakt</b>{t("m.import.sep")}{t("m.import.traktNote")}
		</div>

		<div class="note">
			<b>Plex</b>{t("m.import.sep")}{t("m.import.plexNote")}
			<a href={resolve("/m/plex")}>{t("m.import.plexLink")}</a>
		</div>

		<a class="classic" href={resolve("/import")}>{t("m.import.classic")}</a>
	{:else if step === "review"}
		<div class="bar">
			<div class="title">
				<h1 class="norm">
					{t(rows.length > 1 ? "m.import.titlesMany" : "m.import.titlesOne", {
						n: rows.length,
					})}
				</h1>
				<span class="sub"
					>{t("m.import.from", { source: source ? t(source.label) : "" })}</span
				>
			</div>
			<button
				class="plain go"
				disabled={rows.length === 0 || invalid > 0}
				onclick={() => run()}>{t("m.import.title")}</button
			>
		</div>

		{#if invalid > 0}
			<p class="error">
				{t(invalid > 1 ? "m.import.invalidMany" : "m.import.invalidOne", {
					n: invalid,
				})}
			</p>
		{/if}

		<div class="tools">
			<select
				aria-label={t("m.import.statusForAll")}
				onchange={(e) => {
					setAllStatuses(e.currentTarget.value);
					e.currentTarget.value = "";
				}}
			>
				<option value="">{t("m.import.statusForAllOption")}</option>
				{#each STATUSES as st (st)}
					<option value={st}>{statusLabels[st]}</option>
				{/each}
			</select>
			{#if untyped > 0}
				<button
					class="plain chip"
					class:active={onlyUntyped}
					onclick={() => (onlyUntyped = !onlyUntyped)}
					>{t("m.import.untyped", { n: untyped })}</button
				>
			{/if}
			<button class="plain chip" onclick={() => (step = "pick")}
				>{t("m.import.otherFile")}</button
			>
		</div>

		{#if untyped > 0}
			<p class="hint">
				{t("m.import.untypedHint")}
			</p>
		{/if}

		<ul class="rows">
			{#each visible.slice(0, shown) as r (r.k)}
				{@render editor(r)}
			{/each}
		</ul>
		{#if visible.length > shown}
			<button class="plain more" onclick={() => (shown += PAGE)}
				>{t("m.import.showMore", {
					n: Math.min(PAGE, visible.length - shown),
					left: visible.length - shown,
				})}</button
			>
		{/if}
	{:else if step === "run"}
		<div class="bar">
			<div class="title">
				<h1 class="norm">{t("m.import.running")}</h1>
				<span class="sub"
					>{t("m.import.remaining", {
						done: processed,
						total: processed + queue.length,
						min: Math.ceil((queue.length * (PACE_MS + 500)) / 60000),
					})}</span
				>
			</div>
			<button class="plain stop" onclick={stop}>{t("m.import.stop")}</button>
		</div>
		<div class="progress">
			<span
				style:width="{(processed / Math.max(1, processed + queue.length)) *
					100}%"
			></span>
		</div>
		<p class="hint">{t("m.import.keepOpen")}</p>
		<ul class="log">
			{#each rows as r (r.k)}
				<li class:now={current === r.k} class:problem={isProblem(r.l)}>
					<span class="g">{current === r.k ? "…" : glyph(r.l)}</span>
					<span class="n">{r.l.name}</span>
					{#if r.l.year}<span class="y">{r.l.year}</span>{/if}
				</li>
			{/each}
		</ul>
	{:else}
		<h1 class="norm">{t("m.import.done")}</h1>
		<ul class="tally">
			<li>
				<b>{count.ok}</b>
				{t(count.ok > 1 ? "m.import.addedMany" : "m.import.addedOne")}
			</li>
			<li><b>{count.exists}</b> {t("m.import.exists")}</li>
			<li class:warn={count.missing > 0}>
				<b>{count.missing}</b>
				{t(count.missing > 1 ? "m.import.missingMany" : "m.import.missingOne")}
			</li>
			<li class:warn={count.failed > 0}>
				<b>{count.failed}</b>
				{t("m.import.failed")}
			</li>
		</ul>
		{#if queue.length > 0}
			<p class="hint">
				{t(
					queue.length > 1
						? "m.import.notProcessedMany"
						: "m.import.notProcessedOne",
					{ n: queue.length },
				)}
				<button class="plain link" onclick={() => run(queue)}
					>{t("m.import.resume")}</button
				>
			</p>
		{/if}

		{#if problems.length > 0}
			<h2 class="norm">{t("m.import.toRetry")}</h2>
			<p class="hint">
				{t("m.import.retryHint")}
			</p>
			<ul class="rows">
				{#each problems as r (r.k)}
					{@render editor(r)}
					<li class="find">
						<a
							href={`${resolve("/m/add")}?q=${encodeURIComponent(r.l.name ?? "")}`}
							>{t("m.import.searchFor", { name: r.l.name ?? "" })}</a
						>
					</li>
				{/each}
			</ul>
			<button
				class="plain go wide"
				disabled={problems.some((r) => !valid(r.l))}
				onclick={() => run(problems)}
				>{problems.length === 1
					? t("m.import.retryOne")
					: t("m.import.retryMany", { n: problems.length })}</button
			>
		{/if}

		<div class="end">
			<a class="go" href={resolve("/m")}>{t("m.import.seeList")}</a>
			<button class="plain chip" onclick={() => (step = "pick")}
				>{t("m.import.importAnother")}</button
			>
		</div>
	{/if}

	{#if choice}
		<div class="sheet-back"></div>
		<div class="sheet" role="dialog" aria-label={t("m.import.pickTitle")}>
			<h2 class="norm">
				{t("m.import.which", {
					name: choice.row.l.name ?? "",
					year: choice.row.l.year ? ` (${choice.row.l.year})` : "",
				})}
			</h2>
			<ul class="grid">
				{#each choice.results as m (`${m.type}-${m.ids?.tmdb ?? m.ids?.igdb}`)}
					<li>
						<button class="plain pick" onclick={() => choice?.done(m)}>
							<span class="art">
								{#if m.extPosterPath}
									<img
										src={"https://image.tmdb.org/t/p/w185" + m.extPosterPath}
										alt=""
										loading="lazy"
									/>
								{:else}
									<span class="no-poster">?</span>
								{/if}
							</span>
							<span class="cap">{m.name}</span>
							<span class="meta"
								>{[kindLabel(m), yearLabel(m)]
									.filter(Boolean)
									.join(" · ")}</span
							>
						</button>
					</li>
				{/each}
			</ul>
			<button class="plain skip" onclick={() => choice?.done(undefined)}
				>{t("m.import.noneOfThese")}</button
			>
		</div>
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

	h1 {
		font-size: 22px;
		margin: 0;
	}

	h2 {
		font-size: 17px;
		margin: 6px 0 0;
	}

	.lead,
	.hint,
	.msg {
		margin: 0;
		font-size: 14px;
		opacity: 0.8;
	}

	.error {
		margin: 0;
		padding: 10px 12px;
		border-radius: 10px;
		background-color: rgba(224, 108, 108, 0.15);
		color: #e06c6c;
		font-size: 14px;
	}

	ul {
		list-style: none;
		margin: 0;
		padding: 0;
	}

	.sources {
		display: flex;
		flex-flow: column;
		gap: 8px;

		label {
			display: flex;
			flex-flow: column;
			gap: 3px;
			padding: 13px 12px;
			background-color: $accent-color;
			border-radius: 10px;
			color: $text-color;
			cursor: pointer;

			&.busy {
				opacity: 0.5;
				cursor: progress;
			}
		}

		.label {
			font-weight: bold;
			font-size: 15px;
		}

		.desc {
			font-size: 13px;
			opacity: 0.75;
		}

		/* Hidden but still reachable: display:none would drop it from the
		   form, and some browsers then refuse to open the picker. */
		input {
			position: absolute;
			width: 1px;
			height: 1px;
			opacity: 0;
			pointer-events: none;
		}
	}

	.note {
		font-size: 13px;
		padding: 10px 12px;
		border-radius: 10px;
		border: 1px solid $accent-color;
		opacity: 0.85;

		a {
			color: $text-color;
		}
	}

	.classic {
		font-size: 13px;
		opacity: 0.7;
		color: $text-color;
	}

	/* The action stays in reach while scrolling a long list. */
	.bar {
		position: sticky;
		top: 0;
		z-index: 5;
		display: flex;
		align-items: center;
		gap: 10px;
		margin: -10px -10px 0;
		padding: 10px;
		background-color: $bg-color;

		.title {
			display: flex;
			flex-flow: column;
			min-width: 0;
		}

		.sub {
			font-size: 13px;
			opacity: 0.75;
		}

		button {
			margin-left: auto;
		}
	}

	.go,
	.stop {
		display: inline-block;
		width: max-content;
		cursor: pointer;
		padding: 10px 18px;
		border-radius: 10px;
		font-weight: bold;
		font-size: 15px;
		text-decoration: none;
	}

	.go {
		background-color: $text-color;
		color: $bg-color;
		border: none;

		&:disabled {
			opacity: 0.4;
		}

		&.wide {
			width: 100%;
		}
	}

	.stop {
		background-color: transparent;
		color: #e06c6c;
		border: 1px solid #e06c6c;
	}

	.tools {
		display: flex;
		flex-wrap: wrap;
		gap: 8px;
		align-items: center;

		select {
			padding: 8px 10px;
			background-color: $accent-color;
		}
	}

	/* No native select exists elsewhere in the app, so nothing styles one:
	   left alone it is drawn white on the dark theme. The global input rule
	   (2px black border, full width) does not fit a card either. 16px keeps
	   iOS from zooming the page on focus. */
	input,
	select {
		border: 1px solid rgba(128, 128, 128, 0.45);
		border-radius: 8px;
		color: $text-color;
		font-size: 16px;
		color-scheme: light dark;
	}

	.chip {
		padding: 8px 12px;
		border-radius: 999px;
		background-color: $accent-color;
		color: $text-color;
		font-size: 14px;
		border: none;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}
	}

	.rows {
		display: flex;
		flex-flow: column;
		gap: 8px;
	}

	.row {
		display: flex;
		flex-flow: column;
		gap: 8px;
		padding: 10px;
		background-color: $accent-color;
		border-radius: 10px;
		border: 1px solid transparent;

		&.bad {
			border-color: #e06c6c;
		}

		.line {
			display: flex;
			gap: 8px;
			align-items: center;
		}

		input,
		select {
			min-width: 0;
			width: auto;
			padding: 8px;
			background-color: $bg-color;
		}

		.name {
			flex: 1;
			font-weight: bold;
		}

		.x {
			flex: 0 0 auto;
			width: 36px;
			height: 36px;
			border: none;
			border-radius: 8px;
			background: transparent;
			color: $text-color;
			opacity: 0.6;
			font-size: 16px;
		}

		.fields {
			flex-wrap: wrap;
		}

		.year {
			width: 78px;
		}

		.rating {
			width: 70px;
		}

		select {
			flex: 1;
			min-width: 110px;
		}

		.fixed {
			font-size: 14px;
			opacity: 0.8;
			padding: 0 4px;
		}

		.ids {
			font-size: 12px;
			opacity: 0.55;
		}
	}

	.seg {
		display: flex;
		border-radius: 8px;
		overflow: hidden;
		border: 1px solid rgba(128, 128, 128, 0.5);

		button {
			padding: 7px 10px;
			border: none;
			background: transparent;
			color: $text-color;
			font-size: 14px;

			&.on {
				background-color: $text-color;
				color: $bg-color;
			}
		}
	}

	.more {
		padding: 12px;
		border-radius: 10px;
		background-color: $accent-color;
		color: $text-color;
		border: none;
	}

	.progress {
		height: 6px;
		border-radius: 3px;
		background-color: $accent-color;
		overflow: hidden;

		span {
			display: block;
			height: 100%;
			background-color: $text-color;
			transition: width 300ms ease;
		}
	}

	.log {
		display: flex;
		flex-flow: column;
		font-size: 14px;

		li {
			display: flex;
			gap: 10px;
			padding: 7px 4px;
			border-bottom: 1px solid $accent-color;
			opacity: 0.75;

			&.now {
				opacity: 1;
				font-weight: bold;
			}

			&.problem {
				color: #e06c6c;
				opacity: 1;
			}
		}

		.g {
			flex: 0 0 16px;
			text-align: center;
		}

		.n {
			flex: 1;
			min-width: 0;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}

		.y {
			opacity: 0.6;
		}
	}

	.tally {
		display: grid;
		grid-template-columns: 1fr 1fr;
		gap: 8px;

		li {
			padding: 12px;
			border-radius: 10px;
			background-color: $accent-color;
			font-size: 14px;

			b {
				display: block;
				font-size: 22px;
			}

			&.warn b {
				color: #e06c6c;
			}
		}
	}

	.find {
		margin: -4px 0 4px;
		padding: 0 10px;
		font-size: 14px;

		a {
			color: $text-color;
		}
	}

	.link {
		border: none;
		background: none;
		color: $text-color;
		text-decoration: underline;
		padding: 0;
		font-size: inherit;
	}

	.end {
		display: flex;
		flex-wrap: wrap;
		gap: 10px;
		align-items: center;
		margin-top: 8px;
	}

	// MobileNav sits at z-index 50; the sheet has to cover it.
	.sheet-back {
		position: fixed;
		inset: 0;
		background-color: rgba(0, 0, 0, 0.55);
		z-index: 60;
	}

	.sheet {
		position: fixed;
		left: 0;
		right: 0;
		bottom: 0;
		z-index: 61;
		display: flex;
		flex-flow: column;
		gap: 10px;
		max-height: 85vh;
		overflow-y: auto;
		padding: 14px 12px calc(12px + env(safe-area-inset-bottom));
		background-color: $accent-color;
		border-radius: 14px 14px 0 0;
		box-shadow: 0 -4px 20px rgba(0, 0, 0, 0.45);

		h2 {
			margin: 0;
		}
	}

	.grid {
		display: grid;
		grid-template-columns: repeat(auto-fill, minmax(100px, 1fr));
		gap: 10px;
	}

	.pick {
		display: flex;
		flex-flow: column;
		gap: 4px;
		width: 100%;
		padding: 0;
		border: none;
		background: none;
		color: $text-color;
		text-align: left;

		.art {
			display: flex;
			align-items: center;
			justify-content: center;
			aspect-ratio: 2 / 3;
			width: 100%;
			border-radius: 8px;
			overflow: hidden;
			background-color: rgba(128, 128, 128, 0.25);

			img {
				width: 100%;
				height: 100%;
				object-fit: cover;
			}
		}

		.cap {
			font-size: 13px;
			font-weight: bold;
			line-height: 1.2;
		}

		.meta {
			font-size: 12px;
			opacity: 0.7;
		}
	}

	.no-poster {
		font-size: 22px;
		opacity: 0.5;
	}

	.skip {
		padding: 12px;
		border-radius: 10px;
		border: 1px solid rgba(128, 128, 128, 0.5);
		background: transparent;
		color: $text-color;
		font-weight: bold;
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		.bar {
			margin: -16px -16px 0;
			padding: 16px;
		}

		.sources {
			display: grid;
			grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
			gap: 10px;
		}

		.tally {
			grid-template-columns: repeat(4, 1fr);
		}

		.grid {
			grid-template-columns: repeat(auto-fill, minmax(130px, 1fr));
		}

		.sheet {
			left: 50%;
			right: auto;
			bottom: auto;
			top: 50%;
			transform: translate(-50%, -50%);
			width: min(640px, calc(100% - 32px));
			max-height: 80vh;
			padding: 16px;
			border-radius: 14px;
			box-shadow: 0 10px 40px rgba(0, 0, 0, 0.5);
		}
	}

	@media (hover: hover) {
		.sources label:hover,
		.more:hover {
			/* Not $accent-color-hover: see /m/plus - it is a foreground colour. */
			background-color: rgba(128, 128, 128, 0.35);
		}
	}
</style>
