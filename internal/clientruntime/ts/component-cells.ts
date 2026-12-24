import { state, type Signal } from "./components";
import { latestCell, on } from "./tc";
import { holdComponentTopic } from "./topic-demand";

const markerSelector = ":scope > script[type='application/tc-cell']";

/** componentCellKey identifies a component instance's bound topics, not their values. */
export function componentCellKey(host: Element): string {
	return JSON.stringify(Array.from(host.querySelectorAll<HTMLScriptElement>(markerSelector),
		el => [el.dataset.tcName, el.dataset.tcTopic]));
}

/** componentCell reads the SSR seed and holds the topic for this mounted instance. */
export function componentCell<T>(host: Element, name: string): Readonly<Signal<T>> & { dispose(): void } {
	const marker = Array.from(host.querySelectorAll<HTMLScriptElement>(markerSelector))
		.find(el => el.dataset.tcName === name);
	const topic = marker?.dataset.tcTopic;
	if (!topic || !marker?.textContent) throw new Error(`tc: missing cell binding ${name}`);
	const seed = JSON.parse(marker.textContent) as { v: T; ver: number };
	const cached = latestCell(topic);
	const initial = cached?.version !== undefined && cached.version > seed.ver
		? { value: cached.value as T, version: cached.version }
		: { value: seed.v, version: seed.ver };
	let { version } = initial;
	const sig = state(initial.value);
	const release = holdComponentTopic(topic);
	const stop = on("cell", (event) => {
		if (event.topic !== topic) return;
		const next = latestCell(topic);
		if (!next || next.version === undefined || next.version <= version) return;
		version = next.version;
		sig.value = next.value as T;
	});
	return {
		get value() { return sig.value; },
		subscribe: sig.subscribe,
		dispose() {
			stop();
			release();
		},
	};
}
