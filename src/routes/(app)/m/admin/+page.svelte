<script lang="ts">
	import { t, locale, type TranslationKey } from "@/lib/i18n";
	import { resolve } from "$app/paths";
	import { store } from "@/store.svelte";
	import { getServerFeatures, req } from "@/lib/util/api";
	import { ReqerError } from "@/lib/util/fetch";
	import { notify } from "@/lib/util/notify";
	import {
		parseTokenPayload,
		shortDate,
		userHasPermission,
	} from "@/lib/util/helpers";
	import {
		UserPermission,
		UserType,
		type ManagedUser,
		type ServerConfig,
		type TMDBRegions,
	} from "@/types";

	/**
	 * Administration on a phone: what the classic /server and /manage_users are
	 * used for day to day - sign-ups, default country, debug, who may do what.
	 * Sonarr, Radarr, Jellyfin, Twitch, header auth, the TMDB key and the task
	 * schedule stay on the classic page, linked at the bottom: rare, and some of
	 * them carry secrets this screen has no reason to display.
	 *
	 * ⛔ The Plex host is shown, never edited here: Watcharr remembers the Plex
	 * machine, and pointing it elsewhere breaks the link of every account.
	 */
	interface ServerStats {
		users: number;
		watchedMovies: number;
		watchedShows: number;
		watchedSeasons: number;
		activities: number;
	}

	type ConfigToggle = {
		key: "SIGNUP_ENABLED" | "DEBUG";
		label: TranslationKey;
		desc: TranslationKey;
	};

	const TOGGLES: ConfigToggle[] = [
		{
			key: "SIGNUP_ENABLED",
			label: "m.admin.signup",
			desc: "m.admin.signupDesc",
		},
		{
			key: "DEBUG",
			label: "m.admin.debug",
			desc: "m.admin.debugDesc",
		},
	];

	const PERMS: {
		bit: UserPermission;
		label: TranslationKey;
		desc: TranslationKey;
	}[] = [
		{
			bit: UserPermission.PERM_ADMIN,
			label: "m.admin.admin",
			desc: "m.admin.adminDesc",
		},
		{
			bit: UserPermission.PERM_REQUEST_CONTENT,
			label: "m.admin.request",
			desc: "m.admin.requestDesc",
		},
		{
			bit: UserPermission.PERM_REQUEST_CONTENT_AUTO_APPROVE,
			label: "m.admin.autoApprove",
			desc: "m.admin.autoApproveDesc",
		},
	];

	let TYPES: Record<number, string> = $derived({
		[UserType.Watcharr]: t("m.admin.localAccount"),
		[UserType.Jellyfin]: "Jellyfin",
		[UserType.Plex]: "Plex",
		[UserType.Proxy]: "Proxy",
	});

	let isAdmin = $derived(
		!!store.userInfo &&
			userHasPermission(store.userInfo.permissions, UserPermission.PERM_ADMIN),
	);
	let me = parseTokenPayload()?.userId;

	let config = $state<ServerConfig | undefined>();
	let stats = $state<ServerStats | undefined>();
	let users = $state<ManagedUser[]>([]);
	let countries = $state<{ id: string; name: string }[]>([]);
	let loadError = $state("");
	let busy = $state<Record<string, boolean>>({});
	let open = $state<number | undefined>();

	async function load() {
		try {
			const [c, s, u] = await Promise.all([
				req.get<ServerConfig>("/server/config"),
				req.get<ServerStats>("/server/stats"),
				req.get<ManagedUser[]>("/server/users"),
			]);
			config = c;
			stats = s;
			users = u.sort((a, b) => a.id - b.id);
			loadError = "";
		} catch (e) {
			console.error("m/admin: load failed", e);
			loadError = ReqerError.getMsg(e, t("m.admin.loadFailed"));
		}
		try {
			const r = await req.get<TMDBRegions>("/content/regions");
			let names: Intl.DisplayNames | undefined;
			try {
				names = new Intl.DisplayNames([locale()], { type: "region" });
			} catch {
				names = undefined;
			}
			countries = r.results
				.map((c) => ({
					id: c.iso_3166_1,
					name: names?.of(c.iso_3166_1) ?? c.english_name,
				}))
				.sort((a, b) => a.name.localeCompare(b.name, locale()));
		} catch (e) {
			console.error("m/admin: regions failed", e);
		}
	}

	/** Same endpoint and body as the classic page. */
	async function setConfig<
		K extends "SIGNUP_ENABLED" | "DEBUG" | "DEFAULT_COUNTRY",
	>(key: K, value: ServerConfig[K]) {
		if (!config) return;
		const before = config[key];
		config[key] = value;
		busy[key] = true;
		try {
			await req.postWhole<object>("/server/config", { key, value });
			notify({ text: t("m.admin.saved"), type: "success" });
			// Sign-up availability is also cached in the features store.
			if (key === "SIGNUP_ENABLED") getServerFeatures();
		} catch (e) {
			console.error("m/admin: config update failed", e);
			config[key] = before;
			notify({
				text: ReqerError.getMsg(e, t("m.admin.saveFailed")),
				type: "error",
			});
		} finally {
			busy[key] = false;
		}
	}

	/** The bit itself, not userHasPermission: that one says yes to everything for an admin. */
	function has(u: ManagedUser, bit: UserPermission) {
		return (u.permissions & bit) === bit;
	}

	async function togglePerm(u: ManagedUser, bit: UserPermission) {
		const before = u.permissions;
		let next = u.permissions ^ bit;
		// PERM_NONE only means "nothing else": drop it once something is granted.
		if (next & ~UserPermission.PERM_NONE) next &= ~UserPermission.PERM_NONE;
		u.permissions = next;
		busy[`u${u.id}`] = true;
		try {
			await req.post(`/server/users/${u.id}`, { permissions: next });
			if (!(next & ~UserPermission.PERM_NONE))
				u.permissions = UserPermission.PERM_NONE;
			notify({ text: t("m.admin.permsSaved"), type: "success" });
		} catch (e) {
			console.error("m/admin: user update failed", e);
			u.permissions = before;
			notify({
				text: ReqerError.getMsg(e, t("m.admin.saveFailed")),
				type: "error",
			});
		} finally {
			busy[`u${u.id}`] = false;
		}
	}

	function roleOf(u: ManagedUser) {
		if (has(u, UserPermission.PERM_ADMIN)) return t("m.admin.admin");
		if (has(u, UserPermission.PERM_REQUEST_CONTENT))
			return t("m.admin.canRequest");
		return t("m.admin.user");
	}

	$effect(() => {
		if (isAdmin) load();
	});
