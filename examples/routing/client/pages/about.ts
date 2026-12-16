// A page module authored as plain TypeScript. The build wraps it in a
// generated entry that registers its exported lifecycle hooks with the shared
// runtime registry; this module never touches the DOM at import time.
export function init(root: ParentNode = document): void {
	const el = root.querySelector<HTMLElement>("[data-about-script]");
	if (!el || el.dataset.tcInit === "1") return;
	el.dataset.tcInit = "1";
	el.textContent = `page module initialized at ${new Date().toLocaleTimeString()}`;
}

export function destroy(_root: ParentNode): void {
	// Nothing owned outside the DOM in this demo; the hook is here to show the
	// generated wrapper's cleanup path.
}
