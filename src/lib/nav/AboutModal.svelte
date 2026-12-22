<script lang="ts">
	import Icon from "../Icon.svelte";
	import Modal from "../Modal.svelte";
	import { t } from "@/lib/i18n";

	interface Props {
		onClose: () => void;
	}

	let { onClose }: Props = $props();
</script>

<Modal title={t("account.about.title")} {onClose} maxWidth="400px">
	<div class="content">
		<div class="inner">
			<p>
				{t("account.about.desc")}
			</p>
			<div class="horizontal-icon-list">
				<a
					href="https://github.com/tdebuilt/tickarr"
					target="_blank"
					title="Github"
				>
					<Icon i="git-branch" wh={60} />
					{t("account.about.sourceCodeLine1")}<br />
					{t("account.about.sourceCodeLine2")}
				</a>
				<a
					href="https://watcharr.app/"
					target="_blank"
					title={t("account.about.websiteTitle")}
				>
					<Icon i="website" wh={60} />
					{t("account.about.websiteLine1")}<br />
					{t("account.about.websiteLine2")}
				</a>
			</div>
			<h5 class="norm">{t("account.about.databases")}</h5>
			<div class="horizontal-icon-list">
				<a href="https://www.themoviedb.org/" target="_blank" title="TMDB">
					<Icon i="tmdb" wh={60} />
				</a>
				<a href="https://www.igdb.com/" target="_blank" title="IGDB">
					<Icon i="igdb" wh={60} />
				</a>
				<a href="https://openlibrary.org/" target="_blank" title="OpenLibrary">
					<Icon i="openlibrary" wh={60} />
				</a>
			</div>
			<h5 class="norm">
				<!-- Linking to the file in `dev` branch would break every old version of
				 Watcharr if the file were ever moved in the future. Using the current version
				 as the branch should ensure this file is always accessible (but only as up to
				 date as the current version) -->
				<a
					href="https://github.com/tdebuilt/tickarr/blob/v{__WATCHARR_VERSION__}/ATTRIBUTION.md"
					target="_blank"
				>
					{t("account.about.attribution")}
				</a>
			</h5>
		</div>
	</div>
</Modal>

<style lang="scss">
	p {
		margin: 8px 0px;
	}

	h5.norm {
		margin: 8px 0px;

		> a {
			text-decoration: underline;
		}
	}

	div.horizontal-icon-list {
		display: flex;
		justify-content: center;
		align-items: center;
		padding-bottom: 20px;
		padding-top: 5px;

		> a {
			display: flex;
			flex-flow: column;
			align-items: center;
			gap: 5px;
			margin: 0 10px;
			text-align: center;
		}
	}

	a {
		transition: opacity 150ms ease-in;

		&:hover {
			opacity: 0.5;
		}
	}
</style>
