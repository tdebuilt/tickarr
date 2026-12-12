import { req } from "../util/api";
import { notify } from "../util/notify";
import type { Tag } from "@/types";
import { t } from "@/lib/i18n";

export async function tagWatched(
	watchedId: number,
	tag: Tag,
): Promise<boolean> {
	const nid = notify({ text: t("notify.tagging"), type: "loading" });
	if (typeof watchedId !== "number") {
		notify({
			id: nid,
			text: t("notify.tagNotFound"),
			type: "error",
		});
		return false;
	}
	return await req
		.post(`/watched/${watchedId}/tag/${tag.id}`)
		.then((resp) => {
			console.log("tagWatched: Success.", resp);
			notify({ id: nid, text: t("notify.tagged"), type: "success" });
			return true;
		})
		.catch((err) => {
			console.error("tagWatched: Request failed!", err);
			notify({ id: nid, text: t("notify.failedTag"), type: "error" });
			return false;
		});
}

export async function untagWatched(
	watchedId: number,
	tag: Tag,
): Promise<boolean> {
	const nid = notify({ text: t("notify.untagging"), type: "loading" });
	if (typeof watchedId !== "number") {
		notify({
			id: nid,
			text: t("notify.untagNotFound"),
			type: "error",
		});
		return false;
	}
	return await req
		.delete(`/watched/${watchedId}/tag/${tag.id}`)
		.then((resp) => {
			console.log("untagWatched: Success.", resp);
			notify({ id: nid, text: t("notify.untagged"), type: "success" });
			return true;
		})
		.catch((err) => {
			console.error("untagWatched: Request failed!", err);
			notify({ id: nid, text: t("notify.failedUntag"), type: "error" });
			return false;
		});
}
