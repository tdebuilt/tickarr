/**
 * Remembered progress, so a reload stops reshuffling the list.
 *
 * The list cannot place a show in "to watch" or "up to date" until its details
 * land, and it deliberately shows an unresolved show under "to watch" rather
 * than hiding it. That is right on a first visit and wrong on every reload
 * after: every show appears, then leaves one by one as the answers arrive.
 * Replaying the last answer lets each row render in its final tab straight
 * away; the network pass still runs behind it and corrects the rare row that
 * really changed.
 *
 * ⛔ `Raw` carries two `Set`s, and `JSON.stringify` turns a `Set` into `{}`
 * WITHOUT ERROR. Storing an Info as-is would therefore lose every watched
 * episode in silence, and the "mark watched" button would then offer an
 * episode the user has already seen. The two conversions below exist for that
 * single reason - do not "simplify" them away.
 */
import type { Info, Raw } from "./progress";

const KEY = "m:progress:v1";

/**
 * Even with the same ticks, an episode airs and moves a show from "up to date"
 * to "to watch" on its own. Past this, an entry is replayed but the row is
 * refreshed first.
 */
const MAX_AGE_MS = 6 * 60 * 60 * 1000;

type StoredRaw = Omit<Raw, "seasonDone" | "epDone"> & {
	seasonDone: number[];
	epDone: string[];
};

type Entry = {
	/** `updatedAt` of the watched row this was computed from. */
	u: string;
	/** When it was computed. */
	t: number;
	i: Omit<Info, "raw"> & { raw?: StoredRaw };
};

type Bucket = { who: number; entries: Record<string, Entry> };

export type Cached = {
	info: Record<number, Info>;
	/** `updatedAt` each entry was computed from, to spot the stale ones. */
	stamp: Record<number, string>;
};

const EMPTY: Cached = { info: {}, stamp: {} };

/**
 * Which account the bucket belongs to, from the session token.
 *
 * Not the username: it is fetched by the layout and is still undefined when
 * this page mounts, which is precisely the moment the cache has to be read.
 * The token is in local storage already and is there synchronously. Only a
 * hash of it is written, never the token itself.
 */
function who(): number | undefined {
	try {
		const token = localStorage.getItem("token");
		if (!token) return undefined;
		// FNV-1a, 32 bits. A fingerprint, not a secret: it only has to tell two
		// accounts apart on the same browser.
		let h = 0x811c9dc5;
		for (let i = 0; i < token.length; i++) {
			h ^= token.charCodeAt(i);
			h = Math.imul(h, 0x01000193) >>> 0;
		}
		return h;
	} catch {
		return undefined;
	}
}

function read(): Bucket | undefined {
	const me = who();
	if (me === undefined) return undefined;
	try {
		const raw = localStorage.getItem(KEY);
		if (!raw) return { who: me, entries: {} };
		const b = JSON.parse(raw) as Bucket;
		// Another account, or a re-login: start over rather than replay someone
		// else's progress.
		if (!b || b.who !== me) return { who: me, entries: {} };
		return { who: me, entries: b.entries ?? {} };
	} catch {
		return { who: me, entries: {} };
	}
}

/** Everything still worth replaying, with the Sets put back. */
export function loadProgress(): Cached {
	const b = read();
	if (!b) return EMPTY;
	const now = Date.now();
	const out: Cached = { info: {}, stamp: {} };
	for (const [id, e] of Object.entries(b.entries)) {
		if (!e?.i || typeof e.t !== "number") continue;
		if (now - e.t > MAX_AGE_MS) continue;
		const sr = e.i.raw;
		out.info[Number(id)] = {
			...e.i,
			raw: sr
				? {
						...sr,
						seasonDone: new Set(sr.seasonDone ?? []),
						epDone: new Set(sr.epDone ?? []),
					}
				: undefined,
		};
		out.stamp[Number(id)] = e.u;
	}
	return out;
}

// Writes are batched: the page resolves shows one by one, and rewriting the
// whole bucket on each would be quadratic for nothing.
let pending: Bucket | undefined;
let flush: ReturnType<typeof setTimeout> | undefined;

function schedule() {
	if (flush !== undefined) return;
	flush = setTimeout(() => {
		flush = undefined;
		const b = pending;
		pending = undefined;
		if (!b) return;
		try {
			localStorage.setItem(KEY, JSON.stringify(b));
		} catch (e) {
			// A full quota must not break the page: the list simply resolves
			// from the network next time, exactly as it did before.
			console.warn("m: could not store progress", e);
		}
	}, 300);
}

/** Keep one show's answer. Only a resolved one is worth replaying. */
export function rememberProgress(
	watchedId: number,
	updatedAt: string | undefined,
	info: Info,
) {
	if (info.state !== "ready") return;
	const b = pending ?? read();
	if (!b) return;
	const r = info.raw;
	b.entries[String(watchedId)] = {
		u: updatedAt ?? "",
		t: Date.now(),
		i: {
			...info,
			raw: r
				? {
						...r,
						seasonDone: [...r.seasonDone],
						epDone: [...r.epDone],
					}
				: undefined,
		},
	};
	pending = b;
	schedule();
}
