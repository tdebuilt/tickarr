<script lang="ts">
	import Icon from "@/lib/Icon.svelte";
	import Modal from "@/lib/Modal.svelte";
	import { t } from "@/lib/i18n";

	let modalShown = $state(false);
</script>

<button
	onclick={() => (modalShown = true)}
	style="width: min-content; margin-left:auto; gap: 5px;"
>
	<Icon i="filter" wh={16} /> {t("misc.filters.button")}
</button>

{#if modalShown}
	<Modal title={t("misc.filters.helpTitle")} onClose={() => (modalShown = false)}>
		<div class="modal-inner">
			<p>
				{t("misc.filters.intro")}
			</p>
			<p><b>{t("misc.filters.supported")}</b></p>
			<ul>
				<li>
					<b>year</b>, <b>y</b> - {t("misc.filters.yearBefore")}
					<i>{t("misc.filters.yearEmphasis")}</i>
					{t("misc.filters.yearAfter")}
				</li>
				<li>
					<b>fyear</b>, <b>fy</b> - {t("misc.filters.fyearBefore")}
					<i>{t("misc.filters.fyearEmphasis")}</i>
					{t("misc.filters.fyearAfter")}
				</li>
				<li>
					<b>adult</b> - {t("misc.filters.adult")}
				</li>
			</ul>
			<p><b>{t("misc.filters.examples")}</b></p>
			<ul>
				<li>
					<b>{t("misc.filters.exampleAnyYear")}</b>
					<ul>
						<li>Spider Man year:2026</li>
						<li>Spider Man y:2026</li>
					</ul>
				</li>
				<li>
					<b>{t("misc.filters.exampleFirstYear")}</b>
					<ul>
						<li>Spider Man fyear:2026</li>
						<li>Spider Man fy:2026</li>
					</ul>
				</li>
				<li>
					<b>{t("misc.filters.exampleAdult")}</b>
					<ul>
						<li>Spider Man adult:1</li>
					</ul>
				</li>
			</ul>
		</div>
	</Modal>
{/if}

<style lang="scss">
	.modal-inner {
		display: flex;
		flex-flow: column;
		gap: 5px;

		ul {
			list-style: inside;
			margin-left: 5px;
		}

		ul li > ul {
			list-style: inside circle;
			margin-left: 15px;
		}
	}
</style>
