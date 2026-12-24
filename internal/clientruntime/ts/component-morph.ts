import { recordListenerError } from "./tc";

/** refreshComponent reconciles a retained generated component after its markup changes. */
export function refreshComponent(node: Node): void {
	const el = node as Element & { __tcAfterMorph?: () => void };
	try {
		el.__tcAfterMorph?.();
	} catch (err) {
		recordListenerError(`component ${el.localName} update`, err);
	}
}
