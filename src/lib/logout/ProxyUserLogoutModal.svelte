<script lang="ts">
	import { onMount } from "svelte";
	import Modal from "../Modal.svelte";
	import type { TrustedHeaderAuthLogoutDetailsResponse } from "@/types";
	import Spinner from "../Spinner.svelte";
	import { clearWatcharrData } from ".";
	import { goto } from "$app/navigation";
	import { req } from "../util/api";
	import { resolve } from "$app/paths";
	import { t } from "@/lib/i18n";

	interface Props {
		onClose: () => void;
	}

	let { onClose }: Props = $props();

	let loadingBtns = $state(true);
	let logoutUrl: string | undefined = $state(undefined);

	onMount(async () => {
		try {
			const r = await req.get<TrustedHeaderAuthLogoutDetailsResponse>(
				"/auth/proxy_logout_details",
			);
			logoutUrl = r?.logoutUrl;
			if (!logoutUrl?.toLowerCase()?.startsWith("http")) {
				// If no protocol in logoutUrl, set https
				logoutUrl = `https://${logoutUrl}`;
			}
		} catch (err) {
			console.error("Failed to get proxy logout details!", err);
		}
		loadingBtns = false;
	});

	function logout() {
		clearWatcharrData();
		goto(resolve("/login?noAuto=1"));
	}

	function proxyLogout() {
		if (!logoutUrl) {
			console.error(
				"proxyLogout: Not supported without a configured logoutUrl.",
			);
			return;
		}
		clearWatcharrData();
		window.location.replace(logoutUrl);
	}
</script>

<Modal
	title={t("account.logout.title")}
	desc={t("account.logout.desc")}
	{onClose}
>
	{#if loadingBtns}
		<Spinner />
	{:else}
		<div>
			<p>
				{#if logoutUrl}
					{t("account.logout.likelyWant")}
					<b>{t("account.logout.fullyLogout")}</b>{t("account.logout.fullStop")}
				{:else}
					{t("account.logout.notConfigured")}
				{/if}
			</p>
			<button disabled={!logoutUrl} onclick={proxyLogout}
				>{t("account.logout.ssoButton")}</button
			>
			<p>
				{t("account.logout.warningStart")}
				<b>{t("account.logout.stillLoggedIn")}</b>{t("account.logout.publicStart")}
				<b>{t("account.logout.publicNot")}</b>
				{t("account.logout.publicEnd")}
			</p>
			<button onclick={logout}>{t("account.logout.watcharrButton")}</button>
		</div>
	{/if}
</Modal>

<style lang="scss">
	div {
		display: flex;
		flex-flow: column;

		p {
			margin-bottom: 5px;
		}

		button:first-of-type {
			margin-bottom: 15px;
		}
	}
</style>
