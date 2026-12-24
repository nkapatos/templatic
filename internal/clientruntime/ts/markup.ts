import { refreshComponent } from "./component-morph";

interface MarkupObserver {
	beforeMorph(oldNode: Node, newNode: Node): void;
	afterMorph(node: Node): void;
	inserted(root: ParentNode): void;
	removing(node: Node): void;
}

let observer: MarkupObserver | undefined;

/** observeMarkup installs lifecycle observation for an explicitly enabled extension. */
export function observeMarkup(extension: MarkupObserver): void {
	observer = extension;
}

/** markupInserted notifies the extension after new markup is connected. */
export function markupInserted(root: ParentNode): void {
	observer?.inserted(root);
}

/** markupRemoving notifies the extension before markup is disconnected. */
export function markupRemoving(node: Node): void {
	observer?.removing(node);
}

/** morphCallbacks refresh retained generated components and notify the optional observer. */
export const morphCallbacks = {
	// Keep the focused field's current value until focus moves away.
	beforeAttributeUpdated(attr: string, node: Node): boolean {
		const active = document.activeElement;
		if (!active) return true;
		if ((attr === "value" || attr === "checked") && node === active) {
			return !(node instanceof HTMLInputElement || node instanceof HTMLTextAreaElement);
		}
		if (attr === "selected" && node instanceof HTMLOptionElement) {
			return !(active instanceof HTMLSelectElement && node.closest("select") === active);
		}
		return true;
	},
	beforeNodeMorphed(oldNode: Node, newNode: Node): boolean {
		observer?.beforeMorph(oldNode, newNode);
		return true;
	},
	afterNodeMorphed(node: Node): void {
		refreshComponent(node);
		observer?.afterMorph(node);
	},
	beforeNodeRemoved(node: Node): boolean {
		markupRemoving(node);
		return true;
	},
};
