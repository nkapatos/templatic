// A page module authored as plain TypeScript. The build wraps it in a
// generated entry that registers its exported lifecycle hook with the shared
// runtime registry; this module never touches the DOM at import time.
export function init(root: ParentNode = document): void {
	const el = root.querySelector<HTMLElement>("[data-about-script]");
	if (!el || el.dataset.tcInit === "1") return;
	el.dataset.tcInit = "1";
	el.textContent = `page module initialized at ${new Date().toLocaleTimeString()}`;
}
