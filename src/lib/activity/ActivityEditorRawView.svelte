<script lang="ts">
	import { t } from "@/lib/i18n";
	import type { Activity } from "@/types";
	import Collapsible from "../Collapsible.svelte";

	interface Props {
		activity: Activity;
	}

	let { activity }: Props = $props();
</script>

<Collapsible title={t("misc.activity.viewRaw")}>
	<div>
		<pre>{JSON.stringify(activity, undefined, 2)}</pre>
	</div>
</Collapsible>

<style lang="scss">
	div {
		overflow: auto;
	}
</style>
