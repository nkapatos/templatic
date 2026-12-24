import { beforeEach, describe, expect, test, vi } from "vitest";

import { configScript } from "./support/config";
import { stubFetch } from "./support/fetch";
import { frame, settle } from "./support/frame";
import { recordMorphs } from "./support/morph";

let live: typeof import("../ts/live");
let tc: typeof import("../ts/tc");

beforeEach(async () => {
	vi.useFakeTimers();
	vi.spyOn(console, "error").mockImplementation(() => {});
	vi.resetModules();
	live = await import("../ts/live");
	tc = await import("../ts/tc");
});

const FIXTURE = `
<div data-tc-region="ws">
	<p id="preview">old text</p>
	<span data-tc-cell="ws.welcome">hello</span>
	<div data-tc-region="metrics"><span data-tc-cell="ws.count">0</span></div>
</div>
<div data-tc-region="drops">
	<div data-tc-collection="drops.list" data-tc-ver="1">
		<div data-tc-item="n1"><p>N1</p></div>
	</div>
</div>
<div data-tc-cell="ws.count">mirror</div>
`;

const TAIL_FIXTURE = `
<div data-tc-region="brain">
	<div data-tc-collection="brain.conv" data-tc-ver="1" data-tc-dir="tail">
		<div data-tc-item="m1"><p>M1</p></div>
	</div>
</div>
`;

function mount(html: string): void {
	document.body.innerHTML = html;
}

function regionOf(topic: string): Element {
	const r = document.querySelector(`[data-tc-region="${topic}"]`);
	if (!r) throw new Error(`fixture missing region ${topic}`);
	return r;
}

function containerOf(topic: string): Element {
	const s = document.querySelector(`[data-tc-collection="${topic}"]`);
	if (!s) throw new Error(`fixture missing collection ${topic}`);
	return s;
}

const up = (k: string, body = k.toUpperCase()) => ({ op: "u" as const, k, html: `<div data-tc-item="${k}"><p>${body}</p></div>` });

function itemKeys(container: Element): Array<string | null> {
	return [...container.children].map((c) => c.getAttribute("data-tc-item"));
}

function text(selector: string): string | undefined {
	return document.querySelector(selector)?.textContent ?? undefined;
}

describe("cells", () => {
	test("cells write every holder in one batched frame", async () => {
		mount(FIXTURE);
		live.apply({ kind: "cell", topic: "ws.count", v: 42 });
		live.apply({ kind: "cell", topic: "ws.welcome", v: "hi" });
		expect(vi.getTimerCount()).toBe(1);
		await settle();
		expect([...document.querySelectorAll('[data-tc-cell="ws.count"]')].map((c) => c.textContent)).toEqual(["42", "42"]);
		expect(text('[data-tc-cell="ws.welcome"]')).toBe("hi");
	});

	test("cell writes coalesce to the latest within one frame", async () => {
		mount(FIXTURE);
		await frame({ kind: "cell", topic: "ws.count", v: 1 }, { kind: "cell", topic: "ws.count", v: "two" });
		expect(text('[data-tc-cell="ws.count"]')).toBe("two");
	});

	test("cell values render strings, numbers, objects and null", async () => {
		mount(FIXTURE);
		await frame({ kind: "cell", topic: "ws.count", v: 1.5 }, { kind: "cell", topic: "ws.welcome", v: { a: 1 } });
		expect(text('[data-tc-cell="ws.count"]')).toBe("1.5");
		expect(text('[data-tc-cell="ws.welcome"]')).toBe('{"a":1}');
		await frame({ kind: "cell", topic: "ws.welcome", v: null });
		expect(text('[data-tc-cell="ws.welcome"]')).toBe("");
	});
});

describe("swap", () => {
	test("swap morphs region content and keeps the region marker", async () => {
		mount(FIXTURE);
		const region = regionOf("ws");
		await frame({ kind: "swap", topic: "ws", html: `<p data-tc-text="preview">new text</p><p>fresh</p>` });
		expect(document.querySelector('[data-tc-region="ws"]')).toBe(region);
		expect(region.querySelector('[data-tc-text="preview"]')?.textContent).toBe("new text");
	});

	test("reports a failed swap without blocking later swaps", async () => {
		mount(FIXTURE);
		live.onSwapped((root) => {
			if (root === regionOf("ws")) throw new Error("observer failed");
		});
		await frame(
			{ kind: "swap", topic: "ws", html: "<p>applied before failure</p>" },
			{ kind: "swap", topic: "drops", html: "<p>later swap</p>" },
		);
		expect(regionOf("drops").textContent).toBe("later swap");
		expect(tc.tcState()).toMatchObject({
			phases: { live: "failed" },
			lastErrors: { live: "observer failed" },
		});
	});
});

