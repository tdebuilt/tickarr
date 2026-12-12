<script lang="ts">
	import { store } from "@/store.svelte";
	import type { WLDetailedViewOption } from "@/types";
	import Menu, { type MenuConfig } from "../Menu.svelte";
	import { t } from "@/lib/i18n";

	interface Props extends Pick<MenuConfig, "trackEl" | "offsetPosForScroll"> {}

	let { trackEl, offsetPosForScroll }: Props = $props();

	function detailClicked(d: WLDetailedViewOption) {
		if (store.wlDetailedView.includes(d)) {
			store.wlDetailedView = store.wlDetailedView.filter((a) => a !== d);
		} else {
			store.wlDetailedView.push(d);
			store.wlDetailedView = store.wlDetailedView;
		}
	}
</script>

<Menu width="200px" {trackEl} {offsetPosForScroll}>
	<h4 class="norm sm-caps">{t("nav.shownDetails")}</h4>
	<button
		class={`plain ${store.wlDetailedView?.includes("type") ? "on" : ""}`}
		onclick={() => detailClicked("type")}
	>
		{t("nav.typeDetail")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("statusRating") ? "on" : ""}`}
		onclick={() => detailClicked("statusRating")}
	>
		{t("nav.rating")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("status") ? "on" : ""}`}
		onclick={() => detailClicked("status")}
	>
		{t("nav.statusDetail")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("lastWatched") ? "on" : ""}`}
		onclick={() => detailClicked("lastWatched")}
	>
		{t("nav.watchingSeason")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("dateAdded") ? "on" : ""}`}
		onclick={() => detailClicked("dateAdded")}
	>
		{t("nav.dateAdded")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("dateModified") ? "on" : ""}`}
		onclick={() => detailClicked("dateModified")}
	>
		{t("nav.dateModified")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("mediaReleaseDate") ? "on" : ""}`}
		onclick={() => detailClicked("mediaReleaseDate")}
	>
		{t("nav.mediaReleaseDate")}
	</button>
	<button
		class={`plain ${store.wlDetailedView?.includes("mediaRating") ? "on" : ""}`}
		onclick={() => detailClicked("mediaRating")}
	>
		{t("nav.mediaRating")}
	</button>
</Menu>

<style lang="scss">
	h4 {
		margin-bottom: 8px;

		&:not(:first-of-type) {
			margin-top: 8px;
		}
	}

	button.plain {
		text-transform: capitalize;
		position: relative;

		&.on::before {
			content: "\2713";
		}

		&::before {
			position: absolute;
			top: 4px;
			left: 12px;
			font-family:
				system-ui,
				-apple-system,
				BlinkMacSystemFont;
			font-size: 18px;
		}
	}
</style>
