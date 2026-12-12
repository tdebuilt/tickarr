<script lang="ts">
	import Checkbox from "@/lib/Checkbox.svelte";
	import Modal from "@/lib/Modal.svelte";
	import Notice from "@/lib/Notice.svelte";
	import Spinner from "@/lib/Spinner.svelte";
	import Setting from "@/lib/settings/Setting.svelte";
	import SettingsList from "@/lib/settings/SettingsList.svelte";
	import { req } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import type { ServerConfigByName, TrustedHeaderAuthSetting } from "@/types";
	import { onMount } from "svelte";
	import { t } from "@/lib/i18n";

	interface Props {
		onClose: () => void;
	}

	let { onClose }: Props = $props();

	let headerCfg: TrustedHeaderAuthSetting = $state({
		enabled: false,
		headerName: "",
		logoutUrl: "",
		autoLogin: false,
	});
	let formDisabled = false;
	let loadingCfg = $state(false);
	let error = "";

	async function getHeaderCfg() {
		try {
			loadingCfg = true;
			const res = await req.get<ServerConfigByName<TrustedHeaderAuthSetting>>(
				"/server/config",
				{
					params: { s: "HEADER_AUTH" },
				},
			);
			headerCfg = res.value;
			loadingCfg = false;
		} catch (err) {
			console.error("getHeaderCfg failed!", err);
			notify({
				type: "error",
				text: t("server.headerAuth.fetchFailed"),
				time: 6000,
			});
		}
	}

	async function save() {
		const nid = notify({
			type: "loading",
			text: t("server.headerAuth.saving"),
		});
		try {
			await req.post("/server/config", headerCfg, {
				params: { s: "HEADER_AUTH" },
			});
			notify({
				id: nid,
				type: "success",
				text: t("server.changesSaved"),
			});
			onClose();
		} catch (err) {
			console.error("save failed!", err);
			notify({
				id: nid,
				type: "error",
				text: t("server.headerAuth.saveFailed"),
				time: 6000,
			});
		}
	}

	onMount(() => {
		getHeaderCfg();
	});
</script>

<Modal
	title={t("server.general.trustedHeaderAuth")}
	desc={t("server.general.trustedHeaderAuthDesc")}
	{onClose}
>
	{#if error}
		<span class="error">{error}!</span>
	{/if}
	{#if loadingCfg}
		<Spinner />
	{:else}
		<SettingsList>
			<Notice
				title={t("server.headerAuth.dangerTitle")}
				desc={t("server.headerAuth.dangerDesc")}
				type="warn"
			/>
			<Setting
				title={t("server.headerAuth.headerName")}
				desc={t("server.headerAuth.headerNameDesc")}
			>
				<input
					type="text"
					placeholder="X-User"
					onblur={() => {}}
					disabled={formDisabled}
					bind:value={headerCfg.headerName}
				/>
			</Setting>
			<Setting
				title={t("server.headerAuth.logoutUrl")}
				desc={t("server.headerAuth.logoutUrlDesc")}
			>
				<input
					type="text"
					placeholder="https://auth.example.com/logout"
					onblur={() => {}}
					disabled={formDisabled}
					bind:value={headerCfg.logoutUrl}
				/>
			</Setting>
			<Setting
				title={t("server.headerAuth.autoLogin")}
				desc={t("server.headerAuth.autoLoginDesc")}
				row
			>
				<Checkbox
					name="HeaderAuthAutoLogin"
					disabled={formDisabled}
					bind:value={headerCfg.autoLogin}
				/>
			</Setting>
			<Setting
				title={t("server.headerAuth.enabled")}
				desc={t("server.headerAuth.enabledDesc")}
				row
			>
				<Checkbox
					name="HeaderAuthEnabled"
					disabled={formDisabled}
					bind:value={headerCfg.enabled}
				/>
			</Setting>
			<div class="btns">
				<button onclick={() => save()}>{t("server.save")}</button>
			</div>
		</SettingsList>
	{/if}
</Modal>

<style lang="scss">
	.btns {
		display: flex;
		flex-flow: row;
		gap: 10px;

		button {
			width: max-content;
			padding-left: 15px;
			padding-right: 15px;

			&:nth-child(1) {
				margin-left: auto;
			}
		}
	}

	.error {
		position: sticky;
		top: 0;
		display: flex;
		justify-content: center;
		width: 100%;
		padding: 10px;
		background-color: rgb(221, 48, 48);
		color: white;
		margin-bottom: 15px;
	}
</style>
