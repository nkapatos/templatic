import { Idiomorph } from "idiomorph";

// The smallest one-way swap loop:
//   click -> fetch the same URL -> swap <body> -> update history -> settle.
// The server renders complete pages on the normal route handlers; this module
// never chooses a route or builds markup.

const NAV_OFF = "data-tc-nav";
const BUSY = "data-tc-nav-busy";
const HISTORY_KEY = "tcSwap";

let serial = 0;
let controller: AbortController | null = null;
let lastPath = location.pathname + location.search + location.hash;

function isHTML(res: Response): boolean {
	const type = res.headers.get("content-type") ?? "";
	return type.toLowerCase().includes("text/html");
}

function optedOut(el: Element | null): boolean {
	return el?.closest(`[${NAV_OFF}="off"]`) !== null;
}

function fallback(url: URL, mode: "push" | "pop"): void {
	// Full navigation is the universal escape hatch: the browser handles the
	// URL, redirects, status, cookies and the server-rendered error page.
	if (mode === "pop") location.reload();
	else location.assign(url.href);
}

async function settle(url: URL): Promise<void> {
	try {
		const res = await fetch("/_nav/settled", {
			method: "POST",
			headers: { "Content-Type": "application/json" },
			body: JSON.stringify({ path: url.pathname + url.search }),
			keepalive: true,
		});
		if (!res.ok) throw new Error(`settle answered ${res.status}`);
	} catch (err) {
		// The page already swapped; a failed notification is repaired by the
		// next navigation or reload, never by refusing to show the page.
		console.warn("tc: server settle failed", err);
	}
}

function pageReady(root: ParentNode): Promise<void> {
	return new Promise((resolve) => {
		let done = false;
		const finish = (): void => {
			if (done) return;
			done = true;
			resolve();
		};
		const ev = new CustomEvent<{ root: ParentNode; done: () => void }>("tc:page", {
			detail: { root, done: finish },
			cancelable: true,
		});
		document.dispatchEvent(ev);
		// No runtime listening: the DOM swap still stands, so do not stall.
		if (!ev.defaultPrevented) finish();
	});
}

async function swap(url: URL, mode: "push" | "pop"): Promise<void> {
	const id = ++serial;
	controller?.abort();
	const ac = new AbortController();
	controller = ac;
	document.documentElement.setAttribute(BUSY, "");

	try {
		const res = await fetch(url.href, {
			method: "GET",
			headers: {
				Accept: "text/html",
				"X-TC-Swap": "1",
			},
			credentials: "same-origin",
			signal: ac.signal,
		});

		if (id !== serial) return;
		// Redirects and errors take the browser's normal navigation path so
		// the URL, status, login flow and error page stay authoritative.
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
		Idiomorph.morph(document.body, doc.body, { morphStyle: "innerHTML" });

		// The page runtime owns initialization of the new DOM. If no runtime
		// is present the DOM swap still stands.
		await pageReady(document.body);
		if (id !== serial) return;

		if (mode === "push" && location.href !== url.href) {
			history.pushState({ [HISTORY_KEY]: true }, "", url.href);
		}
		lastPath = url.pathname + url.search + url.hash;
		if (url.hash) {
			const target = document.getElementById(decodeURIComponent(url.hash.slice(1)));
			if (target) target.scrollIntoView();
			else window.scrollTo(0, 0);
		} else if (mode === "push") {
			window.scrollTo(0, 0);
		}

		void settle(url);
	} catch (err) {
		if ((err as DOMException)?.name === "AbortError" || id !== serial) return;
		console.warn("tc: swap failed; falling back to full navigation", err);
		fallback(url, mode);
	} finally {
		if (id === serial) {
			controller = null;
			document.documentElement.removeAttribute(BUSY);
		}
	}
}

function onClick(ev: MouseEvent): void {
	if (ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
	if (document.documentElement.getAttribute(NAV_OFF) === "off") return;

	const anchor = ev.target instanceof Element ? ev.target.closest("a[href]") : null;
	if (!(anchor instanceof HTMLAnchorElement)) return;
	if (anchor.target && anchor.target !== "_self") return;
	if (anchor.hasAttribute("download") || optedOut(anchor)) return;

	const url = new URL(anchor.href, location.href);
	if (url.origin !== location.origin) return;
	if (url.protocol !== "http:" && url.protocol !== "https:") return;
	if (url.href === location.href) return;
	// Same-document anchors are the browser's job.
	if (url.pathname === location.pathname && url.search === location.search && url.hash) return;

	ev.preventDefault();
	void swap(url, "push");
}

function onPopState(): void {
	const url = new URL(location.href);
	if (url.pathname + url.search + url.hash === lastPath) return;
	void swap(url, "pop");
}

if (!(window as unknown as Record<string, unknown>).__tcSwapWired) {
	(window as unknown as Record<string, unknown>).__tcSwapWired = true;
	document.addEventListener("click", onClick);
	window.addEventListener("popstate", onPopState);
}
