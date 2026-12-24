import { beforeEach, expect, test, vi } from "vitest";

import { settle } from "./support/frame";

let wireNavigation: typeof import("../ts/navigation").wireNavigation;
const script = '<script type="module" src="/assets/browse.js"></script>';

function html(content: string, entry = script): string {
	return `<!doctype html><html><head><title>Results</title></head><body><main id="results">${content}</main>${entry}</body></html>`;
}

function response(body: string): Response {
	return new Response(body, { status: 200, headers: { "Content-Type": "text/html; charset=utf-8" } });
}

function click(id: string, options: MouseEventInit = {}): boolean {
	return document.getElementById(id)!.dispatchEvent(new MouseEvent("click", {
		bubbles: true, cancelable: true, ...options,
	}));
}

beforeEach(async () => {
	vi.useFakeTimers();
	vi.resetModules();
	({ wireNavigation } = await import("../ts/navigation"));
	history.replaceState(null, "", "/browse");
	document.body.innerHTML = `<p id="outside">unchanged</p><main id="results">
		<a id="forms" href="/browse?q=forms" data-tc-navigate="results">Forms</a>
		<a id="lists" href="/browse?q=lists" data-tc-navigate="results">Lists</a>
	</main>${script}`;
});

test("GET navigation patches only its region and Back fetches the original URL", async () => {
	const fetch = vi.fn()
		.mockResolvedValueOnce(response(html("<p>Forms result</p>")))
		.mockResolvedValueOnce(response(html("<p>First result</p>")));
	vi.stubGlobal("fetch", fetch);
	wireNavigation();
	const retained = document.getElementById("outside");
	expect(click("forms")).toBe(false);
	await settle();
	expect(location.search).toBe("?q=forms");
	expect(document.getElementById("results")?.textContent).toBe("Forms result");
	expect(document.getElementById("outside")).toBe(retained);
	expect(fetch.mock.calls[0][0]).toBe("http://page.local/browse?q=forms");
	expect(fetch.mock.calls[0][1].method).toBeUndefined();
	history.back();
	await settle();
	expect(fetch.mock.calls[1][0]).toBe("http://page.local/browse");
	expect(document.getElementById("results")?.textContent).toBe("First result");
});

test("a GET form replaces the action query with native form fields and the submitter", async () => {
	const fetch = vi.fn().mockResolvedValue(response(html("<p>submitted</p>")));
	vi.stubGlobal("fetch", fetch);
	document.getElementById("results")!.innerHTML = `<form action="/browse?old=true" method="get" data-tc-navigate="results">
		<input name="q" value="x y"><input name="tag" value="a"><input name="tag" value="b">
		<input name="skip" value="no" disabled>
		<button name="sort" value="date">Date</button><button name="sort" value="title">Title</button>
	</form>`;
	const form = document.querySelector("form")!;
	wireNavigation();
	expect(form.dispatchEvent(new SubmitEvent("submit", {
		bubbles: true, cancelable: true, submitter: form.querySelector('button[value="title"]'),
	}))).toBe(false);
	await settle();
	expect(fetch.mock.calls[0][0]).toBe("http://page.local/browse?q=x+y&tag=a&tag=b&sort=title");
});

test("modified, external and download links are left to the browser", () => {
	const fetch = vi.fn();
	vi.stubGlobal("fetch", fetch);
	wireNavigation();
	const handled: boolean[] = [];
	document.addEventListener("click", ev => {
		handled.push(ev.defaultPrevented);
		ev.preventDefault();
	});
	click("forms", { ctrlKey: true });
	const link = document.getElementById("forms") as HTMLAnchorElement;
	link.href = "https://example.net/";
	click("forms");
	link.href = "/download";
	link.download = "";
	click("forms");
	expect(handled).toEqual([false, false, false]);
	expect(fetch).not.toHaveBeenCalled();
});

test("a destination with different page assets loads as an ordinary document", async () => {
	const assign = vi.spyOn(location, "assign").mockImplementation(() => {});
	vi.stubGlobal("fetch", vi.fn().mockResolvedValue(response(html("<p>other</p>", script.replace("browse.js", "other.js")))));
	wireNavigation();
	click("forms");
	await settle();
	expect(assign).toHaveBeenCalledWith("http://page.local/browse?q=forms");
	expect(document.getElementById("forms")).not.toBeNull();
});

test("an older response never overwrites a newer navigation", async () => {
	const first = Promise.withResolvers<Response>();
	const fetch = vi.fn()
		.mockReturnValueOnce(first.promise)
		.mockResolvedValueOnce(response(html("<p>Lists result</p>")));
	vi.stubGlobal("fetch", fetch);
	wireNavigation();
	click("forms");
	click("lists");
	await settle();
	expect(fetch.mock.calls[0][1].signal.aborted).toBe(true);
	first.resolve(response(html("<p>Late forms result</p>")));
	await settle();
	expect(document.getElementById("results")?.textContent).toBe("Lists result");
	expect(location.search).toBe("?q=lists");
});
