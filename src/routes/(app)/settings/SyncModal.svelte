<script lang="ts">
	// The original JobWatcherModal.svelte component.
	// This could eventually end up using that component or we could keep sync jobs here.

	import Icon from "@/lib/Icon.svelte";
	import Modal from "@/lib/Modal.svelte";
	import Spinner from "@/lib/Spinner.svelte";
	import { notify } from "@/lib/util/notify";
	import {
		JobStatus,
		type GetJobResponse,
		type JobCreatedResponse,
	} from "@/types";
	import { onDestroy, onMount } from "svelte";
	import { req } from "@/lib/util/api";
	import { t } from "@/lib/i18n";

	interface Props {
		type?: "jellyfin" | "plex";
		onClose: () => void;
	}

	let { type = "jellyfin", onClose }: Props = $props();

	let step: "starting" | "errored" | "job-running" | "done" | "modal-closing" =
		$state("starting");
	let jobId: string | undefined;
	let currentTask: string | undefined = $state();
	let latestJobStatus: GetJobResponse | undefined = $state();

	async function startSync() {
		try {
			const r = await req.get<JobCreatedResponse>(
				type === "jellyfin" ? "/jellyfin/sync" : "/plex/sync",
			);
			console.log("startSync: Response:", r);
			if (!r.jobId) {
				step = "errored";
				console.error("startSync: No jobId returned!");
				return;
			}
			jobId = r.jobId;
			step = "job-running";
			startJobWatcher();
		} catch (err) {
			console.error("startSync failed!", err);
			step = "errored";
		}
	}

	async function startJobWatcher() {
		if (!jobId) {
			console.error("startJobWatcher: No Job Id");
			notify({
				text: t("account.sync.noJobId"),
				type: "error",
			});
			return;
		}
		console.log("startJobWatcher: Starting..");
		let seqfailedJobReqs = 0;
		while (step === "job-running") {
			try {
				const r = await req.get<GetJobResponse>(`/job/${jobId}`);
				console.log("jobWatcher: Got job data:", r);
				latestJobStatus = r;
				currentTask = r?.currentTask;
				if (r?.status === JobStatus.DONE) {
					step = "done";
				} else if (r?.status === JobStatus.CANCELLED) {
					step = "errored";
				}
				// If we get here without erroring, we can reset it to 0.
				seqfailedJobReqs = 0;
			} catch (err) {
				console.error(
					"jobWatcher: Get job request failed!",
					seqfailedJobReqs,
					err,
				);
				seqfailedJobReqs++;
			}
			if (seqfailedJobReqs >= 10) {
				console.error("jobWatcher: Failed 10 times in a row!");
				notify({
					text: t("account.sync.watcherFailed"),
					type: "error",
					time: 30000,
				});
				step = "errored";
				break;
			}
			await new Promise((r) => setTimeout(r, 1000));
		}
	}

	function modalClose() {
		if (step === "job-running") {
			notify({
				text: t("account.sync.background"),
				time: 10000,
			});
		}
		step = "modal-closing";
		onClose();
	}

	onMount(() => {
		startSync();
	});

	onDestroy(() => {
		step = "starting";
		jobId = undefined;
		currentTask = undefined;
		latestJobStatus = undefined;
	});
</script>

<Modal
	title={t("account.sync.title", {
		service:
			type === "jellyfin"
				? localStorage.getItem("useEmby")
					? "Emby"
					: "Jellyfin"
				: "Plex",
	})}
	maxWidth="700px"
	onClose={modalClose}
>
	<div class="ctr">
		{#if step === "done"}
			<Icon i="check" wh={60} />
		{:else if step === "errored"}
			<Icon i="close" wh={70} />
		{:else}
			<Spinner />
		{/if}
		<div>
			{#if step === "starting"}
				<h4 class="norm">{t("account.sync.starting")}</h4>
				<span>{t("account.sync.startingDesc")}</span>
			{:else if step === "job-running"}
				<h4 class="norm">{t("account.sync.syncing")}</h4>
				{#if currentTask}
					<span>{currentTask}</span>
				{/if}
			{:else if step === "done"}
				{#if !latestJobStatus?.errors || latestJobStatus?.errors?.length <= 0}
					<h4 class="norm">{t("account.sync.finished")}</h4>
					<span>{t("account.sync.finishedDesc")}</span>
				{:else}
					<h4 class="norm">
						{t(
							latestJobStatus?.errors?.length === 1
								? "account.sync.finishedWithError"
								: "account.sync.finishedWithErrors",
							{ count: latestJobStatus?.errors?.length ?? 0 },
						)}
					</h4>
					<span>{t("account.sync.finishedErrorsDesc")}</span>
					<ul>
						{#each latestJobStatus?.errors as e (e)}
							<li>{e}</li>
						{/each}
					</ul>
				{/if}
			{:else if step === "errored"}
				<h4 class="norm">{t("account.sync.errored")}</h4>
				<span>{t("account.sync.erroredDesc")}</span>
			{:else}
				<h4 class="norm">{t("account.sync.unknown")}</h4>
				<span>{t("account.sync.unknownDesc")}</span>
			{/if}
		</div>
	</div>
</Modal>

<style lang="scss">
	.ctr {
		display: flex;
		flex-flow: row;
		gap: 20px;
		justify-content: start;
		align-items: start;
		margin-top: 25px;
		margin-bottom: 15px;
		margin-left: 15px;

		& > div:last-of-type {
			display: flex;
			flex-flow: column;
			gap: 8px;
			padding: 8px 0;

			& > span {
				font-style: italic;

				&::first-letter {
					text-transform: uppercase;
				}
			}

			& > ul {
				padding-left: 25px;

				li::first-letter {
					text-transform: uppercase;
				}
			}
		}
	}
</style>
