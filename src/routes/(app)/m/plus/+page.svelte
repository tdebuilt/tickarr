<script lang="ts">
	import { resolve } from "$app/paths";
	import { store } from "@/store.svelte";
	import { userHasPermission } from "@/lib/util/helpers";
	import { UserPermission } from "@/types";
	import { t } from "@/lib/i18n";

	type Link = { href: string; label: string; desc: string };

	// Our own screens first; the classic pages after, for what /m does not do.
	let MINE: Link[] = $derived([
		{ href: "/m/moi", label: t("m.plus.me"), desc: t("m.plus.meDesc") },
		{
			href: "/m/people",
			label: t("m.plus.people"),
			desc: t("m.plus.peopleDesc"),
		},
		{ href: "/m/plex", label: t("m.plus.plex"), desc: t("m.plus.plexDesc") },
		{
			href: "/m/import",
			label: t("m.plus.import"),
			desc: t("m.plus.importDesc"),
		},
		...(store.userInfo &&
		userHasPermission(store.userInfo.permissions, UserPermission.PERM_ADMIN)
			? [
					{
						href: "/m/admin",
						label: t("m.plus.admin"),
						desc: t("m.plus.adminDesc"),
					},
				]
			: []),
	]);

	// Both now say what they add over the mobile screens rather than what they
	// do: "Ajouter" browses tendances and searches, and the list searches itself.
	let CLASSIC: Link[] = $derived([
		{
			href: "/discover",
			label: t("m.plus.discover"),
			desc: t("m.plus.discoverDesc"),
		},
		{
			href: "/search",
			label: t("m.plus.search"),
			desc: t("m.plus.searchDesc"),
		},
		{
			href: "/?classic=1",
			label: t("m.plus.classicList"),
			desc: t("m.plus.classicListDesc"),
		},
		{
			href: "/arr_requests",
			label: t("m.plus.requests"),
			desc: t("m.plus.requestsDesc"),
		},
	]);
</script>

<svelte:head><title>{t("m.plus.title")}</title></svelte:head>

<div class="m">
	<h1 class="norm">{t("m.plus.title")}</h1>
	{@render links(MINE)}
	<h2 class="norm">{t("m.plus.classicPages")}</h2>
	{@render links(CLASSIC)}
</div>

{#snippet links(list: Link[])}
	<ul>
		{#each list as l (l.href)}
			<li>
				<a href={resolve(l.href as "/")}>
					<span class="label">{l.label}</span>
					<span class="desc">{l.desc}</span>
				</a>
			</li>
		{/each}
	</ul>
{/snippet}

<style lang="scss">
	.m {
		display: flex;
		flex-flow: column;
		gap: 12px;
		padding: 10px;
		max-width: 800px;
		margin: 0 auto;
		width: 100%;
	}

	h1 {
		font-size: 22px;
		margin: 0;
	}

	h2 {
		font-size: 15px;
		margin: 8px 0 0;
		opacity: 0.75;
	}

	ul {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 8px;
	}

	a {
		display: flex;
		flex-flow: column;
		gap: 3px;
		padding: 13px 12px;
		background-color: $accent-color;
		border-radius: 10px;
		color: $text-color;
		text-decoration: none;

		.label {
			font-weight: bold;
			font-size: 15px;
		}

		.desc {
			font-size: 13px;
			opacity: 0.75;
		}
	}

	/* Mobile first: the phone layout is above. */
	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		ul {
			display: grid;
			grid-template-columns: repeat(auto-fill, minmax(320px, 1fr));
			gap: 10px;
		}
	}

	@media (hover: hover) {
		a:hover {
			/* Not $accent-color-hover: despite the name it is a foreground
			   colour (near black on the light theme), so a row wearing it
			   would lose its text. A neutral veil works on both themes. */
			background-color: rgba(128, 128, 128, 0.35);
		}
	}
</style>
