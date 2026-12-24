import { beforeEach, expect, test, vi } from "vitest";

import { configScript } from "./support/config";
import { stubFetch } from "./support/fetch";
import { frame } from "./support/frame";

const seed = (topic: string, value: number, version: number) =>
	`<script type="application/tc-cell" data-tc-name="pulse" data-tc-topic="${topic}">{"v":${value},"ver":${version}}</script>`;

beforeEach(() => {
	vi.resetModules();
	vi.useFakeTimers();
	document.body.innerHTML = configScript();
});

test("component demand is shared and removed from both the subscription and reconnect", async () => {
	await import("../ts/live");
	const { componentCell } = await import("../ts/component-cells");
	const { heldParam } = await import("../ts/subscribe");
	const { markReady } = await import("../ts/tc");
	const calls = stubFetch({ status: 204 });
	const host = document.createElement("div");
	host.innerHTML = seed("panel.pulse", 7, 0);
	const a = componentCell<number>(host, "pulse");
	const b = componentCell<number>(host, "pulse");
	expect(a.value).toBe(7);
	expect(heldParam()).toBe("panel.pulse");
	markReady();
	await frame({ kind: "cell", topic: "panel.pulse", v: 8, ver: 1 });
	expect([a.value, b.value]).toEqual([8, 8]);
	a.dispose();
	await frame({ kind: "cell", topic: "panel.pulse", v: 9, ver: 2 });
	expect([a.value, b.value]).toEqual([8, 9]);
	expect(calls).toHaveLength(0);
	b.dispose();
	await vi.runAllTimersAsync();
	expect(calls.map(c => c.json())).toEqual([{ sid: "test-sid", unsubscribe: ["panel.pulse"] }]);
	expect(heldParam()).toBe("");

	host.innerHTML = seed("panel.pulse", 10, 3);
	const again = componentCell<number>(host, "pulse");
	await vi.runAllTimersAsync();
	expect(calls.at(-1)?.json()).toEqual({ sid: "test-sid", subscribe: { "panel.pulse": -1 } });
	expect(again.value).toBe(10);
	await frame({ kind: "cell", topic: "panel.pulse", v: 9, ver: 2 });
	expect(again.value).toBe(10);
	await frame({ kind: "cell", topic: "panel.pulse", v: 11, ver: 4 });
	expect(again.value).toBe(11);
});

test("component release does not revoke markup or deliberate page-level cell demand", async () => {
	await import("../ts/live");
	const { componentCell } = await import("../ts/component-cells");
	const { heldParam } = await import("../ts/subscribe");
	const tc = await import("../ts/tc");
	document.body.insertAdjacentHTML("beforeend", `<output data-tc-cell="panel.markup"></output>`);
	tc.cell("panel.app");
	const host = document.createElement("div");
	host.innerHTML = seed("panel.markup", 0, 0);
	const a = componentCell<number>(host, "pulse");
	host.innerHTML = seed("panel.app", 0, 0);
	const b = componentCell<number>(host, "pulse");
	const calls = stubFetch({ status: 204 });
	heldParam();
	tc.markReady();
	a.dispose();
	b.dispose();
	await vi.runAllTimersAsync();
	expect(calls).toHaveLength(0);
	expect(heldParam()).toBe("panel.markup,panel.app");
});

test("an HTTP unsubscribe cannot overtake the subscribe for a reinserted component", async () => {
	const live = await import("../ts/live");
	const { holdComponentTopic } = await import("../ts/topic-demand");
	const { heldParam } = await import("../ts/subscribe");
	const { markReady } = await import("../ts/tc");
	const first = holdComponentTopic("panel.pulse");
	heldParam();
	markReady();
	const pending = Promise.withResolvers<Response>();
	const sent: unknown[] = [];
	vi.stubGlobal("fetch", (_url: string, init: RequestInit) => {
		sent.push(JSON.parse(init.body as string));
		return sent.length === 1 ? pending.promise : Promise.resolve(new Response(null, { status: 204 }));
	});
	first();
	await vi.runAllTimersAsync();
	const second = holdComponentTopic("panel.pulse");
	expect(heldParam()).toBe("panel.pulse");
	live.apply({ kind: "ready" });
	await vi.runAllTimersAsync();
	expect(sent).toEqual([{ sid: "test-sid", unsubscribe: ["panel.pulse"] }]);
	pending.resolve(new Response(null, { status: 204 }));
	await vi.runAllTimersAsync();
	expect(sent.at(-1)).toEqual({ sid: "test-sid", subscribe: { "panel.pulse": -1 } });
	expect(sent).toHaveLength(2);
	second();
	await vi.runAllTimersAsync();
});
