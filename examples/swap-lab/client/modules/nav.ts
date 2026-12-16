// The smallest one-way swap loop:
//   click -> fetch the same URL -> swap <body> -> update history -> settle.
// The runtime handles hooks/islands/live scans; the head page runtime handles
// generated page-module descriptors; this module owns movement only.

import { Idiomorph } from "idiomorph";
import { scan, state, teardown } from "templatic";

const NAV_OFF = "data-tc-nav";
const BUSY = "data-tc-nav-busy";
const HISTORY_KEY = "tcSwap";

interface BootConfig {
	stream?: string;
	commands?: string;
	assets?: string;
	token?: string;
}

function tokenParams(token?: string): string {
	if (!token) return "";
	try {
		const body = token.split(".")[0] ?? "";
		const b64 = body.replace(/-/g, "+").replace(/_/g, "/");
		const claims = JSON.parse(atob(b64 + "=".repeat((4 - (b64.length % 4)) % 4))) as { p?: Record<string, unknown> };
		const params = Object.fromEntries(
			Object.entries(claims.p ?? {}).filter(([key]) => !key.startsWith("tc.")),
		);
		return JSON.stringify(params);
	} catch {
		return "";
	}
}

function configKey(root: ParentNode): string | null {
	const script = root.querySelector('script[type="application/tc-config"]');
	if (!script?.textContent) return null;
	try {
		const cfg = JSON.parse(script.textContent) as BootConfig;
		return JSON.stringify([
			cfg.stream ?? "",
			cfg.commands ?? "",
			cfg.assets ?? "",
			Boolean(cfg.token),
			tokenParams(cfg.token),
		]);
	} catch {
		return "invalid";
	}
}

const documentConfig = configKey(document);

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
		if (!doc.body || doc.documentElement.getAttribute(NAV_OFF) === "off" || configKey(doc) !== documentConfig) {
			// A different Boot shell (for example live <-> static, where the
			// destination has no live token) needs a fresh document.
			fallback(url, mode);
			return;
		}

		// Let templatic's hook instances release their resources before their DOM
		// disappears, then morph the body in place with Idiomorph.
		teardown(document.body);
		document.title = doc.title;
		for (const attr of Array.from(doc.documentElement.attributes)) {
			if (attr.name === "data-tc-nav-busy") continue;
			document.documentElement.setAttribute(attr.name, attr.value);
		}
		Idiomorph.morph(document.body, doc.body, { morphStyle: "innerHTML" });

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
	// The runtime dispatches tc:popstate before its default reload/replay path;
	// claiming it lets the swap handle plain navigation entries.
	window.addEventListener("tc:popstate", onPopState);
}
