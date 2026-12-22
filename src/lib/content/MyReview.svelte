<script lang="ts">
	import type { SupportedMedia, Watched, WatchedStatus } from "@/types";
	import Rating from "../rating/Rating.svelte";
	import Status from "../Status.svelte";
	import MyThoughts from "./MyThoughts.svelte";
	import { t } from "@/lib/i18n";

	interface Props {
		watched?: Watched;
		type: SupportedMedia;
		contentTitle?: string;
		onRatingChanged: (newRating: number) => Promise<boolean>;
		onStatusChanged: (newStatus: WatchedStatus) => Promise<boolean>;
		onThoughtsChanged: (newThoughts: string) => Promise<boolean>;
	}

	let {
		watched,
		type,
		contentTitle,
		onRatingChanged,
		onStatusChanged,
		onThoughtsChanged,
	}: Props = $props();

	function playsText(plural: boolean) {
		if (type === "book") {
			if (plural) {
				return t("content.reads");
			}
			return t("content.read");
		}
		if (plural) {
			return t("content.plays");
		}
		return t("content.play");
	}
</script>

<div class="review">
	<Rating rating={watched?.rating} onChange={onRatingChanged} />
	<Status {type} status={watched?.status} onChange={onStatusChanged} />
	{#if watched}
		<MyThoughts
			{contentTitle}
			thoughts={watched?.thoughts}
			onChange={onThoughtsChanged}
		/>
		{#if typeof watched.plays == "number" && watched.plays > 0}
			<div>
				{watched.plays}
				{playsText(watched.plays > 1)}
			</div>
		{/if}
	{/if}
</div>

<style lang="scss">
	.review {
		display: flex;
		flex-flow: column;
		gap: 10px;
		width: 100%;
		max-width: 380px;
		color: $text-color;
		margin-left: auto;
		margin-right: auto;
		margin-top: 22px;

		@media screen and (max-width: 420px) {
			max-width: 340px;
		}
	}
</style>
