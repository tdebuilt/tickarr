import { redirect } from "@sveltejs/kit";

/**
 * The mobile screens under /m are the default interface. The original list
 * stays reachable with ?classic=1, linked from the "Plus" screen, so no
 * feature becomes unreachable.
 */
export function load({ url }) {
	if (!url.searchParams.has("classic")) {
		redirect(307, "/m");
	}
	return {};
}
