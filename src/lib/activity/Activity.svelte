<script lang="ts">
	import {
		type Activity,
		ActivityCreatedBy,
		type SupportedMedia,
		type WatchedStatus,
	} from "@/types";
	import { seasonAndEpToReadable, statusToReadable } from "../util/helpers";
	import { t } from "@/lib/i18n";
	import { store } from "@/store.svelte";
	import ActivityEditor from "./ActivityEditor.svelte";
	import ActivityIcon from "./ActivityIcon.svelte";
	import CountBadge from "@/lib/generic/CountBadge.svelte";

	interface Props {
		activity: Activity[] | undefined;
		type: SupportedMedia;
		onRemoved: (activity: Activity) => void;
	}

	let { activity = undefined, type, onRemoved }: Props = $props();

	let clickedActivity: Activity | undefined = $state();
	let groupedActivities: { [index: string]: Activity[] } = $derived(
		getGroupedActivity(activity),
	);
	let count = $derived(activity ? activity.length : 0);

	const locales: Record<string, string> = {
		de: "de-DE",
		en: "en-US",
		fr: "fr-FR",
	};
	let locale = $derived(
		locales[store.userSettings?.language ?? "en"] ?? "en-US",
	);

	function status(value: string | undefined) {
		return value
			? statusToReadable(value as WatchedStatus, type)
			: t("common.unknown");
	}

	function getMsg(a: Activity) {
		switch (a?.type) {
			case "ADDED_WATCHED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return `${t("activity.messages.added")}${data?.status ? ` ${status(data.status)}` : ""}${data?.rating ? ` (${data.rating})` : ""}`;
				}
				return t("activity.messages.added");
			case "REMOVED_WATCHED":
				return t("activity.messages.removed");
			case "RATING_CHANGED":
				return t("activity.messages.ratingChanged", { rating: a.data || "?" });
			case "STATUS_CHANGED":
				if (a.data) {
					let st = a.data;
					if (a.data.startsWith("{")) {
						st = JSON.parse(a.data).status;
					}
					return t("activity.messages.statusChanged", { status: status(st) });
				}
				return t("activity.messages.statusChanged", {
					status: t("common.unknown"),
				});
			case "THOUGHTS_CHANGED":
				return t("activity.messages.thoughtsChanged");
			case "THOUGHTS_REMOVED":
				return t("activity.messages.thoughtsRemoved");
			case "IMPORTED_RATING":
				if (a.data) {
					const data = JSON.parse(a.data);
					if (data.rating) {
						return t("activity.messages.ratingChanged", {
							rating: data.rating,
						});
					}
					return t("activity.messages.addedNoRating");
				}
				return t("activity.messages.importedRating");
			case "IMPORTED_ADDED_WATCHED":
				return t("activity.messages.importedWatchDate");
			case "SEASON_ADDED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.seasonAdded", {
						season: data.season,
						status: status(data.status),
					});
				}
				return t("activity.messages.seasonAddedSimple");
			case "SEASON_RATING_CHANGED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.seasonRatingChanged", {
						season: data.season,
						rating: data.rating,
					});
				}
				return t("activity.messages.seasonRatingChangedSimple");
			case "SEASON_STATUS_CHANGED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.seasonStatusChanged", {
						season: data.season,
						status: status(data.status),
					});
				}
				return t("activity.messages.seasonStatusChangedSimple");
			case "SEASON_REMOVED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.seasonStatusRemoved", {
						season: data.season,
					});
				}
				return t("activity.messages.seasonRemoved");
			case "EPISODE_ADDED":
				if (a.data) {
					const data = JSON.parse(a.data);
					const episode = seasonAndEpToReadable(data.season, data.episode);
					if (data.status) {
						return t("activity.messages.episodeAddedAs", {
							episode,
							status: status(data.status),
						});
					}
					if (data.rating) {
						return t("activity.messages.episodeAddedRated", {
							episode,
							rating: data.rating,
						});
					}
					return t("activity.messages.episodeAdded", { episode });
				}
				return t("activity.messages.episodeAddedSimple");
			case "EPISODE_RATING_CHANGED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.episodeRatingChanged", {
						episode: seasonAndEpToReadable(data.season, data.episode),
						rating: data.rating,
					});
				}
				return t("activity.messages.episodeRatingChangedSimple");
			case "EPISODE_STATUS_CHANGED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.episodeStatusChanged", {
						episode: seasonAndEpToReadable(data.season, data.episode),
						status: status(data.status),
					});
				}
				return t("activity.messages.episodeStatusChangedSimple");
			case "EPISODE_REMOVED":
				if (a.data) {
					const data = JSON.parse(a.data);
					return t("activity.messages.episodeRemoved", {
						episode: seasonAndEpToReadable(data.season, data.episode),
					});
				}
				return t("activity.messages.episodeRemovedSimple");
			default:
				return a.type;
		}
	}

	function toDayTime(d: Date) {
		return new Intl.DateTimeFormat(locale, {
			dateStyle: "medium",
			timeStyle: "short",
		}).format(d);
	}

	/**
	 * Get what will be the visible date the activity was 'created'.
	 * @returns customDate if defined or createdAt if not.
	 */
	function getCreatedAtVis(a: Activity) {
		return Date.parse(a.customDate ?? a.createdAt);
	}

	function getGroupedActivity(activities?: Activity[]) {
		activities = activities?.filter((a) => a.type);
		const a = activities?.sort(
			(a, b) => getCreatedAtVis(b) - getCreatedAtVis(a),
		);
		let grouped: { [index: string]: Activity[] } = {};
		if (a) {
			for (let i = 0; i < a.length; i++) {
				const activity = a[i];
				const date = new Date(getCreatedAtVis(activity));
				const key = new Intl.DateTimeFormat(locale, {
					month: "long",
					year: "numeric",
				}).format(date);
				if (grouped[key]) {
					grouped[key].push(activity);
				} else {
					grouped[key] = [activity];
				}
			}
		}
		return grouped;
	}

	function openEditor(a: Activity) {
		clickedActivity = a;
		return;
	}
