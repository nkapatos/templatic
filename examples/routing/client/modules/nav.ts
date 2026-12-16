// The smallest one-way swap loop:
//   click -> fetch the same URL -> swap <body> -> update history -> settle.
// This module no longer imports a morph library or knows about page modules:
// the head runtime owns page lifecycle, and the body is replaced fresh.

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
		console.warn("tc: server settle failed", err);
	}
}

function pageReady(root: ParentNode): Promise<boolean> {
	return new Promise((resolve) => {
		let done = false;
		const finish = (ok = true): void => {
			if (done) return;
			done = true;
			resolve(ok);
		};
		const ev = new CustomEvent<{ root: ParentNode; done: (ok?: boolean) => void }>("tc:page", {
			detail: { root, done: finish },
			cancelable: true,
		});
		document.dispatchEvent(ev);
		// No runtime listening: the DOM swap still stands, so do not stall.
		if (!ev.defaultPrevented) finish(true);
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

		// Let the old page modules release page-owned resources before their DOM
		// disappears. Then replace the body wholesale: fresh DOM, fresh nodes.
		document.dispatchEvent(new CustomEvent("tc:before"));
		document.title = doc.title;
		if (doc.documentElement.lang) document.documentElement.lang = doc.documentElement.lang;
		document.body.innerHTML = doc.body.innerHTML;

		if (!(await pageReady(document.body))) {
			if (id !== serial) return;
			fallback(url, mode);
			return;
		}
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
