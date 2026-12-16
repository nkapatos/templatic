// Experimental opt-in: a minimal body-swap navigation loop layered on the
// existing templatic runtime. The runtime stays alive in the document; this
// only intercepts plain links, fetches the same URL, replaces the body, and
// asks the public scan API to mount hooks/islands in the new DOM.

import { scan } from "templatic";

const NAV_OFF = "data-tc-nav";
const HISTORY_KEY = "tcSwap";

let serial = 0;
let controller: AbortController | null = null;
let lastPath = location.pathname + location.search + location.hash;

function isHTML(res: Response): boolean {
	return (res.headers.get("content-type") ?? "").toLowerCase().includes("text/html");
}

function fallback(url: URL, mode: "push" | "pop"): void {
	if (mode === "pop") location.reload();
	else location.assign(url.href);
}

async function swap(url: URL, mode: "push" | "pop"): Promise<void> {
	const id = ++serial;
	controller?.abort();
	const ac = new AbortController();
	controller = ac;
	document.documentElement.setAttribute("data-tc-nav-busy", "");

	try {
		const res = await fetch(url.href, {
			method: "GET",
			headers: { Accept: "text/html", "X-TC-Swap": "1" },
			credentials: "same-origin",
			signal: ac.signal,
		});
		if (id !== serial) return;
		if (res.status !== 200 || res.redirected || !isHTML(res)) {
			fallback(url, mode);
			return;
		}
		const text = await res.text();
		if (id !== serial) return;
		const doc = new DOMParser().parseFromString(text, "text/html");
		if (!doc.body || doc.documentElement.getAttribute(NAV_OFF) === "off") {
			fallback(url, mode);
			return;
		}

		document.title = doc.title;
		if (doc.documentElement.lang) document.documentElement.lang = doc.documentElement.lang;
		document.body.innerHTML = doc.body.innerHTML;
		await scan(document.body);
		if (id !== serial) return;

		if (mode === "push" && location.href !== url.href) {
			history.pushState({ [HISTORY_KEY]: true }, "", url.href);
		}
		lastPath = url.pathname + url.search + url.hash;
		window.scrollTo(0, 0);
	} catch (err) {
		if ((err as DOMException)?.name === "AbortError" || id !== serial) return;
		console.warn("tc: swap failed; falling back to full navigation", err);
		fallback(url, mode);
	} finally {
		if (id === serial) {
			controller = null;
			document.documentElement.removeAttribute("data-tc-nav-busy");
		}
	}
}

function onClick(ev: MouseEvent): void {
	if (ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
	if (document.documentElement.getAttribute(NAV_OFF) === "off") return;

	const anchor = ev.target instanceof Element ? ev.target.closest("a[href]") : null;
	if (!(anchor instanceof HTMLAnchorElement)) return;
	if (anchor.target && anchor.target !== "_self") return;
	if (anchor.hasAttribute("download") || anchor.hasAttribute("data-bs-toggle")) return;
	if (anchor.closest(`[${NAV_OFF}="off"]`)) return;

	const url = new URL(anchor.href, location.href);
	if (url.origin !== location.origin) return;
	if (url.href === location.href) return;
	if (url.pathname === location.pathname && url.search === location.search && url.hash) return;

	ev.preventDefault();
	void swap(url, "push");
}

function onPopState(ev: PopStateEvent): void {
	// The existing runtime owns popstate for command replay pairs. Leave those
	// to it; only handle our own swapped entries / the initial document entry.
	const state = ev.state as { tc?: unknown } | null;
	if (state && typeof state === "object" && "tc" in state) return;
	ev.stopImmediatePropagation();
	const url = new URL(location.href);
	if (url.pathname + url.search + url.hash === lastPath) return;
	void swap(url, "pop");
}

if (!(window as unknown as Record<string, unknown>).__tcSwapWired) {
	(window as unknown as Record<string, unknown>).__tcSwapWired = true;
	document.addEventListener("click", onClick);
	// Capture so plain swapped entries are handled before the runtime's
	// history handler sees them and reloads.
	window.addEventListener("popstate", onPopState, true);
}
