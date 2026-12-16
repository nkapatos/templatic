// The global app entry loaded by Boot on every page. It defines runtime hooks;
// page modules still load per page through the generated descriptor/registry.
import { defineHook } from "templatic";

defineHook<{ page?: string }>("routing-demo", {
	mounted({ el, args }) {
		const html = el as HTMLElement;
		html.dataset.routingHook = "mounted";
		html.dataset.routingHookPage = args?.page ?? "";
	},
	destroyed({ args }) {
		document.documentElement.dataset.lastDestroyedHook = args?.page ?? "";
	},
});
