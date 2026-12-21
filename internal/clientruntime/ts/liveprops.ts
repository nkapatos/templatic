import { state, type Signal } from "./components";
import { cell } from "./tc";

/** LiveSignal is a component script signal kept current by a server cell. */
export interface LiveSignal<T> extends Signal<T> {
	dispose(): void;
}

/** readLiveProps reads the live prop topic map from a component's props marker. */
export function readLiveProps(el: Element): Record<string, string> {
	const script = el.querySelector(":scope > script[type='application/tc-props']");
	const raw = script?.getAttribute("data-tc-live");
	if (!raw) return {};
	try {
		const parsed = JSON.parse(raw) as unknown;
		return parsed && typeof parsed === "object" ? (parsed as Record<string, string>) : {};
	} catch (err) {
		console.warn("tc: bad live props payload", err);
		return {};
	}
}

/** liveCell creates a signal seeded from the component's props and updated by the cell topic. */
export function liveCell<T>(props: unknown, live: Record<string, string>, field: string): LiveSignal<T> {
	const initial = props && typeof props === "object" ? (props as Record<string, unknown>)[field] : undefined;
	const sig = state(initial as T);
	const topic = live[field];
	if (!topic) {
		return Object.assign(sig, { dispose() {} });
	}
	const source = cell<T>(topic);
	const current = source.get();
	if (current !== undefined) sig.value = current;
	const stop = source.subscribe((v) => {
		sig.value = v;
	});
	return Object.assign(sig, {
		dispose() {
			stop();
		},
	});
}
