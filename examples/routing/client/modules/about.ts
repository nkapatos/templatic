// A page-only module: the server renders a ui.Module("about") marker in this
// page's body, and the head runtime resolves it through the manifest. Importing
// the module evaluates it once; init() runs per fresh DOM so a revisited page
// (after a body swap) is initialized again.
export function init(): void {
	const el = document.querySelector<HTMLElement>("[data-about-script]");
	if (!el || el.dataset.tcInit === "1") return;
	el.dataset.tcInit = "1";
	el.textContent = `page module initialized at ${new Date().toLocaleTimeString()}`;
}