</script>

{#if clickedActivity}
	<ActivityEditor
		activity={clickedActivity}
		activityMessage={getMsg(clickedActivity)}
		onClose={() => (clickedActivity = undefined)}
		onUpdated={(activityId, updatedActivity) => {
			if (!activity) {
				console.error(
					"ActivityEditor->onUpdated: 'activity' doesn't exist somehow..",
				);
				return;
			}
			const ai = activity.findIndex((a) => a.id === activityId);
			activity[ai] = updatedActivity;
		}}
		onRemoved={(a) => {
			if (!activity) {
				console.error(
					"ActivityEditor->onRemoved: 'activity' doesn't exist somehow..",
				);
				return;
			}
			onRemoved(a);
		}}
	/>
{/if}

<div class="activity">
	<div class="title">
		<h2>{t("activity.title")}</h2>
		<CountBadge {count} />
	</div>
	{#if groupedActivities && Object.keys(groupedActivities).length > 0}
		<ul>
			{#each Object.keys(groupedActivities) as k (k)}
				<h3>{k}</h3>

				{#each groupedActivities[k] as a (a.id)}
					{@const d = new Date(getCreatedAtVis(a))}
					<li>
						<button class="plain" onclick={() => openEditor(a)}>
							<span title={d.toLocaleDateString(locale)}>{toDayTime(d)}</span>
							<span>{getMsg(a)}</span>
						</button>
						{#if a.createdBy == ActivityCreatedBy.Watcharr}
							<ActivityIcon
								icon="sparkles"
								tooltipText={a.reason
									? t("activity.automatedBecause", { reason: a.reason })
									: t("activity.completedAutomation")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.GenericImport}
							<ActivityIcon
								icon="calendar"
								tooltipText={t("activity.createdBy.import")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.JellyfinImport}
							<ActivityIcon
								icon="jellyfin"
								tooltipText={t("activity.createdBy.jellyfinImport")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.JellyfinWebhook}
							<ActivityIcon
								icon="jellyfin"
								tooltipText={t("activity.createdBy.jellyfinWebhook")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.PlexImport}
							<ActivityIcon
								icon="plex"
								tooltipText={t("activity.createdBy.plexImport")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.PlexSync}
							<ActivityIcon
								icon="plex"
								tooltipText={t("activity.createdBy.plexSync")}
							/>
						{:else if a.createdBy == ActivityCreatedBy.SiloSync}
							<ActivityIcon
								icon="refresh"
								tooltipText={t("activity.createdBy.siloSync")}
							/>
						{/if}
						{#if a.countAsPlay}
							<ActivityIcon
								icon="play"
								tooltipText={t("activity.countsAsPlay")}
							/>
						{/if}
						{#if a.note}
							<ActivityIcon
								icon="file-tray-full"
								tooltipText={t("activity.hasNote")}
							/>
						{/if}
					</li>
				{/each}
			{/each}
		</ul>
	{:else}
		<span>{t("activity.empty")}</span>
	{/if}
</div>

<style lang="scss">
	.activity {
		width: 100%;

		div.title {
			display: flex;
			flex-flow: row;
			align-items: center;
			gap: 10px;
		}

		ul {
			display: flex;
			flex-flow: column;
			gap: 8px;
			margin-top: 8px;
			margin-left: calc(30px + 8px);
			list-style: none;
			max-height: 250px;
			overflow-y: auto;
			overflow-x: hidden;

			h3 {
				position: sticky;
				top: 0;
				font-size: 16px;
				font-family:
					sans-serif,
					system-ui,
					-apple-system,
					BlinkMacSystemFont;
				padding-bottom: 1px;
				background-color: $bg-color;
			}

			li {
				display: flex;
				flex-flow: row;
				gap: 8px;
				align-items: center;

				button {
					all: unset;
					display: flex;
					flex-flow: row;
					align-items: center;
					flex-shrink: 1;
					gap: 8px;
					width: max-content;
					min-width: 0;
					max-width: 100%;
					cursor: pointer;
				}

				span {
					width: max-content;
					margin-left: 0px;

					&:first-child {
						min-width: max-content;
					}

					&:last-of-type {
						background-color: $accent-color;
						color: $text-color;
						border-radius: 8px;
						padding: 10px 12px;
					}
				}
			}
		}

		span {
			margin-left: calc(30px);
			width: 100%;
			display: flex;
			justify-content: center;
		}
	}

	h2 {
		font-size: 30px;
		font-weight: bold;
		margin-left: 30px;
	}
</style>
