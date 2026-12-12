<script lang="ts">
	import { t, locale } from "@/lib/i18n";
	import { onDestroy, onMount } from "svelte";
	import { resolve } from "$app/paths";
	import Icon from "@/lib/Icon.svelte";
	import { baseURL, req } from "@/lib/util/api";
	import { notify } from "@/lib/util/notify";
	import { store } from "@/store.svelte";
	import type { Follow, PublicUser } from "@/types";

	/**
	 * Other people on this instance: the ones followed, and a way to find the
	 * rest. Following only puts a name in the "Suivis" list here and in the
	 * desktop menu - it gives the other person nothing and asks them nothing.
	 *
	 * `store.follows` is loaded by the (app) layout and shared with the desktop
	 * "Following" menu, so every change goes through it rather than a local copy.
	 */

	let query = $state("");
	let results = $state<PublicUser[]>([]);
	let searching = $state(false);
	let searchError = $state(false);
	/** Set once a first answer came back, so "nobody" is not shown too early. */
	let searched = $state(false);
	/** Ids with a follow/unfollow in flight, so only their own button waits. */
	let busy = $state<number[]>([]);
	let timer: ReturnType<typeof setTimeout> | undefined;
	/** Only the latest request may write `results`: typing fast sends several. */
	let seq = 0;

	let follows = $derived(store.follows ?? []);
	let followedIds = $derived(new Set(follows.map((f) => f.followedUser.id)));

	/**
	 * The server refuses an empty `q` (400) but matches it as `LIKE %q%`, so
	 * "%" answers every public account but oneself. That is what is listed
	 * before anything is typed: on a small instance, the whole directory is
	 * shorter than any explanation of how to search it.
	 */
	const EVERYONE = "%";

	function onInput() {
		if (timer) clearTimeout(timer);
		timer = setTimeout(() => search(query.trim() || EVERYONE), 250);
	}

	async function search(q: string) {
		const mine = ++seq;
		searching = true;
		try {
			const r = await req.get<PublicUser[] | null>("/user/search", {
				params: { q },
			});
			if (mine !== seq) return;
			results = [...(r ?? [])].sort((a, b) =>
				a.username.localeCompare(b.username, locale(), { sensitivity: "base" }),
			);
			searchError = false;
			searched = true;
		} catch (e) {
			if (mine !== seq) return;
			console.error("m/people: search failed", e);
			searchError = true;
		} finally {
			if (mine === seq) searching = false;
		}
	}

	async function follow(u: PublicUser) {
		if (busy.includes(u.id)) return;
		busy = [...busy, u.id];
		try {
			const f = await req.post<Follow>(`/follow/${u.id}`);
			if (!store.follows.some((x) => x.followedUser.id === u.id)) {
				store.follows = [...store.follows, f];
			}
		} catch (e) {
			console.error("m/people: follow failed", e);
			notify({ type: "error", text: t("m.people.followFailed") });
		} finally {
			busy = busy.filter((id) => id !== u.id);
		}
	}

	async function unfollow(u: PublicUser) {
		if (busy.includes(u.id)) return;
		busy = [...busy, u.id];
		try {
			await req.delete(`/follow/${u.id}`);
			store.follows = store.follows.filter((x) => x.followedUser.id !== u.id);
		} catch (e) {
			console.error("m/people: unfollow failed", e);
			notify({ type: "error", text: t("m.people.unfollowFailed") });
		} finally {
			busy = busy.filter((id) => id !== u.id);
		}
	}

	function initial(u: PublicUser) {
		return (u.username?.trim()?.[0] ?? "?").toUpperCase();
	}

	onMount(() => {
		void search(EVERYONE);
	});

	onDestroy(() => {
		if (timer) clearTimeout(timer);
		// Late answers must not land on a page that is gone.
		seq++;
	});
</script>

