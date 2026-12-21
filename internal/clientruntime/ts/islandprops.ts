import { isSnapshot, seed } from "./data";
import { readProps } from "./props";
import { bindsOfTag } from "./tc";

/** readIslandProps parses props and unwraps any bound live.Snapshot field into collection items. */
export function readIslandProps<T>(el: Element): T | null {
	const props = readProps<Record<string, unknown>>(el);
	if (props && typeof props === "object") unwrapSnapshots(el, props);
	return props as T | null;
}

// A field bound to a data collection arrives as a live.Snapshot: the page holds the collection from it, and the
// island gets the items.
function unwrapSnapshots(el: Element, props: Record<string, unknown>): void {
	const tag = el.getAttribute("data-tc-island") ?? el.localName;
	for (const b of bindsOfTag(tag)) {
		const v = props[b.field];
		if (isSnapshot(v)) props[b.field] = seed(b.topic, v);
	}
}
