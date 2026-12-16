// send by name: the command is the hook's argument, not a literal.
import { defineHook, send } from "templatic";

// Typing settles for this long before the page follows it.
const debounceMs = 300;

// Without JS the form GETs the page with the search in the URL. The hook
// raises the command named by args with the form's fields instead, on
// submit and once typing settles, so the region swaps in place and the
// URL is pushed. After every other navigation (a tab, sort, paging, back
// and forward) the hidden fields and the search follow the URL.
defineHook<string>("search", {
	mounted({ el, args, signal, on }) {
		if (!(el instanceof HTMLFormElement)) return;
		const q = el.elements.namedItem("q");
		if (!(q instanceof HTMLInputElement)) return;
		const hidden = [...el.querySelectorAll<HTMLInputElement>("input[type=hidden]")];
		let timer: ReturnType<typeof setTimeout> | undefined;
		let inflight = 0;
		signal.addEventListener("abort", () => clearTimeout(timer));

		const search = (): void => {
			clearTimeout(timer);
			inflight++;
			// Fields not in the form (page, the open item) start over.
			send(args, Object.fromEntries(new FormData(el)))
				.catch((err) => console.warn(`search: ${args} failed`, err))
				.finally(() => inflight--);
		};
		el.addEventListener("submit", (ev) => {
			ev.preventDefault();
			search();
		}, { signal });
		q.addEventListener("input", () => {
			clearTimeout(timer);
			timer = setTimeout(() => {
				const here = new URL(location.href).searchParams.get("q") ?? "";
				if (q.value.trim() !== here) search();
			}, debounceMs);
		}, { signal });
		on("nav", ({ url }) => {
			const params = new URL(url, location.href).searchParams;
			for (const h of hidden) h.value = params.get(h.name) ?? "";
			// A push from this hook's own search: keep what is being typed.
			if (inflight > 0) return;
			const next = params.get("q") ?? "";
			if (q.value.trim() !== next) q.value = next;
		});
	},
});
