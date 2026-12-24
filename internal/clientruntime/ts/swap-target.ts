import { REGION_MARKER } from "./live-markers";

/** swapTargetMissing reports whether the command's declared region is absent. */
export function swapTargetMissing(trigger: Pick<Element, "getAttribute">, doc: Pick<Document, "querySelector">): boolean {
	const topic = trigger.getAttribute("data-tc-swaps");
	return !!topic && doc.querySelector(`[${REGION_MARKER}="${CSS.escape(topic)}"]`) === null;
}