describe("collections", () => {
	test("ops insert at the head and update in place", async () => {
		mount(FIXTURE);
		await frame({ kind: "ops", topic: "drops.list", ver: 4, ops: [up("n3"), up("n4"), up("n1", "N1b")] });
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n4", "n3", "n1"]);
		expect(text('[data-tc-item="n1"]')).toBe("N1b");
		expect(containerOf("drops.list").getAttribute("data-tc-ver")).toBe("4");
	});

	test("a batch delivered twice applies once", async () => {
		mount(FIXTURE);
		await frame({ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n2", "first")] });
		await frame({ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n2", "again")] });
		expect(containerOf("drops.list").querySelectorAll('[data-tc-item="n2"]')).toHaveLength(1);
		expect(text('[data-tc-item="n2"]')).toBe("first");
	});

	test("batches in one frame apply in arrival order, onSwapped once per batch", async () => {
		mount(FIXTURE);
		const swapped = vi.fn();
		live.onSwapped(swapped);
		await frame(
			{ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n5")] },
			{ kind: "ops", topic: "drops.list", ver: 4, ops: [up("n6"), { op: "d", k: "n1" }] },
		);
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n6", "n5"]);
		expect(swapped).toHaveBeenCalledTimes(2);
	});

	test("ops on a missing container are a no-op", async () => {
		mount(FIXTURE);
		const swapped = vi.fn();
		live.onSwapped(swapped);
		await frame({ kind: "ops", topic: "nope.list", ver: 1, ops: [up("x")] });
		expect(swapped).not.toHaveBeenCalled();
	});

	test("a swap then an op on a container inside it apply in that order (#43)", async () => {
		mount(FIXTURE);
		await frame(
			{ kind: "swap", topic: "drops", html: `<div data-tc-collection="drops.list" data-tc-ver="5"><div data-tc-item="n1"><p>N1</p></div></div>` },
			{ kind: "ops", topic: "drops.list", ver: 6, ops: [up("n9")] },
		);
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n9", "n1"]);
		expect(containerOf("drops.list").getAttribute("data-tc-ver")).toBe("6");
	});

	test("an op then a swap of its region: the swap's state wins and the next op finds the gap", async () => {
		mount(FIXTURE);
		const gaps: number[] = [];
		live.onCollectionGap((_, v) => gaps.push(v));
		await frame(
			{ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n2")] },
			{ kind: "swap", topic: "drops", html: `<div data-tc-collection="drops.list" data-tc-ver="1"><div data-tc-item="n1"><p>N1</p></div></div>` },
		);
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n1"]);
		await frame({ kind: "ops", topic: "drops.list", ver: 3, ops: [up("n3")] });
		expect(gaps).toEqual([1]);
	});

	test("a gap asks the server for what the container missed, from the version it holds", async () => {
		document.body.innerHTML = configScript() + FIXTURE;
		tc.markReady();
		const calls = stubFetch({ status: 204 });
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		await frame({ kind: "ops", topic: "drops.list", ver: 9, ops: [up("n9")] });
		await vi.runAllTimersAsync();
		expect(calls).toHaveLength(1);
		expect(calls[0]!.json()).toEqual({ sid: "test-sid", subscribe: { "drops.list": 1 } });
		expect(reload).not.toHaveBeenCalled();
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n1"]);
	});


	test("a failed subscribe reloads the page, which renders the collection afresh", async () => {
		document.body.innerHTML = configScript() + FIXTURE;
		tc.markReady();
		stubFetch({ status: 500 });
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		await frame({ kind: "ops", topic: "drops.list", ver: 9, ops: [up("n9")] });
		await vi.runAllTimersAsync();
		expect(reload).toHaveBeenCalledTimes(1);
	});

	test("a reset makes the container hold exactly its items", async () => {
		mount(FIXTURE);
		await frame({ kind: "reset", topic: "drops.list", ver: 7, html: `<div data-tc-item="n8"><p>N8</p></div><div data-tc-item="n1"><p>N1b</p></div>` });
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n8", "n1"]);
		expect(text('[data-tc-item="n1"]')).toBe("N1b");
		expect(containerOf("drops.list").getAttribute("data-tc-ver")).toBe("7");
	});

	test("onSwapped fires per surface: the container after ops, the region after a morph", async () => {
		mount(FIXTURE);
		const seen: string[] = [];
		live.onSwapped((el) => {
			seen.push(el.outerHTML.slice(0, 48));
		});
		await frame(
			{ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n7")] },
			{ kind: "swap", topic: "metrics", html: `<span data-tc-cell="ws.count">9</span>` },
		);
		expect(seen[0]).toContain("data-tc-collection");
		expect(seen[1]).toContain("data-tc-region");
	});

	test("a tail container takes new items at the bottom; a head one beside it is untouched", async () => {
		mount(FIXTURE + "\n" + TAIL_FIXTURE);
		await frame(
			{ kind: "ops", topic: "brain.conv", ver: 3, ops: [up("m2"), up("m3")] },
			{ kind: "ops", topic: "drops.list", ver: 2, ops: [up("n2")] },
		);
		expect(itemKeys(containerOf("brain.conv"))).toEqual(["m1", "m2", "m3"]);
		expect(itemKeys(containerOf("drops.list"))).toEqual(["n2", "n1"]);
	});
});

describe("control events", () => {
	test("ready marks the session ready and drains onReady listeners", () => {
		mount(FIXTURE);
		const fired: string[] = [];
		tc.onReady(() => fired.push("queued"));
		expect(tc.isReady()).toBe(false);
		live.apply({ kind: "ready" });
		expect(tc.isReady()).toBe(true);
		expect(fired).toEqual(["queued"]);
		const immediate = vi.fn();
		tc.onReady(immediate);
		expect(immediate).toHaveBeenCalledTimes(1);
	});

	test("resync reloads the page immediately", () => {
		mount(FIXTURE);
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		live.apply({ kind: "resync" });
		expect(reload).toHaveBeenCalledTimes(1);
		expect(vi.getTimerCount()).toBe(0);
	});

	test("a refused resync stops without reloading: asking again cannot help", () => {
		mount(FIXTURE);
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
		live.apply({ kind: "resync", reason: "refused" });
		expect(reload).not.toHaveBeenCalled();
		expect(warn).toHaveBeenCalledTimes(1);
		expect(vi.getTimerCount()).toBe(0);
	});

	test("a refused resync reaches onSessionEnd and still does not reload", () => {
		mount(FIXTURE);
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		const seen: string[] = [];
		tc.onSessionEnd((reason) => seen.push(reason));
		live.apply({ kind: "resync", reason: "refused" });
		expect(seen).toEqual(["refused"]);
		expect(reload).not.toHaveBeenCalled();
	});

	test("unknown kinds are frameless; malformed known kinds frame a no-op", async () => {
		const { morphs } = recordMorphs();
		mount(FIXTURE);
		live.apply({ kind: "chat" });
		expect(vi.getTimerCount()).toBe(0);
		live.apply({ kind: "cell" });
		live.apply({ kind: "swap" });
		live.apply({ kind: "ops" });
		live.apply({ kind: "reset", topic: "drops.list" });
		await settle();
		expect(text('[data-tc-cell="ws.count"]')).toBe("0");
		expect(text("#preview")).toBe("old text");
		expect(morphs).toHaveLength(0);
	});
});

describe("subscription pruning", () => {
	test("a morph unsubscribes cell, region and collection topics it removes", async () => {
		document.body.innerHTML = configScript() + FIXTURE;
		const sub = await import("../ts/subscribe");
		expect(sub.heldParam()).toContain("drops.list");
		tc.markReady();
		const calls = stubFetch({ status: 204 });
		await frame(
			{ kind: "swap", topic: "ws", html: `<p>fresh</p>` },
			{ kind: "swap", topic: "drops", html: `<p>no collection</p>` },
		);
		await vi.runAllTimersAsync();
		const posted = calls.map((c) => c.json()).filter((j) => j.unsubscribe);
		expect(posted).toHaveLength(1);
		expect(new Set(posted[0]!.unsubscribe)).toEqual(new Set(["ws.welcome", "metrics", "drops.list"]));
	});

	test("removing a collection item unsubscribes a cell only that item used", async () => {
		document.body.innerHTML =
			configScript() +
			`<div data-tc-collection="items" data-tc-ver="1">` +
			`<div data-tc-item="a"><span data-tc-cell="item.a">A</span></div>` +
			`<div data-tc-item="b"><span data-tc-cell="item.b">B</span></div>` +
			`</div>`;
		const sub = await import("../ts/subscribe");
		sub.heldParam();
		tc.markReady();
		const calls = stubFetch({ status: 204 });
		await frame({
			kind: "ops",
			topic: "items",
			ver: 2,
			ops: [{ op: "d", k: "a" }],
		});
		await vi.runAllTimersAsync();
		expect(calls.map((c) => c.json())).toEqual([{ sid: "test-sid", unsubscribe: ["item.a"] }]);
	});

	test("a topic kept by script cell() is not unsubscribed when its markup goes away", async () => {
		document.body.innerHTML =
			configScript() + `<div data-tc-region="r"><span data-tc-cell="kept.cell">x</span></div>`;
		const sub = await import("../ts/subscribe");
		tc.cell("kept.cell");
		sub.heldParam();
		tc.markReady();
		const calls = stubFetch({ status: 204 });
		await frame({ kind: "swap", topic: "r", html: `<p>gone</p>` });
		await vi.runAllTimersAsync();
		expect(calls).toHaveLength(0);
	});

	test("ready unsubscribes topics removed from markup before the stream was ready", async () => {
		document.body.innerHTML = configScript() + `<div data-tc-region="r"><span data-tc-cell="gone.cell">x</span></div>`;
		const sub = await import("../ts/subscribe");
		sub.heldParam();
		document.querySelector('[data-tc-cell="gone.cell"]')!.remove();
		const calls = stubFetch({ status: 204 });
		live.apply({ kind: "ready" });
		await vi.runAllTimersAsync();
		expect(calls.map((c) => c.json())).toEqual([{ sid: "test-sid", unsubscribe: ["gone.cell"] }]);
	});
});
