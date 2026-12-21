import { beforeEach, expect, test, vi } from "vitest";

let components: typeof import("../ts/components");

beforeEach(async () => {
	vi.resetModules();
	components = await import("../ts/components");
});

test("bindings update text, show and value signals and dispose listeners", () => {
	document.body.innerHTML = `
		<div data-tc-ref="t">old</div>
		<p data-tc-ref="s" hidden>show</p>
		<input data-tc-ref="v" />
		<button data-tc-ref="b">go</button>
	`;
	const root = document.body;
	const text = components.state("first");
	const show = components.state(false);
	const value = components.state("a");
	let clicks = 0;
	const bind = components.bindings(root);
	bind.text("t", text);
	bind.show("s", show);
	bind.value("v", value);
	bind.on("b", "click", () => clicks++);

	const t = root.querySelector<HTMLElement>('[data-tc-ref="t"]')!;
	const s = root.querySelector<HTMLElement>('[data-tc-ref="s"]')!;
	const v = root.querySelector<HTMLInputElement>('[data-tc-ref="v"]')!;
	const b = root.querySelector<HTMLButtonElement>('[data-tc-ref="b"]')!;
	expect(t.textContent).toBe("first");
	expect(s.hidden).toBe(true);
	expect(v.value).toBe("a");

	text.value = "second";
	show.value = true;
	value.value = "b";
	expect(t.textContent).toBe("second");
	expect(s.hidden).toBe(false);
	expect(v.value).toBe("b");

	v.value = "typed";
	v.dispatchEvent(new Event("input"));
	expect(value.value).toBe("typed");

	b.click();
	expect(clicks).toBe(1);

	bind.dispose();
	text.value = "gone";
	b.click();
	expect(t.textContent).toBe("second");
	expect(clicks).toBe(1);
});
