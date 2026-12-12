<script lang="ts">
	import { goto } from "$app/navigation";
	import { page } from "$app/state";
	import Icon from "@/lib/Icon.svelte";
	import { type AuthResponse, type AvailableAuthProviders } from "@/types";
	import { noAuthReq } from "@/lib/util/api";
	import { onMount } from "svelte";
	import { notify, unNotify } from "@/lib/util/notify";
	import { ReqerError } from "@/lib/util/fetch";
	import { resolve } from "$app/paths";
	import { t } from "@/lib/i18n";

	let error: string | undefined = $state();
	let login = $state(true);
	let availableProviders: string[] = $state([]);
	let apHeader = $state(false);
	let apPlex = $state(false);
	let signupEnabled = $state(true);
	let useEmby = $state(false);
	let noAuto = $state(false);

	onMount(() => {
		if (localStorage.getItem("token")) {
			goto(resolve("/"));
		}

		if (!error && page.url.searchParams.get("again")) {
			error = t("account.login.loginAgain");
		}
		if (page.url.searchParams.get("noAuto") == "1") {
			console.info(
				"login: Found noAuto param.. auto logins should be disabled now.",
			);
			noAuto = true;
		}

		processAvailableLoginMethods();
	});

	/**
	 * Get and process available login methods.
	 */
	async function processAvailableLoginMethods() {
		let r: AvailableAuthProviders;
		try {
			r = await noAuthReq.get<AvailableAuthProviders>("/auth/available");
		} catch {
			notify({
				type: "error",
				time: 10000,
				text: t("account.login.availableFailed"),
			});
			return;
		}
		if (!r) {
			console.log("AvailableAuth: no response data");
		}
		if (r.isInSetup) {
			console.log(
				"AvailableAuth: Server is in setup.. navigating to web setup page.",
			);
			goto(resolve("/setup"));
		}
		availableProviders = r.available;
		apHeader = availableProviders?.includes("header");
		apPlex = availableProviders?.includes("plex");
		signupEnabled = r.signupEnabled;
		useEmby = r.useEmby;
		if (r.headerAuthAutoLogin && !noAuto) {
			console.log(
				"AvailableAuth: handling headerAuthAutoLogin.. calling proxyLogin automatically now.",
			);
			proxyLogin(true);
		}
	}

	function handleLogin(ev: SubmitEvent) {
		ev.preventDefault();
		const fd = new FormData(ev.target! as HTMLFormElement);
		const user = fd.get("username");
		const pass = fd.get("password") ?? "";
		const isJellyfin = (ev.submitter as HTMLButtonElement)?.name === "jellyfin";

		if (isJellyfin) {
			if (!user) {
				error = t("account.form.usernameRequired");
				return;
			}
		} else {
			if (!user || !pass) {
				error = t("account.form.fieldsRequired");
				return;
			}
		}

		let customAuthEP = "";
		if (isJellyfin) {
			customAuthEP = "jellyfin";
		}

		const nid = notify({ text: t("account.login.loggingIn"), type: "loading" });
		noAuthReq
			.post<AuthResponse>(`/auth${login ? `/${customAuthEP}` : "/register"}`, {
				username: user,
				password: pass,
			})
			.then((resp) => {
				if (resp?.token) {
					console.log("Received token... logging in.");
					localStorage.setItem("token", resp.token);
					if (useEmby) {
						localStorage.setItem("useEmby", "1");
					} else {
						localStorage.removeItem("useEmby");
					}
					goto(resolve("/"));
					notify({
						id: nid,
						text: t("account.form.welcomeUser", { user: String(user) }),
						type: "success",
					});
				}
			})
			.catch((err) => {
				error = ReqerError.getMsg(err, t("account.login.failed"));
				unNotify(nid);
			});
	}

	async function plexLogin() {
		try {
			const { preparePlexAuth, doPlexLogin, plexPinPoll } =
				await import("@/lib/util/plex");
			const p = preparePlexAuth();
			const pin = await doPlexLogin(p);
			plexPinPoll(pin, p, (err, token) => {
				if (err) {
					error = t("account.login.plexAuthFailed");
					console.error("Plex auth failed!", err);
					return;
				}
				const nid = notify({
					text: t("account.login.loggingIn"),
					type: "loading",
				});
				noAuthReq
					.post<AuthResponse>("/auth/plex", {
						token,
						clientIdentifier: p.clientId,
					})
					.then((resp) => {
						if (resp?.token) {
							console.log("Received token... logging in.");
							localStorage.setItem("token", resp.token);
							goto(resolve("/"));
							notify({
								id: nid,
								text: t("account.login.welcome"),
								type: "success",
							});
						}
					})
					.catch((err) => {
						console.error("plexLogin: Fail", err);
						error = ReqerError.getMsg(err, t("account.login.failed"));
						notify({
							id: nid,
							text: t("account.login.failedShort"),
							type: "error",
						});
					});
			});
		} catch (err) {
			console.error("plexLogin: failed!", err);
			error = t("account.login.plexLoginFailed");
		}
	}

	function proxyLogin(auto = false) {
		const nid = notify({ text: t("account.login.loggingIn"), type: "loading" });
		noAuthReq
			.post<AuthResponse>(`/auth/proxy`)
			.then((resp) => {
				if (resp?.token) {
					console.log("Received token... logging in.");
					localStorage.setItem("token", resp.token);
					goto(resolve("/"));
					notify({
						id: nid,
						text: t("account.login.welcome"),
						type: "success",
					});
				}
			})
			.catch((err) => {
				error = ReqerError.getMsg(err, t("account.login.failed"));
				if (auto) {
					notify({
						id: nid,
						text: t("account.login.ssoAutoFailed"),
						type: "error",
					});
				} else {
					unNotify(nid);
				}
			});
	}
