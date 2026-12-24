import { expect, test, vi } from "vitest";

import { configScript } from "./support/config";
import { settle } from "./support/frame";

test("GET navigation keeps the session and excludes queued swaps for its old view", async () => {
	vi.useFakeTimers();
	vi.resetModules();
	const { apply } = await import("../ts/live");
	const { applyLiveNavigation } = await import("../ts/live-navigation");
	const { markReady } = await import("../ts/tc");
	document.body.innerHTML = `${configScript()}<section id="results"><div data-tc-region="table">old</div></section><aside data-tc-region="aside">old aside</aside>`;
	const root = document.getElementById("results")!;
	const incoming = document.createElement("section");
	incoming.innerHTML = `<div data-tc-region="table">fetched view</div><form><input type="hidden" name="_tc_submit" value="new-page-id"></form>`;
	markReady();

	const ack = Promise.withResolvers<Response>();
	const fetch = vi.fn((_url: string, init?: RequestInit) => {
		const body = JSON.parse(String(init?.body)) as { page?: string };
		return body.page ? ack.promise : Promise.resolve(new Response(null, { status: 204 }));
	});
	vi.stubGlobal("fetch", fetch);
	const nav = new AbortController();
	const commit = applyLiveNavigation({
		url: new URL("/orders?status=paid", location.href), root, incoming, signal: nav.signal,
		commit: () => {
			root.innerHTML = incoming.innerHTML;
			return "push";
		},
	});
	await settle();
	expect(fetch.mock.calls.some(([, init]) => JSON.parse(String(init?.body)).page === "/orders?status=paid")).toBe(true);
	expect(root.textContent).toBe("fetched view");
	nav.abort(); // an already committed view still needs its acknowledged swap boundary
	apply({ kind: "swap", topic: "table", html: "stale table", viewVersion: 4 });
	apply({ kind: "swap", topic: "aside", html: "updated aside", viewVersion: 4 });
	await settle();
	expect(root.textContent).toBe("fetched view");

	ack.resolve(new Response(JSON.stringify({ swapFloor: 4 })));
	await commit;
	await settle();
	expect(root.textContent).toBe("fetched view");
	expect(root.querySelector("input")).toBeNull();
	expect(document.querySelector("aside")?.textContent).toBe("updated aside");

	apply({ kind: "swap", topic: "table", html: "live paid view", viewVersion: 5 });
	await settle();
	expect(root.textContent).toBe("live paid view");
});

test("Back reports the restored GET after the previous commit's delayed report", async () => {
	vi.useFakeTimers();
	vi.resetModules();
	const { wireNavigation } = await import("../ts/navigation");
	const { applyLiveNavigation } = await import("../ts/live-navigation");
	const { markReady } = await import("../ts/tc");
	const assets = '<script type="module" src="/assets/live-browse.js"></script>';
	history.replaceState(null, "", "/live-browse");
	document.body.innerHTML = `${configScript()}${assets}<a id="forms" href="/live-browse?q=forms" data-tc-navigate="results">Forms</a><section id="results">All</section>`;
	markReady();

	const ack = Promise.withResolvers<Response>();
	const reports: Array<{ page: string; selection: string | null }> = [];
	vi.stubGlobal("fetch", vi.fn((url: string, init?: RequestInit) => {
		if (init?.method === "POST") {
			const { page } = JSON.parse(String(init.body)) as { page?: string };
			if (!page) return Promise.resolve(new Response(null, { status: 204 }));
			reports.push({ page, selection: document.querySelector("#results")?.textContent ?? null });
			if (reports.length === 1) return ack.promise;
			return Promise.resolve(new Response(JSON.stringify({ swapFloor: 0 })));
		}
		const selection = new URL(url).search ? "Forms" : "All";
		return Promise.resolve(new Response(`<section id="results">${selection}</section>${assets}`, {
			headers: { "Content-Type": "text/html" },
		}));
	}));
	wireNavigation(applyLiveNavigation);

	document.getElementById("forms")!.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
	await settle();
	expect(location.search).toBe("?q=forms");
	expect(reports).toEqual([{ page: "/live-browse?q=forms", selection: "Forms" }]);

	history.back();
	await settle();
	expect(location.search).toBe("");
	expect(reports).toHaveLength(1);
	ack.resolve(new Response(JSON.stringify({ swapFloor: 0 })));
	await settle();
	expect(reports).toEqual([
		{ page: "/live-browse?q=forms", selection: "Forms" },
		{ page: "/live-browse", selection: "All" },
	]);
	expect(document.querySelector("#results")?.textContent).toBe("All");
});

test("a failed report reloads the current address even after a later navigation cancels its GET", async () => {
	vi.useFakeTimers();
	vi.resetModules();
	const { applyLiveNavigation } = await import("../ts/live-navigation");
	const { markReady } = await import("../ts/tc");
	document.body.innerHTML = `${configScript()}<section id="results"></section>`;
	markReady();
	const reload = vi.spyOn(location, "reload").mockImplementation(() => {});
	const ack = Promise.withResolvers<Response>();
	vi.stubGlobal("fetch", vi.fn().mockReturnValue(ack.promise));
	const root = document.getElementById("results")!;
	const incoming = document.createElement("section");
	const nav = new AbortController();
	const commit = vi.fn(() => "push" as const);
	const first = applyLiveNavigation({ url: new URL("/live-browse?q=forms", location.href), root, incoming, signal: nav.signal, commit });
	await settle();
	expect(commit).toHaveBeenCalledOnce();
	nav.abort();
	const second = applyLiveNavigation({ url: new URL("/live-browse", location.href), root, incoming, signal: new AbortController().signal, commit });
	ack.resolve(new Response(null, { status: 409 }));
	await Promise.all([first, second]);
	expect(reload).toHaveBeenCalledOnce();
	expect(commit).toHaveBeenCalledOnce();
});
