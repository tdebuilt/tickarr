<script lang="ts">
	import { t } from "@/lib/i18n";
	import { updateActivity, removeActivity } from "@/lib/util/api";
	import Modal from "../Modal.svelte";
	import type { Activity } from "@/types";
	import ActivityEditorRawView from "./ActivityEditorRawView.svelte";
	import DateInput from "../input/DateInput.svelte";
	import { SvelteDate } from "svelte/reactivity";
	import TimeInput from "../input/TimeInput.svelte";
	import Error from "../Error.svelte";

	interface Props {
		activity: Activity;
		activityMessage: string;
		onClose: () => void;
		onRemoved: (activity: Activity) => void;
		onUpdated: (activityId: number, updatedActivity: Activity) => void;
	}

	let { activity, activityMessage, onClose, onRemoved, onUpdated }: Props =
		$props();

	// svelte-ignore state_referenced_locally
	let initialDate = Date.parse(activity.customDate ?? activity.createdAt);

	let error: string | undefined = $state();
	let date = new SvelteDate(initialDate);
	// svelte-ignore state_referenced_locally
	let note = $state(activity.note);
	let anythingChanged: boolean = $derived(
		date.getTime() != initialDate || note != activity.note,
	);

	async function update() {
		error = "";

		if (!anythingChanged) {
			error = t("misc.activity.nothingChanged");
			return;
		}

		if (isNaN(date.getTime()) || date.getTime() < 0) {
			error = t("misc.activity.dateInvalid");
			return;
		}

		const updatedActivity = await updateActivity(activity, {
			customDate: date,
			note: note,
		});
		if (!updatedActivity) {
			// Failed..
			return;
		}
		onUpdated(updatedActivity.id, updatedActivity);
		onClose();
		return;
	}

	async function remove() {
		error = "";
		const success = await removeActivity(activity.id);
		if (!success) {
			return;
		}
		onRemoved(activity);
		onClose();
	}
</script>

<Modal
	title={t("misc.activity.editTitle")}
	desc={activityMessage}
	maxWidth="400px"
	{onClose}
>
	{#if error}
		<Error
			pretty={t("misc.activity.updateFailed")}
			{error}
			margin="0 0 10px 0"
		/>
	{/if}

	<div class="centered">
		<h3>{t("misc.activity.date")}</h3>
		<DateInput {date} />

		<h3>{t("misc.activity.time")}</h3>
		<TimeInput {date} />

		<h3>{t("misc.activity.note")}</h3>
		<textarea
			name="note"
			rows="3"
			placeholder={t("misc.activity.notePlaceholder")}
			bind:value={note}></textarea>

		<ActivityEditorRawView {activity} />

		<div class="button-row">
			<button class="danger" onclick={remove}>{t("common.delete")}</button>
			<div>
				<button onclick={update} disabled={!anythingChanged}
					>{t("misc.activity.update")}</button
				>
			</div>
		</div>
	</div>
</Modal>

<style lang="scss">
	.centered {
		display: flex;
		flex-flow: column;
		gap: 10px;
		height: 100%;

		h3 {
			font-size: 16px;
			font-family:
				sans-serif,
				system-ui,
				-apple-system,
				BlinkMacSystemFont;
		}

		.button-row {
			display: flex;
			flex-flow: row;
			justify-content: space-between;
			margin-top: 10px;

			button {
				margin-top: auto;
				width: max-content;
			}
		}
	}
</style>
