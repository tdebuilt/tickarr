<script lang="ts">
	import { t, locale, type TranslationKey } from "@/lib/i18n";
	import { goto } from "$app/navigation";
	import { resolve } from "$app/paths";
	import { store } from "@/store.svelte";
	import { changeUserPassword, req, updateUserSetting } from "@/lib/util/api";
	import { ReqerError } from "@/lib/util/fetch";
	import { notify } from "@/lib/util/notify";
	import { toggleTheme } from "@/lib/util/theme";
	import { clearWatcharrData } from "@/lib/logout";
	import UserAvatar from "@/lib/img/UserAvatar.svelte";
	import ProxyUserLogoutModal from "@/lib/logout/ProxyUserLogoutModal.svelte";
	import {
		UserType,
		type Image,
		type Language,
		type Profile,
		type TMDBRegions,
		type Theme,
		type UserSettings,
	} from "@/types";

	/**
	 * "Moi": the classic /profile, on a phone. Everything is saved the moment it
	 * changes, through the same updateUserSetting the classic page uses, so the
	 * two can never disagree. The rating setting is left out on purpose - no
	 * title is rated on this instance and the user does not want ratings.
	 */
	type Toggle = {
		key: keyof Pick<
			UserSettings,
			| "private"
			| "privateThoughts"
			| "hideSpoilers"
			| "automateShowStatuses"
			| "includePreviouslyWatched"
		>;
		label: TranslationKey;
		desc: TranslationKey;
		tag?: TranslationKey;
	};

	const PRIVACY: Toggle[] = [
		{
			key: "private",
			label: "m.me.toggle.private",
			desc: "m.me.toggle.privateDesc",
		},
		{
			key: "privateThoughts",
			label: "m.me.toggle.privateThoughts",
			desc: "m.me.toggle.privateThoughtsDesc",
		},
		{
			key: "hideSpoilers",
			label: "m.me.toggle.hideSpoilers",
			desc: "m.me.toggle.hideSpoilersDesc",
		},
	];

	const SHOWS: Toggle[] = [
		{
			key: "automateShowStatuses",
			label: "m.me.toggle.automateShowStatuses",
			desc: "m.me.toggle.automateShowStatusesDesc",
			tag: "m.me.experimental",
		},
		{
			key: "includePreviouslyWatched",
			label: "m.me.toggle.includePreviouslyWatched",
			desc: "m.me.toggle.includePreviouslyWatchedDesc",
		},
	];

	const THEMES: { id: Theme; label: TranslationKey }[] = [
		{ id: "system", label: "m.me.themeSystem" },
		{ id: "light", label: "m.me.themeLight" },
		{ id: "dark", label: "m.me.themeDark" },
	];

	const LANGUAGES: { id: Language; label: string }[] = [
		{ id: "fr", label: "Français" },
		{ id: "en", label: "English" },
		{ id: "de", label: "Deutsch" },
	];

	let user = $derived(store.userInfo);
	let settings = $derived(store.userSettings);
	let busy = $state<Record<string, boolean>>({});
	let profile = $state<Profile | undefined>();
	let countries = $state<{ id: string; name: string }[]>([]);
	let proxyLogoutShown = $state(false);

	let pwOpen = $state(false);
	let pw = $state({ current: "", next: "", again: "" });
	let pwError = $state("");
	let pwBusy = $state(false);

	// Plex and Jellyfin accounts have their password elsewhere.
	let canChangePassword = $derived(
		!!user && user.type !== UserType.Plex && user.type !== UserType.Jellyfin,
	);

	function set<K extends keyof UserSettings>(key: K, value: UserSettings[K]) {
		busy[key] = true;
		updateUserSetting(key, value, () => {
			busy[key] = false;
		});
	}

	async function loadProfile() {
		try {
			profile = await req.get<Profile>("/profile");
		} catch (e) {
			console.error("m/moi: profile failed", e);
		}
	}

	async function loadCountries() {
		try {
			const r = await req.get<TMDBRegions>("/content/regions");
			// TMDB only names countries in English: the browser knows them in
			// the user's language.
			let names: Intl.DisplayNames | undefined;
			try {
				names = new Intl.DisplayNames([locale()], {
					type: "region",
				});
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
			console.error("m/moi: regions failed", e);
		}
	}

	function saveBio(ev: FocusEvent & { currentTarget: HTMLTextAreaElement }) {
		const bio = ev.currentTarget.value;
		if (!user || bio === (user.bio ?? "")) return;
		req
			.post("/user/bio", { newBio: bio })
			.then(() => {
				if (user) user.bio = bio;
				notify({ text: t("m.me.bioSaved"), type: "success" });
			})
			.catch((err) => {
				notify({
					text: ReqerError.getMsg(err, t("m.me.saveFailed")),
					type: "error",
				});
			});
	}

	function avatarDropped(ev: Event) {
		const files = (ev.currentTarget as HTMLInputElement)?.files;
		if (!files || files.length <= 0) return;
		const nid = notify({ text: t("m.me.avatarSending"), type: "loading" });
		const fd = new FormData();
		fd.append("avatar", files[0]);
		req
			.post<Image>("/user/avatar", fd)
			.then((r) => {
				if (user) user.avatar = r;
				notify({ id: nid, text: t("m.me.avatarChanged"), type: "success" });
			})
			.catch((err) => {
				notify({
					id: nid,
					text: ReqerError.getMsg(err, t("m.me.sendFailed")),
					type: "error",
				});
			});
	}

	function changePassword() {
		pwError = "";
		if (!pw.current || !pw.next || !pw.again) {
			pwError = t("m.me.pwAllFields");
			return;
		}
		if (pw.next !== pw.again) {
			pwError = t("m.me.pwMismatch");
			return;
		}
		pwBusy = true;
		changeUserPassword(pw.current, pw.next, (err) => {
			pwBusy = false;
			if (err) {
				pwError = err;
				return;
			}
			pw = { current: "", next: "", again: "" };
			pwOpen = false;
		});
	}

	async function exportList() {
		const nid = notify({ text: t("m.me.exporting"), type: "loading" });
		try {
			const r = await req.get<unknown[]>("/watched");
			if (!r || r.length <= 0) {
				notify({ id: nid, text: t("m.me.listEmpty"), type: "error" });
				return;
			}
			const file = new Blob([JSON.stringify(r, undefined, 2)], {
				type: "application/json",
			});
			const a = document.createElement("a");
			a.href = URL.createObjectURL(file);
			a.download = "watcharr-export.json";
			a.click();
			notify({ id: nid, text: t("m.me.exported"), type: "success" });
		} catch (e) {
			console.error("m/moi: export failed", e);
			notify({ id: nid, text: t("m.me.exportFailed"), type: "error" });
		}
	}

	function logout() {
		if (user?.type === UserType.Proxy) {
			proxyLogoutShown = true;
			return;
		}
		clearWatcharrData();
		goto(resolve("/login"));
	}

	/** Minutes as "3 j 4 h", "5 h 20" or "40 min". */
	function runtime(m: number) {
		if (!m) return "—";
		const d = Math.floor(m / 1440);
		const h = Math.floor((m % 1440) / 60);
		const min = Math.round(m % 60);
		if (d) return t("m.me.runtimeDays", { d, h });
		if (h)
			return t("m.me.runtimeHours", { h, min: String(min).padStart(2, "0") });
		return t("m.me.runtimeMin", { min });
	}

	function joined(d: Date | string) {
		return new Date(d).toLocaleDateString(locale(), {
			month: "long",
			year: "numeric",
		});
	}

	$effect(() => {
		loadProfile();
	});

	$effect(() => {
		// Reload the country names when the language changes.
		void settings?.language;
		loadCountries();
	});
</script>

<svelte:head><title>{t("m.me.title")}</title></svelte:head>

<div class="m">
	<div class="who">
		<div class="avatar"><UserAvatar img={user?.avatar} {avatarDropped} /></div>
		<div class="names">
			<h1 class="norm">{user?.username ?? "…"}</h1>
			<textarea
				rows="2"
				placeholder={t("m.me.bioPlaceholder")}
				value={user?.bio ?? ""}
				onblur={saveBio}></textarea>
		</div>
	</div>

	{#if profile}
		<div class="stats">
			<div>
				<b>{profile.moviesWatched}</b><span>{t("m.me.moviesSeen")}</span>
			</div>
			<div><b>{profile.showsWatched}</b><span>{t("m.me.showsSeen")}</span></div>
			<div>
				<b>{runtime(profile.moviesWatchedRuntime)}</b><span
					>{t("m.me.onMovies")}</span
				>
			</div>
			<div>
				<b>{runtime(profile.showsWatchedRuntime)}</b><span
					>{t("m.me.onShows")}</span
				>
			</div>
		</div>
		<p class="hint">
			{t("m.me.memberSince", { date: joined(profile.joined) })}
		</p>
	{/if}

	<h2 class="norm">{t("m.me.display")}</h2>
	<div class="card">
		<div class="field">
			<span class="label">{t("m.me.theme")}</span>
			<div class="seg">
				{#each THEMES as th (th.id)}
					<button
						class="plain"
						class:on={store.appTheme === th.id}
						onclick={() => toggleTheme(th.id)}>{t(th.label)}</button
					>
				{/each}
			</div>
		</div>
		<label class="field">
			<span class="label">{t("m.me.language")}</span>
			<select
				value={settings?.language ?? "en"}
				disabled={busy.language}
				onchange={(e) => set("language", e.currentTarget.value as Language)}
			>
				{#each LANGUAGES as l (l.id)}
					<option value={l.id}>{l.label}</option>
				{/each}
			</select>
			<span class="desc">{t("m.me.languageDesc")}</span>
		</label>
		<label class="field">
			<span class="label">{t("m.me.country")}</span>
			<select
				value={settings?.country ?? ""}
				disabled={busy.country || countries.length === 0}
				onchange={(e) => set("country", e.currentTarget.value)}
			>
				{#if countries.length === 0}
					<option value={settings?.country ?? ""}
						>{settings?.country ?? "…"}</option
					>
				{/if}
				{#each countries as c (c.id)}
					<option value={c.id}>{c.name}</option>
				{/each}
			</select>
			<span class="desc">{t("m.me.countryDesc")}</span>
		</label>
	</div>

	<h2 class="norm">{t("m.me.privacy")}</h2>
	<div class="card">
		{#each PRIVACY as o (o.key)}
			{#if o.key !== "privateThoughts" || !settings?.private}
				{@render toggle(o)}
			{/if}
		{/each}
	</div>

	<h2 class="norm">{t("m.me.shows")}</h2>
	<div class="card">
		{#each SHOWS as o (o.key)}
			{@render toggle(o)}
		{/each}
	</div>

	<h2 class="norm">{t("m.me.account")}</h2>
	<div class="card">
		<a class="line" href={resolve("/m/plex")}>
			<span>{t("m.me.plex")}</span><span class="chev">›</span>
		</a>
		<a class="line" href={resolve("/m/import")}>
			<span>{t("m.me.import")}</span><span class="chev">›</span>
		</a>
		<button class="plain line" onclick={exportList}>
			<span>{t("m.me.export")}</span><span class="chev">↓</span>
		</button>
		{#if canChangePassword}
			<button class="plain line" onclick={() => (pwOpen = !pwOpen)}>
				<span>{t("m.me.changePw")}</span><span class="chev"
					>{pwOpen ? "▾" : "›"}</span
				>
			</button>
			{#if pwOpen}
				<form
					class="pw"
					onsubmit={(e) => {
						e.preventDefault();
						changePassword();
					}}
				>
					<input
						type="text"
						autocomplete="username"
						value={user?.username}
						hidden
					/>
					<input
						type="password"
						autocomplete="current-password"
						placeholder={t("m.me.pwCurrent")}
						bind:value={pw.current}
					/>
					<input
						type="password"
						autocomplete="new-password"
						placeholder={t("m.me.pwNew")}
						bind:value={pw.next}
					/>
					<input
						type="password"
						autocomplete="new-password"
						placeholder={t("m.me.pwAgain")}
						bind:value={pw.again}
					/>
					{#if pwError}<p class="error">{pwError}</p>{/if}
					<button class="plain go" type="submit" disabled={pwBusy}
						>{pwBusy ? "…" : t("m.me.pwSubmit")}</button
					>
				</form>
			{/if}
		{/if}
		<button class="plain line danger" onclick={logout}>
			<span>{t("m.me.logout")}</span>
		</button>
	</div>
</div>

{#snippet toggle(o: Toggle)}
	<label class="toggle">
		<span class="text">
			<span class="label"
				>{t(o.label)}{#if o.tag}<span class="tag">{t(o.tag)}</span>{/if}</span
			>
			<span class="desc">{t(o.desc)}</span>
		</span>
		<input
			type="checkbox"
			role="switch"
			checked={!!settings?.[o.key]}
			disabled={busy[o.key]}
			onchange={(e) => set(o.key, e.currentTarget.checked)}
		/>
	</label>
{/snippet}

{#if proxyLogoutShown}
	<ProxyUserLogoutModal onClose={() => (proxyLogoutShown = false)} />
{/if}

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
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	h2 {
		font-size: 17px;
		margin: 8px 0 0;
	}

	p {
		margin: 0;
	}

	.hint {
		font-size: 13px;
		opacity: 0.75;
	}

	.error {
		padding: 8px 10px;
		border-radius: 8px;
		background-color: rgba(224, 108, 108, 0.15);
		color: #e06c6c;
		font-size: 14px;
	}

	.who {
		display: flex;
		gap: 14px;
		align-items: center;

		.avatar {
			flex-shrink: 0;
			width: 72px;
		}

		.names {
			display: flex;
			flex-flow: column;
			gap: 4px;
			min-width: 0;
			flex: 1;
		}

		textarea {
			resize: none;
			font-size: 16px;
			padding: 6px 8px;
			border-radius: 8px;
			border: 1px solid transparent;
			background: transparent;
			color: $text-color;
			opacity: 0.85;

			&:focus {
				border-color: $accent-color;
				background-color: $bg-color;
				opacity: 1;
			}
		}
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

	select {
		font-size: 16px;
		padding: 8px 10px;
		border-radius: 8px;
		border: 1px solid rgba(128, 128, 128, 0.4);
		background-color: $bg-color;
		color: $text-color;
		color-scheme: light dark;
	}

	.seg {
		display: flex;
		gap: 4px;
		padding: 3px;
		border-radius: 10px;
		background-color: $bg-color;

		button {
			flex: 1;
			padding: 8px 0;
			border: none;
			border-radius: 8px;
			background: transparent;
			color: $text-color;
			font-size: 15px;
			cursor: pointer;

			&.on {
				background-color: $text-color;
				color: $bg-color;
				font-weight: bold;
			}
		}
	}

	.toggle {
		display: flex;
		align-items: center;
		gap: 12px;
		padding: 12px;
		cursor: pointer;

		.text {
			display: flex;
			flex-flow: column;
			gap: 3px;
			flex: 1;
		}

		.tag {
			margin-left: 6px;
			padding: 1px 6px;
			border-radius: 6px;
			font-size: 11px;
			font-weight: normal;
			background-color: rgba(128, 128, 128, 0.3);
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
			}
		}
	}

	.line {
		display: flex;
		align-items: center;
		justify-content: space-between;
		width: 100%;
		padding: 14px 12px;
		border: none;
		background: transparent;
		color: $text-color;
		font-size: 15px;
		font-weight: bold;
		text-align: left;
		text-decoration: none;
		cursor: pointer;

		.chev {
			opacity: 0.6;
		}

		&.danger {
			color: #e06c6c;
		}
	}

	.pw {
		display: flex;
		flex-flow: column;
		gap: 8px;
		padding: 0 12px 12px;
		border-top: none !important;

		input {
			font-size: 16px;
			padding: 9px 10px;
			border-radius: 8px;
			border: 1px solid rgba(128, 128, 128, 0.4);
			background-color: $bg-color;
			color: $text-color;
		}
	}

	.go {
		align-self: flex-start;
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

		.stats {
			grid-template-columns: repeat(4, 1fr);
		}
	}

	@media (hover: hover) {
		.line:hover {
			background-color: rgba(128, 128, 128, 0.35);
		}
	}
</style>
