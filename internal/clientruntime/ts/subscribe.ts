import { isReady, onReady, readConfig, sessionID } from "./tc";
import { heldTopics, onComponentDemandChange } from "./topic-demand";

// Topics this connection is subscribed to; a new connection starts from what the page holds.
const subscribed = new Set<string>();
const pendingUnsubscribe = new Map<string, number>();
let inFlight: Promise<void> | undefined;

// The stream's URL has room for about this many bytes of c=; the topics left out are subscribed after ready.
const MAX_HELD_BYTES = 4096;

onComponentDemandChange(() => {
	subscribeMissing(heldTopics());
	unsubscribeUnused();
});

/** heldParam returns the c= value a new stream carries (topic:ver pairs) and marks those topics subscribed. */
export function heldParam(): string {
	subscribed.clear();
	const pairs: string[] = [];
	let size = 0;
	for (const [topic, v] of heldTopics()) {
		const pair = v < 0 ? topic : `${topic}:${v}`;
		// +3 for the encoded comma
		const cost = encodeURIComponent(pair).length + 3;
		if (size + cost > MAX_HELD_BYTES) continue;
		size += cost;
		// An older HTTP unsubscribe can finish after the stream opens.
		if (!pendingUnsubscribe.has(topic)) subscribed.add(topic);
		pairs.push(pair);
	}
	return pairs.join(",");
}

/** reconcileReady applies current demand, including topics left out of the stream URL. */
export function reconcileReady(): void {
	subscribeMissing(heldTopics());
	unsubscribeUnused();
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
				subscribeMissing(heldTopics());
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
	const keep = heldTopics();
	const gone = [...subscribed].filter((topic) => !keep.has(topic));
	if (gone.length > 0) postUnsubscribe(gone);
}

function postUnsubscribe(topics: string[]): void {
	for (const topic of topics) {
		subscribed.delete(topic);
		pendingUnsubscribe.set(topic, (pendingUnsubscribe.get(topic) ?? 0) + 1);
	}
	postDemand("unsubscribe", topics, (err) => {
		for (const topic of topics) {
			const count = pendingUnsubscribe.get(topic)!;
			if (count === 1) pendingUnsubscribe.delete(topic);
			else pendingUnsubscribe.set(topic, count - 1);
		}
		if (err) {
			for (const topic of topics) subscribed.add(topic);
			console.warn("tc: unsubscribe failed — the server may keep sending removed topics", err);
		}
	});
}

function post(topics: Record<string, number>): void {
	if (!isReady()) return;
	for (const topic of Object.keys(topics)) subscribed.add(topic);
	postDemand("subscribe", topics, (err) => {
		if (!err) return;
		for (const topic of Object.keys(topics)) subscribed.delete(topic);
		console.error("tc: subscribe failed — the page reloads to catch up", err);
		location.reload();
	});
}

// HTTP requests can overtake one another; the server must see demand changes in order.
function postDemand(action: "subscribe" | "unsubscribe", topics: Record<string, number> | string[], done: (error?: unknown) => void): void {
	const run = async () => {
		try {
			const res = await fetch(readConfig().commands, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify({ sid: sessionID(), [action]: topics }),
			});
			// 409: reconnect will resync an ended session.
			if (!res.ok && res.status !== 409) throw new Error(`${action} answered ${res.status}`);
		} catch (err) {
			done(err);
			return;
		}
		done();
	};
	const next = inFlight ? inFlight.then(run) : run();
	inFlight = next;
	void next.finally(() => {
		if (inFlight === next) inFlight = undefined;
	});
}