{#snippet avatar(u: PublicUser)}
	<span class="avatar" aria-hidden="true">
		{#if u.avatar?.path}
			<img src={`${baseURL}/${u.avatar.path}`} alt="" />
		{:else}
			{initial(u)}
		{/if}
	</span>
{/snippet}

<svelte:head><title>{t("m.people.title")}</title></svelte:head>

<div class="m">
	<h1 class="norm">{t("m.people.title")}</h1>

	<h2 class="norm">{t("m.people.following")}</h2>
	{#if follows.length <= 0}
		<p class="hint">
			{t("m.people.noneFollowed")}
		</p>
	{:else}
		<ul class="people">
			{#each follows as f (f.followedUser.id)}
				{@const u = f.followedUser}
				<li class="person">
					<a
						class="who"
						href={resolve(
							`/m/people/${u.id}/${encodeURIComponent(u.username)}`,
						)}
					>
						{@render avatar(u)}
						<span class="names">
							<span class="name">{u.username}</span>
							{#if u.bio}<span class="bio">{u.bio}</span>{/if}
						</span>
					</a>
					<button
						class="plain act"
						disabled={busy.includes(u.id)}
						onclick={() => unfollow(u)}
						>{busy.includes(u.id) ? "…" : t("m.people.unfollow")}</button
					>
				</li>
			{/each}
		</ul>
	{/if}

	<h2 class="norm">{t("m.people.find")}</h2>
	<div class="searchbar">
		<span class="mag" aria-hidden="true"><Icon i="search" wh={16} /></span>
		<input
			type="search"
			bind:value={query}
			oninput={onInput}
			placeholder={t("m.people.placeholder")}
			autocomplete="off"
			autocapitalize="off"
			spellcheck="false"
		/>
	</div>

	{#if searchError}
		<p class="error">{t("m.people.searchFailed")}</p>
	{:else if !searched}
		<p class="hint">{t("m.common.loading")}</p>
	{:else if results.length <= 0}
		<p class="hint">
			{#if query.trim()}
				{t("m.people.noMatch")}
			{:else}
				{t("m.people.noOther")}
			{/if}
		</p>
	{:else}
		<ul class="people" class:stale={searching}>
			{#each results as u (u.id)}
				{@const on = followedIds.has(u.id)}
				<li class="person">
					<a
						class="who"
						href={resolve(
							`/m/people/${u.id}/${encodeURIComponent(u.username)}`,
						)}
					>
						{@render avatar(u)}
						<span class="names">
							<span class="name">{u.username}</span>
							{#if u.bio}<span class="bio">{u.bio}</span>{/if}
						</span>
					</a>
					{#if on}
						<span class="act done">{t("m.people.followed")}</span>
					{:else}
						<button
							class="plain act go"
							disabled={busy.includes(u.id)}
							onclick={() => follow(u)}
							>{busy.includes(u.id) ? "…" : t("m.people.follow")}</button
						>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
	<p class="hint small">
		{t("m.people.publicOnly")}
	</p>
</div>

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
		font-size: 17px;
		margin: 8px 0 0;
	}

	p {
		margin: 0;
	}

	.hint {
		font-size: 14px;
		opacity: 0.8;

		&.small {
			font-size: 13px;
			opacity: 0.7;
		}
	}

	.error {
		padding: 10px 12px;
		border-radius: 10px;
		background-color: rgba(224, 108, 108, 0.15);
		color: #e06c6c;
		font-size: 14px;
	}

	.searchbar {
		display: flex;
		align-items: center;
		gap: 8px;
		background-color: $accent-color;
		border-radius: 10px;
		padding: 0 12px;

		.mag {
			display: flex;
			align-items: center;
			fill: $text-color;
			opacity: 0.7;
		}

		input {
			flex: 1;
			min-width: 0;
			border: none;
			background-color: transparent;
			color: $text-color;
			/* 16px keeps iOS from zooming the page on focus. */
			font-size: 16px;
			padding: 13px 0;
			outline: none;
		}
	}

	.people {
		list-style: none;
		margin: 0;
		padding: 0;
		display: flex;
		flex-flow: column;
		gap: 6px;

		/* A new answer is on its way: the old one stays, dimmed, rather than
		   the list collapsing to "Chargement…" at every keystroke. */
		&.stale {
			opacity: 0.6;
		}
	}

	.person {
		display: flex;
		align-items: center;
		gap: 10px;
		padding: 8px 10px 8px 8px;
		border-radius: 10px;
		background-color: $accent-color;
	}

	.who {
		display: flex;
		align-items: center;
		gap: 12px;
		flex: 1;
		min-width: 0;
		color: $text-color;
		text-decoration: none;
		border-radius: 8px;
	}

	.avatar {
		display: flex;
		align-items: center;
		justify-content: center;
		flex-shrink: 0;
		width: 42px;
		height: 42px;
		border-radius: 50%;
		overflow: hidden;
		background-color: $text-color;
		color: $bg-color;
		font-weight: bold;
		font-size: 18px;

		img {
			width: 100%;
			height: 100%;
			object-fit: cover;
		}
	}

	.names {
		display: flex;
		flex-flow: column;
		gap: 2px;
		min-width: 0;

		.name {
			font-weight: bold;
			font-size: 15px;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}

		.bio {
			font-size: 13px;
			opacity: 0.7;
			overflow: hidden;
			text-overflow: ellipsis;
			white-space: nowrap;
		}
	}

	.act {
		flex-shrink: 0;
		padding: 8px 14px;
		border: 1px solid $text-color;
		border-radius: 20px;
		background-color: transparent;
		color: $text-color;
		font-size: 13px;
		font-weight: bold;
		cursor: pointer;

		&.go {
			background-color: $text-color;
			color: $bg-color;
		}

		/* Green means done, as on the add screen. Not a button: unfollowing
		   lives in "Suivis", where the name cannot be tapped by mistake. */
		&.done {
			border-color: transparent;
			background-color: $success;
			color: #fff;
			cursor: default;
		}

		&:disabled {
			opacity: 0.5;
		}
	}

	@media (min-width: 700px) {
		.m {
			padding: 16px;
		}

		.searchbar {
			max-width: 520px;
		}
	}

	@media (hover: hover) {
		.who:hover {
			/* Not $accent-color-hover: a foreground colour despite its name. */
			background-color: rgba(128, 128, 128, 0.35);
		}

		.act:hover:not(:disabled):not(.done) {
			opacity: 0.82;
		}
	}
</style>
