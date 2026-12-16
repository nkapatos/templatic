import { isReady, onReady, readConfig, sessionID } from "./tc";

// Topics this connection is subscribed to; a new connection starts from what the page holds.
const subscribed = new Set<string>();

// Each form reports the topics the page holds (collections, cells and regions) at their versions (-1: none known).
const sources: Array<() => Map<string, number>> = [];
const collectionSources: Array<() => Map<string, number>> = [];

// The stream's URL has room for about this many bytes of c=; the topics left out are subscribed after ready.
const MAX_HELD_BYTES = 4096;

/** holdsFrom adds a source of the topics the page holds and their versions; collections lead in the stream's c=. */
export function holdsFrom(fn: () => Map<string, number>, collections = false): void {
	(collections ? collectionSources : sources).push(fn);
}

function mergeInto(out: Map<string, number>, list: Array<() => Map<string, number>>): void {
	for (const fn of list) {
		for (const [topic, v] of fn()) {
			const prev = out.get(topic);
			if (prev === undefined || prev < 0) out.set(topic, v);
			else if (v >= 0) out.set(topic, Math.min(prev, v));
		}
	}
}

// Collection topics come first, so the c= cap leaves out cells and regions before collections.
function held(): Map<string, number> {
	const out = new Map<string, number>();
	mergeInto(out, collectionSources);
	mergeInto(out, sources);
	return out;
}

let leftOut = false;

/** heldParam returns the c= value a new stream carries (topic:ver pairs) and marks those topics subscribed. */
export function heldParam(): string {
	subscribed.clear();
	const pairs: string[] = [];
	let size = 0;
	leftOut = false;
	for (const [topic, v] of held()) {
		const pair = v < 0 ? topic : `${topic}:${v}`;
		// +3 for the encoded comma
		const cost = encodeURIComponent(pair).length + 3;
		if (size + cost > MAX_HELD_BYTES) {
			leftOut = true;
			continue;
		}
		size += cost;
		subscribed.add(topic);
		pairs.push(pair);
	}
	return pairs.join(",");
}

/** resubscribeLeftOut subscribes the topics the last stream's c= had no room for; call it when a stream is ready. */
export function resubscribeLeftOut(): void {
	if (leftOut) subscribeMissing(held());
}

let recheckOnReady = false;

/**
 * subscribeMissing subscribes to the topics in topics this connection is not subscribed to yet. Before the session
 * is ready it waits for ready, then subscribes whatever the stream's URL did not carry.
 */
export function subscribeMissing(topics: Map<string, number>): void {
	if (!isReady()) {
		if (!recheckOnReady) {
			recheckOnReady = true;
			onReady(() => {
				recheckOnReady = false;
				subscribeMissing(held());
			});
		}
		return;
	}
	const fresh: Record<string, number> = {};
	let any = false;
	for (const [topic, v] of topics) {
		if (subscribed.has(topic)) continue;
		fresh[topic] = v;
		any = true;
	}
	if (any) post(fresh);
}

/** catchUp asks for what a page at version ver of topic missed; the answer arrives on the stream. */
export function catchUp(topic: string, ver: number): void {
	post({ [topic]: ver });
}

/** unsubscribeUnused tells the server about subscribed topics the page no longer holds, after markup changes. */
export function unsubscribeUnused(): void {
	if (!isReady()) return;
	const keep = held();
	const gone = [...subscribed].filter((topic) => !keep.has(topic));
	if (gone.length > 0) postUnsubscribe(gone);
}

function postUnsubscribe(topics: string[]): void {
	for (const topic of topics) subscribed.delete(topic);
	const cfg = readConfig();
	void fetch(cfg.commands, {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ sid: sessionID(), unsubscribe: topics }),
	})
		.then((res) => {
			if (!res.ok && res.status !== 409) throw new Error(`unsubscribe answered ${res.status}`);
		})
		.catch((err: unknown) => {
			for (const topic of topics) subscribed.add(topic);
			console.warn("tc: unsubscribe failed — the server may keep sending removed topics", err);
		});
}

// Before ready there is no session to subscribe; the next connect reports what the page holds anyway.
function post(topics: Record<string, number>): void {
	if (!isReady()) return;
	for (const topic of Object.keys(topics)) subscribed.add(topic);
	const cfg = readConfig();
	void fetch(cfg.commands, {
		method: "POST",
		headers: { "Content-Type": "application/json" },
		body: JSON.stringify({ sid: sessionID(), subscribe: topics }),
	})
		.then((res) => {
			// 409: the server no longer holds the session; the stream's reconnect resyncs the page
			if (!res.ok && res.status !== 409) throw new Error(`subscribe answered ${res.status}`);
		})
		.catch((err: unknown) => {
			for (const topic of Object.keys(topics)) subscribed.delete(topic);
			console.error("tc: subscribe failed — the page reloads to catch up", err);
			location.reload();
		});
}
