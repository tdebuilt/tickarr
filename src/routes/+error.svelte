<script>
	import { goto } from "$app/navigation";
	import { page } from "$app/state";
	import { resolve } from "$app/paths";
	import { t } from "@/lib/i18n";
</script>

<div>
	<div>
		<h1>{page.status}</h1>
		{#if page.status === 404}
			<h4 class="norm">{t("account.error.notFound")}</h4>
		{:else if page.status === 500}
			<h4 class="norm">{t("account.error.serverBroke")}</h4>
		{:else if page?.error?.message}
			<h4 class="norm">{page.error.message}</h4>
		{:else}
			<h4 class="norm">{t("account.error.couldNotLoad")}</h4>
		{/if}
		<div class="btns">
			<button onclick={() => goto(resolve("/"))}>{t("account.error.home")}</button>
			<button onclick={() => location.reload()}>{t("account.error.refresh")}</button>
		</div>
	</div>
</div>

<style lang="scss">
	div {
		display: flex;
		flex-flow: column;
		align-items: center;
		justify-content: center;
		height: 100dvh;

		& > div {
			display: flex;
			flex-flow: column;
			max-width: 500px;
			height: max-content;
			align-items: center;
			justify-content: center;
			gap: 10px;
		}

		h1 {
			line-height: 23px;
		}

		&.btns {
			display: flex;
			flex-flow: row;
			gap: 5px;
			margin-top: 10px;
		}
	}
</style>
