import { Idiomorph } from "idiomorph";

import { refreshComponent } from "./component-morph";
import { formBody } from "./form-data";
import { getEntry } from "./nav";

const marker = "data-tc-navigate";

function sameTab(el: HTMLElement): boolean {
	const target = el.getAttribute("target") || document.querySelector("base[target]")?.getAttribute("target") || "";
	return target === "" || target.toLowerCase() === "_self";
}

function localURL(raw: string): URL | undefined {
	try {
		const url = new URL(raw, document.baseURI);
		if (url.origin === location.origin && (url.protocol === "http:" || url.protocol === "https:") &&
			!url.username && !url.password) return url;
	} catch { /* leave invalid URLs to the browser */ }
	return undefined;
}

function assetURLs(doc: Document, base: string): string[] {
	return Array.from(doc.querySelectorAll('script[type="module"][src], link[rel="stylesheet"][href]'), el => {
		const attr = el.tagName === "SCRIPT" ? "src" : "href";
		return new URL(el.getAttribute(attr)!, base).href;
	});
}

function compatible(doc: Document, url: URL): boolean {
	// In-place navigation does not become a second loader for another page's assets.
	if (!doc.querySelector('script[type="module"][src]')) return false;
	if (doc.querySelector("base") || document.querySelector("base")) return false;
	const current = assetURLs(document, location.href);
	const incoming = assetURLs(doc, url.href);
	return current.length === incoming.length && current.every((asset, i) => asset === incoming[i]);
}

function entry(target: string): object {
	return { ...history.state as object | null, tcGet: target };
}

/** NavigationUpdate describes a fetched region ready to commit. */
export interface NavigationUpdate {
	url: URL;
	root: Element;
	incoming: Element;
	signal: AbortSignal;
	commit(): "push" | "replace" | "replay" | undefined;
}

/** wireNavigation enhances compiler-declared links and GET forms using their server-rendered URLs. */
export function wireNavigation(apply?: (update: NavigationUpdate) => Promise<void>): void {
	let inflight: AbortController | undefined;

	const go = async (url: URL, id: string, pop = false): Promise<void> => {
		inflight?.abort();
		const request = new AbortController();
		inflight = request;
		try {
			const res = await fetch(url.href, { signal: request.signal });
			const final = new URL(res.url || url.href);
			if (!res.ok || final.origin !== location.origin ||
				res.headers.get("Content-Type")?.split(";", 1)[0].trim().toLowerCase() !== "text/html") {
				throw new Error("expected a same-origin HTML response");
			}
			const html = new DOMParser().parseFromString(await res.text(), "text/html");
			if (request.signal.aborted) return;
			const current = document.getElementById(id);
			const next = html.getElementById(id);
			if (!current || !next || current.localName !== next.localName ||
				current.namespaceURI !== next.namespaceURI || !compatible(html, final)) {
				throw new Error("destination does not share the region and its page assets");
			}
			const commit = (): ReturnType<NavigationUpdate["commit"]> => {
				if (request.signal.aborted) return;
				if (!current.isConnected) throw new Error("navigation target was removed");
				const decision = pop ? "replay" : final.href === location.href ? "replace" : "push";
				if (decision !== "push") history.replaceState(entry(id), "", final.href);
				else {
					history.replaceState(entry(id), "", location.href);
					history.pushState({ tcGet: id }, "", final.href);
				}
				Idiomorph.morph(current, next.innerHTML, {
					morphStyle: "innerHTML",
					callbacks: { afterNodeMorphed: refreshComponent },
				});
				document.title = html.title;
				return decision;
			};
			if (apply) await apply({ url: final, root: current, incoming: next, signal: request.signal, commit });
			else commit();
		} catch {
			if (request.signal.aborted) return;
			if (pop) location.reload();
			else location.assign(url.href);
		} finally {
			if (inflight === request) inflight = undefined;
		}
	};

	document.addEventListener("click", ev => {
		if (ev.defaultPrevented || ev.button !== 0 || ev.altKey || ev.ctrlKey || ev.metaKey || ev.shiftKey) return;
		const link = ev.target instanceof Element ? ev.target.closest<HTMLAnchorElement>(`a[${marker}][href]`) : null;
		if (!link || !sameTab(link) || link.hasAttribute("download") || link.hasAttribute("ping") ||
			link.hasAttribute("referrerpolicy") || link.relList.contains("noreferrer")) return;
		const id = link.getAttribute(marker);
		const url = localURL(link.href);
		if (!id || !document.getElementById(id) || !url || url.href.includes("#")) return;
		ev.preventDefault();
		void go(url, id);
	});

	document.addEventListener("submit", ev => {
		if (ev.defaultPrevented || !(ev.target instanceof HTMLFormElement)) return;
		const form = ev.target;
		const id = form.getAttribute(marker);
		if (!id || !document.getElementById(id) || !sameTab(form) ||
			(form.getAttribute("method") ?? "get").toLowerCase() !== "get") return;
		const submitter = ev.submitter;
		if (["formaction", "formmethod", "formenctype", "formtarget"].some(attr => submitter?.hasAttribute(attr)) ||
			(submitter instanceof HTMLInputElement && submitter.type === "image")) return;
		const url = localURL(form.getAttribute("action") || location.href);
		if (!url || url.hash) return;
		url.search = formBody(new FormData(form, submitter));
		ev.preventDefault();
		void go(url, id);
	});

	window.addEventListener("popstate", ev => {
		const id = getEntry(ev.state);
		if (id) void go(new URL(location.href), id, true);
		else inflight?.abort();
	});
}
