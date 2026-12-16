// A page-only module: the server renders its script tag in this page's head.
// Importing it runs top-level code once; init() runs per fresh DOM so a
// revisited page (after a body swap) is initialized again.
export function init(): void {
	const el = document.querySelector<HTMLElement>("[data-about-script]");
	if (!el || el.dataset.tcInit === "1") return;
	el.dataset.tcInit = "1";
	el.textContent = `page module initialized at ${new Date().toLocaleTimeString()}`;
}

init();
