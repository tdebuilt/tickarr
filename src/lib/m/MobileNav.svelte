<script lang="ts">
	import { page } from "$app/state";
	import { resolve } from "$app/paths";
	import Icon from "@/lib/Icon.svelte";
	import type { Icon as IconName } from "@/types";
	import { t, type TranslationKey } from "@/lib/i18n";

	/**
	 * `icon` is a plain glyph, `svg` one of the app's own icons. The two that
	 * take an svg do so rather than use an emoji - every platform draws the
	 * magnifier and the calendar in colour, and they would be the only coloured
	 * thing in the bar.
	 */
	type Tab = {
		key: string;
		href: string;
		label: TranslationKey;
		icon?: string;
		svg?: IconName;
	};

	/**
	 * Five, and five is the ceiling on a phone.
	 *
	 * ⚠ "Moi" used to sit in the last slot and pointed at /profile, which
	 * "Plus" already lists - so the schedule took a duplicate's place rather
	 * than a sixth tab's. Nothing became unreachable, it is one tap further.
	 */
	const TABS: Tab[] = [
		{ key: "list", href: "/m", label: "m.nav.list", icon: "▤" },
		{
			key: "search",
			href: "/m?search=1",
			label: "m.nav.search",
			svg: "search",
		},
		{ key: "add", href: "/m/add", label: "m.nav.add", icon: "＋" },
		{
			key: "schedule",
			href: "/m/schedule",
			label: "m.nav.schedule",
			svg: "calendar",
		},
		{ key: "plus", href: "/m/plus", label: "m.nav.plus", icon: "⋯" },
	];

	/**
	 * The list and the search share a pathname - the query is what tells them
	 * apart - so neither may light up for the other. And /m must not light up on
	 * /m/add, /m/tv/... or /m/movie/..., which is why it is not a prefix test.
	 */
	function isActive(tab: Tab) {
		const p = page.url?.pathname ?? "";
		const searching = page.url?.searchParams.has("search") ?? false;
		if (tab.key === "list") return p === "/m" && !searching;
		if (tab.key === "search") return p === "/m" && searching;
		return p.startsWith(tab.href);
	}
</script>

<nav class="mnav">
	{#each TABS as tab (tab.key)}
		<a href={resolve(tab.href as "/")} class:active={isActive(tab)}>
			<span class="icon">
				{#if tab.icon}{tab.icon}{:else if tab.svg}<Icon
						i={tab.svg}
						wh={17}
					/>{/if}
			</span>
			<span class="label">{t(tab.label)}</span>
		</a>
	{/each}
</nav>

<style lang="scss">
	.mnav {
		position: fixed;
		bottom: 0;
		left: 0;
		right: 0;
		display: flex;
		background-color: $bg-color-accent;
		border-top: 1px solid $accent-color;
		z-index: 50;
		/* Keep the bar clear of the iOS home indicator. */
		padding-bottom: env(safe-area-inset-bottom, 0);

		a {
			flex: 1;
			display: flex;
			flex-flow: column;
			align-items: center;
			gap: 2px;
			padding: 8px 0 10px 0;
			color: $text-color;
			text-decoration: none;
			opacity: 0.6;

			&.active {
				opacity: 1;
				font-weight: bold;
			}
		}

		.icon {
			font-size: 19px;
			line-height: 1;
			/* The svg has no fill of its own, so it takes this one - and with it
			   the .active opacity, exactly like the glyphs beside it. */
			display: flex;
			align-items: center;
			height: 19px;
			fill: $text-color;
		}

		.label {
			font-size: 11px;
			/* "Calendrier" is the longest of the five and a narrow phone leaves
			   it about 62px: without this it wraps and the bar grows a line. */
			white-space: nowrap;
		}
	}

	/* Everything above is the phone bar. A pointer does not need four targets a
	   quarter of the screen wide, so the same bar becomes a centred dock. */
	@media (min-width: 700px) {
		.mnav {
			left: 50%;
			right: auto;
			transform: translateX(-50%);
			bottom: 14px;
			width: min(520px, calc(100% - 28px));
			border: 1px solid $accent-color;
			border-radius: 16px;
			box-shadow: 0 6px 24px rgba(0, 0, 0, 0.35);
			padding-bottom: 0;
			overflow: hidden;

			a {
				flex-flow: row;
				justify-content: center;
				gap: 7px;
				padding: 11px 0;
			}

			.icon {
				font-size: 16px;
			}

			.label {
				font-size: 13px;
			}
		}
	}

	/* Guarded: on a touch screen :hover sticks on the last tapped element. */
	@media (hover: hover) {
		.mnav a:hover {
			opacity: 1;
		}
	}
</style>
