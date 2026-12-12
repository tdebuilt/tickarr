<script lang="ts">
	import { onDestroy, onMount } from "svelte";
	import { req } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import { stamp } from "@/lib/m/detail";
	import { t, type TranslationKey } from "@/lib/i18n";

	/**
	 * The Plex sync (server side: feature/plexwatch). The server reads a Plex
	 * account's watch history every 15 minutes; this page only says WHICH
	 * account is the user's, and shows how the last run went.
	 */
	interface PlexAccount {
		id: number;
		name: string;
	}

	interface PlexWatchState {
		configured: boolean;
		accounts: PlexAccount[];
		accountsError?: string;
		accountId: number;
		running: boolean;
		status: {
			lastRun?: string;
			error?: string;
			movies: number;
			shows: number;
			episodes: number;
			skipped: number;
		};
	}

	let st = $state<PlexWatchState | undefined>(undefined);
	let loadError = $state(false);
	let working = $state(false);
	let poll: ReturnType<typeof setInterval> | undefined;

	let linked = $derived(st?.accounts.find((a) => a.id === st?.accountId));

	async function load() {
		try {
			st = await req.get<PlexWatchState>("/plexwatch");
			loadError = false;
		} catch (e) {
			console.error("m/plex: load failed", e);
			loadError = true;
		}
		// The first run of a new link happens in the background: follow it.
		if (st?.running && !poll) {
			poll = setInterval(load, 3000);
		} else if (!st?.running && poll) {
			clearInterval(poll);
			poll = undefined;
		}
	}

	async function choose(id: number) {
		if (working || id === st?.accountId) return;
		working = true;
		try {
			st = await req.post<PlexWatchState>("/plexwatch/account", {
				accountId: id,
			});
			if (id) setTimeout(load, 1500);
		} catch (e) {
			console.error("m/plex: set account failed", e);
			notify({ type: "error", text: t("m.plex.saveFailed") });
		} finally {
			working = false;
		}
	}

	async function syncNow() {
		working = true;
		try {
			st = await req.post<PlexWatchState>("/plexwatch/sync");
		} catch (e) {
			console.error("m/plex: sync failed", e);
			notify({ type: "error", text: t("m.plex.syncFailed") });
		} finally {
			working = false;
		}
	}

	function plural(n: number, one: TranslationKey, many: TranslationKey) {
		return t(n > 1 ? many : one, { n });
	}

	onMount(load);
	onDestroy(() => poll && clearInterval(poll));
</script>

<svelte:head><title>{t("m.plex.title")}</title></svelte:head>

<div class="m">
	<h1 class="norm">{t("m.plex.title")}</h1>
	<p class="lead">
		{t("m.plex.lead")}
	</p>

	{#if loadError}
		<p class="error">{t("m.plex.loadFailed")}</p>
	{:else if !st}
		<p class="lead">{t("m.common.loading")}</p>
	{:else if !st.configured}
		<p class="note">
			{t("m.plex.notConfigured")}
		</p>
	{:else}
		<h2 class="norm">{t("m.plex.myAccount")}</h2>
		{#if st.accountsError}
			<p class="error">{t("m.plex.noAnswer", { error: st.accountsError })}</p>
		{/if}
		<ul class="accounts">
			{#each st.accounts as a (a.id)}
				<li>
					<button
						class="plain row"
						class:active={st.accountId === a.id}
						disabled={working}
						onclick={() => choose(a.id)}
					>
						<span>{a.name}</span>
						{#if st.accountId === a.id}<span class="mark">✓</span>{/if}
					</button>
				</li>
			{/each}
			<li>
				<button
					class="plain row"
					class:active={st.accountId === 0}
					disabled={working}
					onclick={() => choose(0)}
				>
					<span>{t("m.plex.none")}</span>
					{#if st.accountId === 0}<span class="mark">✓</span>{/if}
				</button>
			</li>
		</ul>
		<p class="hint">
			{t("m.plex.switchHint")}
		</p>

		{#if st.accountId}
			<h2 class="norm">{t("m.plex.lastSync")}</h2>
			<div class="card">
				{#if st.running}
					<p>{t("m.plex.running")}</p>
				{:else if st.status.lastRun}
					<p class="when">{stamp(st.status.lastRun)}</p>
					{#if st.status.error}
						<p class="error">{st.status.error}</p>
					{:else if st.status.movies + st.status.shows + st.status.episodes === 0}
						<p>{t("m.plex.nothingNew")}</p>
					{:else}
						<p>
							{[
								st.status.movies &&
									plural(
										st.status.movies,
										"m.plex.moviesOne",
										"m.plex.moviesMany",
									),
								st.status.shows &&
									plural(
										st.status.shows,
										"m.plex.showsOne",
										"m.plex.showsMany",
									),
								st.status.episodes &&
									plural(
										st.status.episodes,
										"m.plex.episodesOne",
										"m.plex.episodesMany",
									),
							]
								.filter(Boolean)
								.join(", ")}
						</p>
					{/if}
					{#if st.status.skipped}
						<p class="hint">
							{t("m.plex.skippedWhy", {
								count: plural(
									st.status.skipped,
									"m.plex.skippedOne",
									"m.plex.skippedMany",
								),
							})}
						</p>
					{/if}
				{:else}
					<p>{t("m.plex.notYet")}</p>
				{/if}
				<button
					class="plain go"
					disabled={working || st.running}
					onclick={syncNow}>{working ? "…" : t("m.plex.syncNow")}</button
				>
			</div>
			{#if linked}
				<p class="hint">{t("m.plex.linked", { name: linked.name })}</p>
			{/if}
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

	h1 {
		font-size: 22px;
		margin: 0;
	}

	h2 {
		font-size: 17px;
		margin: 8px 0 0;
	}

	p {
		margin: 0;
	}

	.lead,
	.hint {
		font-size: 14px;
		opacity: 0.8;
	}

	.hint {
		font-size: 13px;
	}

	.error {
		padding: 10px 12px;
		border-radius: 10px;
		background-color: rgba(224, 108, 108, 0.15);
		color: #e06c6c;
		font-size: 14px;
	}

	.note {
		font-size: 14px;
		padding: 10px 12px;
		border-radius: 10px;
		border: 1px solid $accent-color;
	}

	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 6px;
	}

	.row {
		display: flex;
		align-items: center;
		justify-content: space-between;
		width: 100%;
		padding: 13px 12px;
		border: none;
		border-radius: 10px;
		background-color: $accent-color;
		color: $text-color;
		font-size: 15px;
		font-weight: bold;
		text-align: left;
		cursor: pointer;

		&.active {
			background-color: $text-color;
			color: $bg-color;
		}

		&:disabled {
			opacity: 0.6;
		}
	}

	.card {
		display: flex;
		flex-flow: column;
		gap: 8px;
		padding: 12px;
		border-radius: 10px;
		background-color: $accent-color;
		font-size: 15px;

		.when {
			font-size: 13px;
			opacity: 0.7;
		}
	}

	.go {
		align-self: flex-start;
		margin-top: 4px;
		padding: 10px 16px;
		border: none;
		border-radius: 10px;
		background-color: $text-color;
		color: $bg-color;
		font-weight: bold;
		font-size: 15px;
		cursor: pointer;

		&:disabled {
			opacity: 0.4;
		}
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}
	}
</style>
