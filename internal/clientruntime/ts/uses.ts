import { CELL_ATTR_MARKER, CELL_ATTR_PREFIX, CELL_MARKER, REGION_MARKER } from "./live-markers";
import { subscribeMissing } from "./subscribe";
import { holdsFrom } from "./topic-demand";
import { onCellWanted, wantedCells } from "./tc";

/** usedIn maps each cell or region topic under root that the page uses to -1: markup that shows it. */
export function usedIn(root: ParentNode = document): Map<string, number> {
	const out = new Map<string, number>();
	const add = (topic: string | null): void => {
		if (topic) out.set(topic, -1);
	};
	const each = (selector: string, fn: (el: Element) => void): void => {
		for (const el of root.querySelectorAll(selector)) fn(el);
		if (root instanceof Element && root.matches(selector)) fn(root);
	};
	for (const marker of [CELL_MARKER, REGION_MARKER]) {
		each(`[${marker}]`, (el) => add(el.getAttribute(marker)));
	}
	each(`[${CELL_ATTR_MARKER}]`, (el) => {
		for (const name of el.getAttributeNames()) {
			if (name.startsWith(CELL_ATTR_PREFIX)) add(el.getAttribute(name));
		}
	});
	return out;
}

holdsFrom(() => {
	const out = usedIn();
	for (const topic of wantedCells()) out.set(topic, -1);
	return out;
});

onCellWanted((topic) => subscribeMissing(new Map([[topic, -1]])));

/** subscribeUsed subscribes to the cell and region topics under root this connection is not subscribed to yet. */
export function subscribeUsed(root: ParentNode): void {
	subscribeMissing(usedIn(root));
}
