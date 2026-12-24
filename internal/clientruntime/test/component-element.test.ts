import { expect, test, vi } from "vitest";

import { ComponentElement } from "../ts/component-element";
import { componentCell, componentCellKey } from "../ts/component-cells";
import { heldTopics } from "../ts/topic-demand";
import { refreshComponent } from "../ts/component-morph";
import type { Bindings } from "../ts/components";
import { readProps } from "../ts/props";
import { Idiomorph } from "idiomorph";

test("a row host scopes bindings to the native row and retains the instance during a morph", async () => {
	const dispose = vi.fn();
	const mounted = vi.fn();
	class TestRow extends ComponentElement {
		protected override readonly rootSelector = "tr[data-tc-scope=tc-test-row]";
		protected override setup(root: HTMLElement, bindings: Bindings): () => void {
			mounted(root.id);
			let count = 0;
			let props = readProps<{ label: string }>(this);
			const render = () => {
				bindings.element("out", "output")!.textContent = `${props?.label}: ${count}`;
			};
			bindings.on("row", "click", () => { count++; render(); });
			bindings.onDispose(() => dispose(root.id));
			render();
			return () => {
				props = readProps(this);
				bindings.refresh();
				render();
			};
		}
	}
	customElements.define("tc-test-row", TestRow);
	const row = (id: string, label: string) => `<tr id="${id}" data-tc-ref="row" data-tc-scope="tc-test-row">
		<td><tc-test-row hidden><script type="application/tc-props">{"label":"${label}"}</script></tc-test-row></td>
		<td><output data-tc-ref="out">0</output></td>
	</tr>`;
	const table = (...rows: string[]) => `<table><tbody>${rows.join("")}</tbody></table>`;
	document.body.innerHTML = `<section>${table(row("keep", "first"), row("remove", "other"))}</section>`;
	const region = document.querySelector("section")!;
	const tbody = region.querySelector("tbody")!;
	const kept = tbody.querySelector<HTMLElement>("#keep")!;
	const removed = tbody.querySelector<HTMLElement>("#remove")!;
	const keptHost = kept.querySelector<TestRow>("tc-test-row")!;
	await keptHost.updateComplete;
	await removed.querySelector<TestRow>("tc-test-row")!.updateComplete;
	const text = (el: Element) => el.querySelector("output")?.textContent;
	kept.click();
	expect(text(kept)).toBe("first: 1");
	expect(text(removed)).toBe("other: 0");

	// The after-morph notification fires on the host in the first cell, before the output cell.
	Idiomorph.morph(region, table(row("new", "added"), row("keep", "updated")), {
		morphStyle: "innerHTML", callbacks: { afterNodeMorphed: refreshComponent },
	});
	await keptHost.updateComplete;
	const added = tbody.querySelector<HTMLElement>("#new")!;
	await added.querySelector<TestRow>("tc-test-row")!.updateComplete;
	expect(tbody.lastElementChild).toBe(kept);
	expect(text(kept)).toBe("updated: 1");
	expect(text(added)).toBe("added: 0");
	expect(mounted.mock.calls).toEqual([["keep"], ["remove"], ["new"]]);
	expect(dispose.mock.calls).toEqual([["remove"]]);
	removed.click();
	expect(text(removed)).toBe("other: 0");
	kept.click();
	expect(text(kept)).toBe("updated: 2");
});

test("same-topic redraws retain the script instance; a different topic remounts it", async () => {
	const mount = vi.fn();
	const dispose = vi.fn();
	class TestCell extends ComponentElement {
		protected override bindingKey(): string { return componentCellKey(this); }
		protected override setup(_root: HTMLElement, bindings: Bindings): undefined {
			const signal = componentCell<number>(this, "pulse");
			mount(signal.value);
			bindings.onDispose(() => { signal.dispose(); dispose(); });
			return undefined;
		}
	}
	customElements.define("tc-test-cell", TestCell);
	const row = (topic: string, value: number) => `<tc-test-cell id="kept"><script type="application/tc-cell"
		data-tc-name="pulse" data-tc-topic="${topic}">{"v":${value},"ver":0}</script></tc-test-cell>`;
	document.body.innerHTML = `<section>${row("topic.a", 3)}</section>`;
	const region = document.querySelector("section")!;
	const host = region.querySelector<TestCell>("tc-test-cell")!;
	await host.updateComplete;
	const redraw = async (topic: string, value: number) => {
		Idiomorph.morph(region, row(topic, value), { morphStyle: "innerHTML", callbacks: { afterNodeMorphed: refreshComponent } });
		await host.updateComplete;
	};
	await redraw("topic.a", 4);
	expect(mount.mock.calls).toEqual([[3]]);
	expect(dispose).not.toHaveBeenCalled();
	await redraw("topic.b", 5);
	expect(region.firstElementChild).toBe(host);
	expect(mount.mock.calls).toEqual([[3], [5]]);
	expect(dispose).toHaveBeenCalledTimes(1);
	expect([...heldTopics().keys()]).toEqual(["topic.b"]);
	host.remove();
	await Promise.resolve();
	expect(heldTopics().size).toBe(0);
});