</script>

<svelte:head><title>{t("m.admin.title")}</title></svelte:head>

<div class="m">
	<h1 class="norm">{t("m.admin.title")}</h1>

	{#if !store.userInfo}
		<p class="hint">{t("m.common.loading")}</p>
	{:else if !isAdmin}
		<p class="note">{t("m.admin.adminsOnly")}</p>
	{:else if loadError}
		<p class="error">{loadError}</p>
	{:else if !config}
		<p class="hint">{t("m.common.loading")}</p>
	{:else}
		<div class="cols">
			<section>
				{#if stats}
					<div class="stats">
						<div><b>{stats.users}</b><span>{t("m.admin.accounts")}</span></div>
						<div>
							<b>{stats.watchedMovies}</b><span>{t("m.admin.movies")}</span>
						</div>
						<div>
							<b>{stats.watchedShows}</b><span>{t("m.admin.shows")}</span>
						</div>
						<div>
							<b>{stats.activities}</b><span>{t("m.admin.activities")}</span>
						</div>
					</div>
				{/if}

				<h2 class="norm">{t("m.admin.server")}</h2>
				<div class="card">
					{#each TOGGLES as o (o.key)}
						<label class="toggle">
							<span class="text">
								<span class="label">{t(o.label)}</span>
								<span class="desc">{t(o.desc)}</span>
							</span>
							<input
								type="checkbox"
								role="switch"
								checked={!!config[o.key]}
								disabled={busy[o.key]}
								onchange={(e) => setConfig(o.key, e.currentTarget.checked)}
							/>
						</label>
					{/each}
					<label class="field">
						<span class="label">{t("m.admin.country")}</span>
						<select
							value={config.DEFAULT_COUNTRY ?? ""}
							disabled={busy.DEFAULT_COUNTRY || countries.length === 0}
							onchange={(e) =>
								setConfig("DEFAULT_COUNTRY", e.currentTarget.value)}
						>
							{#if countries.length === 0}
								<option value={config.DEFAULT_COUNTRY ?? ""}
									>{config.DEFAULT_COUNTRY ?? "…"}</option
								>
							{/if}
							{#each countries as c (c.id)}
								<option value={c.id}>{c.name}</option>
							{/each}
						</select>
						<span class="desc">{t("m.admin.countryDesc")}</span>
					</label>
					<div class="field">
						<span class="label">{t("m.admin.plexServer")}</span>
						<span class="mono"
							>{config.PLEX_HOST || t("m.admin.notConfigured")}</span
						>
						<span class="desc">
							{#if config.PLEX_MACHINE_ID}{t("m.admin.linked")}{/if}
							{t("m.admin.plexDesc", { app: t("m.app.name") })}
						</span>
					</div>
				</div>
			</section>

			<section>
				<h2 class="norm">{t("m.admin.users")}</h2>
				<ul class="users">
					{#each users as u (u.id)}
						<li class="card">
							<button
								class="plain head"
								onclick={() => (open = open === u.id ? undefined : u.id)}
							>
								<span class="initial">{u.username.charAt(0).toUpperCase()}</span
								>
								<span class="who">
									<span class="label"
										>{u.username}{#if u.id === me}<span class="tag"
												>{t("m.admin.me")}</span
											>{/if}</span
									>
									<span class="desc">
										{roleOf(u)} · {TYPES[u.type] ?? "?"} · {t("m.admin.since", {
											date: shortDate(new Date(u.createdAt), "full"),
										})}{u.private ? t("m.admin.private") : ""}
									</span>
								</span>
								<span class="chev">{open === u.id ? "▾" : "›"}</span>
							</button>
							{#if open === u.id}
								{#each PERMS as p (p.bit)}
									{@const self =
										u.id === me && p.bit === UserPermission.PERM_ADMIN}
									{@const implied =
										p.bit !== UserPermission.PERM_ADMIN &&
										has(u, UserPermission.PERM_ADMIN)}
									<label class="toggle" class:dim={self || implied}>
										<span class="text">
											<span class="label">{t(p.label)}</span>
											<span class="desc">
												{#if self}
													{t("m.admin.selfLock")}
												{:else if implied}
													{t("m.admin.implied")}
												{:else}
													{t(p.desc)}
												{/if}
											</span>
										</span>
										<input
											type="checkbox"
											role="switch"
											checked={has(u, p.bit) || implied}
											disabled={self || implied || busy[`u${u.id}`]}
											onchange={() => togglePerm(u, p.bit)}
										/>
									</label>
								{/each}
							{/if}
						</li>
					{/each}
				</ul>
				<p class="hint">
					{t("m.admin.classicHint")}
				</p>
			</section>
		</div>

		<h2 class="norm">{t("m.admin.advanced")}</h2>
		<div class="card">
			<a class="line" href={resolve("/server")}>
				<span class="text">
					<span class="label">{t("m.admin.serverClassic")}</span>
					<span class="desc">{t("m.admin.serverClassicDesc")}</span>
				</span>
				<span class="chev">›</span>
			</a>
			<a class="line" href={resolve("/manage_users")}>
				<span class="text">
					<span class="label">{t("m.admin.usersClassic")}</span>
					<span class="desc">{t("m.admin.usersClassicDesc")}</span>
				</span>
				<span class="chev">›</span>
			</a>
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
		margin: 8px 0 0;
	}

	p {
		margin: 0;
	}

	section {
		display: flex;
		flex-flow: column;
		gap: 12px;
		min-width: 0;
	}

	.cols {
		display: flex;
		flex-flow: column;
		gap: 12px;
	}

	.hint {
		font-size: 13px;
		opacity: 0.75;
	}

	.note {
		font-size: 14px;
		padding: 10px 12px;
		border-radius: 10px;
		border: 1px solid $accent-color;
	}

	.error {
		padding: 10px 12px;
		border-radius: 10px;
		background-color: rgba(224, 108, 108, 0.15);
		color: #e06c6c;
		font-size: 14px;
	}

	.stats {
		display: grid;
		grid-template-columns: repeat(2, 1fr);
		gap: 8px;

		div {
			display: flex;
			flex-flow: column;
			gap: 2px;
			padding: 10px 12px;
			border-radius: 10px;
			background-color: $accent-color;
		}

		b {
			font-size: 20px;
		}

		span {
			font-size: 13px;
			opacity: 0.75;
		}
	}

	.card {
		display: flex;
		flex-flow: column;
		border-radius: 10px;
		background-color: $accent-color;
		overflow: hidden;

		& > :not(:first-child) {
			border-top: 1px solid rgba(128, 128, 128, 0.25);
		}
	}

	.field {
		display: flex;
		flex-flow: column;
		gap: 6px;
		padding: 12px;
	}

	.label {
		font-weight: bold;
		font-size: 15px;
	}

	.desc {
		font-size: 13px;
		opacity: 0.75;
	}

	.mono {
		font-family: monospace;
		font-size: 14px;
		word-break: break-all;
	}

	.tag {
		margin-left: 6px;
		padding: 1px 6px;
		border-radius: 6px;
		font-size: 11px;
		font-weight: normal;
		background-color: rgba(128, 128, 128, 0.3);
	}

	select {
		font-size: 16px;
		padding: 8px 10px;
		border-radius: 8px;
		border: 1px solid rgba(128, 128, 128, 0.4);
		background-color: $bg-color;
		color: $text-color;
		color-scheme: light dark;
	}

	.text {
		display: flex;
		flex-flow: column;
		gap: 3px;
		flex: 1;
		min-width: 0;
	}

	.toggle {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px;
		cursor: pointer;

		&.dim {
			cursor: default;

			.label {
				opacity: 0.6;
			}
		}

		input {
			appearance: none;
			flex-shrink: 0;
			position: relative;
			width: 46px;
			height: 28px;
			margin: 0;
			border-radius: 14px;
			background-color: rgba(128, 128, 128, 0.45);
			cursor: pointer;
			transition: background-color 150ms;

			&::after {
				content: "";
				position: absolute;
				top: 3px;
				left: 3px;
				width: 22px;
				height: 22px;
				border-radius: 50%;
				background-color: white;
				transition: transform 150ms;
			}

			&:checked {
				background-color: $success;

				&::after {
					transform: translateX(18px);
				}
			}

			&:disabled {
				opacity: 0.5;
				cursor: default;
			}
		}
	}

	.users {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 8px;
	}

	.head {
		display: flex;
		align-items: center;
		gap: 12px;
		width: 100%;
		padding: 12px;
		border: none;
		background: transparent;
		color: $text-color;
		text-align: left;
		cursor: pointer;

		.who {
			display: flex;
			flex-flow: column;
			gap: 3px;
			flex: 1;
			min-width: 0;
		}
	}

	.initial {
		flex-shrink: 0;
		display: grid;
		place-items: center;
		width: 36px;
		height: 36px;
		border-radius: 50%;
		background-color: $text-color;
		color: $bg-color;
		font-weight: bold;
	}

	.chev {
		opacity: 0.6;
	}

	.line {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px;
		color: $text-color;
		text-decoration: none;
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		.stats {
			grid-template-columns: repeat(4, 1fr);
		}
	}

	@media (min-width: 1000px) {
		.m {
			max-width: 1180px;
		}

		.cols {
			display: grid;
			grid-template-columns: 1fr 1fr;
			gap: 20px;
			align-items: start;
		}
	}

	@media (hover: hover) {
		.line:hover,
		.head:hover {
			background-color: rgba(128, 128, 128, 0.35);
		}
	}
</style>