</script>

<div>
	<div class="inner">
		<h2>
			{#if login}
				{t("account.login.titleLogin")}
			{:else}
				{t("account.login.titleSignup")}
			{/if}
		</h2>

		{#if error}
			<span class="error">{error}!</span>
		{/if}

		<form onsubmit={handleLogin}>
			<label for="username">{t("account.form.username")}</label>
			<input
				type="text"
				name="username"
				placeholder={t("account.form.username")}
			/>

			<label for="password">{t("account.form.password")}</label>
			<input
				type="password"
				name="password"
				placeholder={t("account.form.password")}
			/>

			{#if login}
				<span class="login-with" style="font-weight: bold"
					>{t("account.login.loginWith")}</span
				>
				<div class="login-btns">
					<button type="submit"><span class="watcharr">T</span>Tickarr</button>
					{#if availableProviders?.length > 0}
						{#if availableProviders.find((ap) => ap === "jellyfin")}
							{#if useEmby}
								<button type="submit" name="jellyfin" class="other">
									<Icon i="emby" wh={18} />
									emby
								</button>
							{:else}
								<button type="submit" name="jellyfin" class="other">
									<Icon i="jellyfin" wh={18} />
									jellyfin
								</button>
							{/if}
						{/if}
					{/if}
				</div>
				{#if apHeader || apPlex}
					<p style="font-weight: bold; font-size: 14px;">
						{t("account.login.or")}
					</p>
					{#if apHeader}
						<div class="login-btns">
							<button
								type="button"
								name="proxy"
								class="proxy other"
								onclick={() => {
									proxyLogin();
								}}
							>
								<Icon i="lock-closed" wh={18} />{t("account.login.continueSso")}
							</button>
						</div>
					{/if}
					{#if apPlex}
						<div class="login-btns">
							<button
								type="button"
								onclick={() => {
									plexLogin();
								}}
								name="plex"
								class="plex other"
							>
								<Icon i="plex" wh={18} />{t("account.login.continueWith", {
									provider: "Plex",
								})}
							</button>
						</div>
					{/if}
				{/if}
			{:else}
				<div class="login-btns">
					<button type="submit">{t("account.login.signUp")}</button>
				</div>
			{/if}
		</form>

		{#if signupEnabled}
			<button
				class="plain"
				onclick={() => {
					login = !login;
				}}
			>
				{#if login}
					{t("account.login.notUser")}
				{:else}
					{t("account.login.alreadyUser")}
				{/if}
			</button>
		{/if}
	</div>
</div>

<style lang="scss">
	div,
	form {
		display: flex;
		flex-flow: column;
		align-items: center;
		gap: 10px;
		margin: 0 35px;
	}

	.inner,
	form {
		width: 100%;
		max-width: 400px;
	}

	.inner h2 {
		font-weight: normal;
	}

	label {
		align-self: flex-start;
		font-weight: bold;
	}

	span.login-with {
		font-size: 14px;
	}

	.login-btns {
		display: flex;
		flex-flow: row;
		gap: 10px;
		width: 100%;

		/* Hardcoded point for when main watcharr/jellyfin btns break. */
		@media screen and (max-width: 320px) {
			flex-wrap: wrap;
		}

		button {
			display: flex;
			flex-flow: row;
			gap: 10px;

			.watcharr {
				font-family: "Rampart One";
				font-size: 19px;
				line-height: 19px;
			}

			&.other {
				overflow: hidden;
				animation: 250ms ease otherbtn;

				@keyframes otherbtn {
					from {
						width: 0px;
					}
					to {
						width: 100%;
					}
				}
			}
		}
	}

	.error {
		display: flex;
		justify-content: center;
		width: 100%;
		padding: 10px;
		background-color: rgb(221, 48, 48);
		color: white;
	}
</style>
