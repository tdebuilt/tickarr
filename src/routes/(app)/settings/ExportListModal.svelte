<script lang="ts">
	import Modal from "@/lib/Modal.svelte";
	import { req } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import { t } from "@/lib/i18n";

	interface Props {
		onClose: () => void;
	}

	let { onClose }: Props = $props();

	async function downloadWatchedList() {
		const nid = notify({
			text: t("account.export.exporting"),
			type: "loading",
		});
		try {
			// We re-fetch, to ensure data we export is up to date.
			const r = await req.get<unknown[]>("/watched");
			console.log(r);
			if (!r || r?.length <= 0) {
				notify({
					id: nid,
					text: t("account.export.empty"),
					type: "error",
					time: 10000,
				});
				return;
			}
			const file = new Blob([JSON.stringify(r, undefined, 2)], {
				type: "application/json",
			});
			const a = document.createElement("a");
			a.href = URL.createObjectURL(file);
			a.download = "watcharr-export.json";
			a.click();
			notify({ id: nid, text: t("account.export.success"), type: "success" });
			onClose();
		} catch (err) {
			console.error("downloadWatchedList failed!", err);
			notify({ id: nid, text: t("account.export.failed"), type: "error" });
		}
	}
</script>

<Modal title={t("account.export.title")} maxWidth="600px" {onClose}>
	<p>
		{t("account.export.leavingNote")}
	</p>
	<p>
		{t("account.export.migratingNote")}
	</p>
	<p>
		<b>{t("account.export.warningLabel")}</b>{t("account.export.warning")}
		<a href="https://watcharr.app/docs/server_config/backup" target="_blank"
			>https://watcharr.app/docs/server_config/backup</a
		>).
	</p>
	<button onclick={() => downloadWatchedList()}>{t("profile.export")}</button>
</Modal>

<style lang="scss">
	p {
		margin-bottom: 10px;

		&:first-of-type {
			margin-top: 10px;
		}
	}
</style>
