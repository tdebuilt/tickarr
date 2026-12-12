<script lang="ts">
	import Modal from "../Modal.svelte";
	import type { Signal } from "../util/signal";
	import { t } from "@/lib/i18n";

	interface Props {
		onDecision: Signal<boolean>;
	}

	let { onDecision }: Props = $props();
</script>

<Modal
	title={t("misc.countPlay.title")}
	desc={t("misc.countPlay.desc")}
	maxWidth="450px"
>
	<div class="button-row">
		<button class="danger" onclick={() => onDecision.fire(false)}>
			{t("misc.countPlay.no")}
		</button>
		<button onclick={() => onDecision.fire(true)}>
			{t("misc.countPlay.yes")}
		</button>
	</div>
</Modal>

<style lang="scss">
	.button-row {
		display: flex;
		flex-flow: row;
		justify-content: space-between;
		margin-top: 10px;

		button {
			margin-top: auto;
			width: max-content;
		}
	}
</style>
