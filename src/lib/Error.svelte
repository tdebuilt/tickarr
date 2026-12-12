<script lang="ts">
	import { ReqerError } from "./util/fetch";
	import { t } from "@/lib/i18n";

	interface Props {
		pretty: string;
		error: unknown;
		onRetry?: () => void | undefined;

		/** Override default margin. */
		margin?: string;
	}

	let { pretty, error, onRetry = undefined, margin }: Props = $props();
</script>

<div class="error-wrap">
	<div style:margin>
		<div class="error-text">
			<strong>{pretty}</strong>
			{#if error instanceof Error && error.message}
				<p>{error.message}</p>
				{#if error instanceof ReqerError && (error.body as { error?: string } | undefined)?.error}
					<p>{(error.body as { error: string }).error}</p>
				{/if}
			{:else if typeof error == "string"}
				<p>{error}</p>
			{:else}
				<p>{JSON.stringify(error)}</p>
			{/if}
		</div>
		<div>
			{#if onRetry}
				<button onclick={onRetry}>{t("account.error.tryAgain")}</button>
			{/if}
		</div>
	</div>
</div>

<style lang="scss">
	div.error-wrap {
		display: flex;
		justify-content: center;
		width: 100%;

		& > div {
			display: flex;
			justify-content: center;
			flex-flow: row wrap;
			width: 100%;
			max-width: 500px;
			gap: 5px;
			border-radius: 8px;
			padding: 10px;
			margin: 15px 5px;
			color: white;
			background-color: $error;

			& > div {
				display: flex;
				justify-content: center;
				flex-flow: column;
				width: max-content;

				&:first-of-type {
					margin-right: auto;
				}

				&:last-of-type {
					margin-left: auto;
				}
			}

			button {
				width: fit-content;
			}
		}
	}
</style>
