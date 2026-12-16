// Experimental opt-in for the duplicated app example: a minimal body-swap
// navigation loop layered on the existing templatic runtime. Boot keeps the
// live runtime/session in the persistent head; this module owns movement and
// asks the runtime to tear down old hooks and scan the new DOM.

import { scan, state, teardown } from "templatic";

interface BootConfig {
	stream?: string;
	commands?: string;
	assets?: string;
	token?: string;
}

function configKey(root: ParentNode): string | null {
	const script = root.querySelector('script[type="application/tc-config"]');
	if (!script?.textContent) return null;
	try {
		const cfg = JSON.parse(script.textContent) as BootConfig;
		return JSON.stringify([cfg.stream ?? "", cfg.commands ?? "", cfg.assets ?? "", Boolean(cfg.token)]);
	} catch {
		return "invalid";
	}
}

const documentConfig = configKey(document);

const NAV_OFF = "data-tc-nav";
const HISTORY_KEY = "tcSwap";

let serial = 0;
let controller: AbortController | null = null;
let lastPath = location.pathname + location.search + location.hash;

function isHTML(res: Response): boolean {
	return (res.headers.get("content-type") ?? "").toLowerCase().includes("text/html");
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
		const sid = state().sid;
		if (!sid) return; // static/no-live page: no session to sync
		const headers: Record<string, string> = { "Content-Type": "application/json", "X-TC-Sid": sid };
		const res = await fetch("/_nav/settled", {
			method: "POST",
			headers,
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

async function swap(url: URL, mode: "push" | "pop", replayAfter?: () => Promise<void>): Promise<void> {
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
		// Redirects and errors take the browser's normal navigation path so
		// the URL, status, login flow and error page stay authoritative.
		if (res.status !== 200 || res.redirected || !isHTML(res)) {
			fallback(url, mode);
			return;
		}
		const text = await res.text();
		if (id !== serial) return;
		const doc = new DOMParser().parseFromString(text, "text/html");
		if (!doc.body || doc.documentElement.getAttribute(NAV_OFF) === "off" || configKey(doc) !== documentConfig) {
			fallback(url, mode);
			return;
		}

		// Let templatic's hooks release their resources before their DOM
		// disappears; then replace the body wholesale.
		teardown(document.body);
		for (const attr of Array.from(doc.documentElement.attributes)) {
			if (attr.name === "data-tc-nav-busy") continue;
			document.documentElement.setAttribute(attr.name, attr.value);
		}
		document.title = doc.title;
		document.body.innerHTML = doc.body.innerHTML;

		if (!(await pageReady(document.body))) {
			if (id !== serial) return;
			fallback(url, mode);
			return;
		}
		await scan(document.body);
		if (id !== serial) return;
		if (replayAfter) await replayAfter();
		if (id !== serial) return;

		if (mode === "push" && location.href !== url.href) {
			history.pushState({ [HISTORY_KEY]: true }, "", url.href);
		}
		const at = mode === "push" ? url : new URL(location.href);
		lastPath = at.pathname + at.search + at.hash;
		if (at.hash) {
			const target = document.getElementById(decodeURIComponent(at.hash.slice(1)));
			if (target) target.scrollIntoView();
			else window.scrollTo(0, 0);
		} else if (mode === "push") {
			window.scrollTo(0, 0);
		}

		void settle(at);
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
	if (optedOut(anchor)) return;
	// Links that open dialogs or trigger runtime actions are not plain navigation.
	if (anchor.hasAttribute("data-tc-action") || anchor.hasAttribute("data-tc-hook")) return;

	const url = new URL(anchor.href, location.href);
	if (url.origin !== location.origin) return;
	if (url.href === location.href) return;
	if (url.pathname === location.pathname && url.search === location.search && url.hash) return;

	ev.preventDefault();
	void swap(url, "push");
}

interface PopDetail {
	state: unknown;
	pair: unknown;
	replay: () => Promise<void>;
}

function onPopState(ev: Event): void {
	const claim = ev as CustomEvent<PopDetail>;
	const detail = claim.detail;
	if (!detail) return;
	claim.preventDefault();
	const url = new URL(location.href);
	if (!detail.pair && url.pathname + url.search + url.hash === lastPath) return;
	void swap(url, "pop", detail.pair ? detail.replay : undefined);
}

if (!(window as unknown as Record<string, unknown>).__tcSwapWired) {
	(window as unknown as Record<string, unknown>).__tcSwapWired = true;
	document.addEventListener("click", onClick);
	window.addEventListener("tc:popstate", onPopState);
}
