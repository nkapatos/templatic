const sources: Array<() => Map<string, number>> = [];
const collectionSources: Array<() => Map<string, number>> = [];
const componentTopics = new Map<string, number>();
const listeners = new Set<() => void>();
let changed = false;

/** holdsFrom adds a source of held topics; versioned collections take precedence. */
export function holdsFrom(source: () => Map<string, number>, collections = false): void {
	(collections ? collectionSources : sources).push(source);
}

/** heldTopics is the page's current demand, independent of any connection. */
export function heldTopics(): Map<string, number> {
	const topics = new Map<string, number>();
	for (const source of [...collectionSources, ...sources]) {
		for (const [topic, version] of source()) {
			const previous = topics.get(topic);
			if (previous === undefined || previous < 0) topics.set(topic, version);
			else if (version >= 0) topics.set(topic, Math.min(previous, version));
		}
	}
	for (const topic of componentTopics.keys()) {
		if (!topics.has(topic)) topics.set(topic, -1);
	}
	return topics;
}

/** onComponentDemandChange reports coalesced component mounts and removals. */
export function onComponentDemandChange(fn: () => void): void {
	listeners.add(fn);
}

function notify(): void {
	if (changed) return;
	changed = true;
	queueMicrotask(() => {
		changed = false;
		for (const fn of listeners) fn();
	});
}

/** holdComponentTopic retains demand while a generated component uses the topic. */
export function holdComponentTopic(topic: string): () => void {
	componentTopics.set(topic, (componentTopics.get(topic) ?? 0) + 1);
	notify();
	let held = true;
	return () => {
		if (!held) return;
		held = false;
		const count = componentTopics.get(topic)!;
		if (count === 1) componentTopics.delete(topic);
		else componentTopics.set(topic, count - 1);
		notify();
	};
}
