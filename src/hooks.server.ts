import type { Handle } from "@sveltejs/kit";

/**
 * Every page is answered with a `Link` header listing the route's css as
 * `rel=preload`. On the classic /movie/ and /tv/ pages that header is 4.7 kB,
 * above nginx's default 4 kB `proxy_buffer_size`, and the reverse proxy turns
 * the whole response into a 502 - "upstream sent too big header".
 *
 * Found on 2026-09-21: a film opened from the mobile add screen falls back to
 * the classic page, which was unreachable through the proxy while perfectly
 * fine on the container. Nothing had ever opened one that way before.
 *
 * It is dropped rather than trimmed because it says nothing new: the same files
 * are already in the html as 21 `<link rel="stylesheet">` tags, which is what
 * the browser acts on. What is lost is a few ms of head start before the html
 * is parsed; what is gained is a page that answers at all.
 *
 * ⚠ This does NOT make the proxy's buffer any bigger. Our own /m/tv/ measured
 * 3.5 kB of the 4 kB before this, so the next app behind the same proxy can
 * still walk into it.
 */
export const handle: Handle = async ({ event, resolve }) => {
	const response = await resolve(event);
	response.headers.delete("link");
	return response;
};
