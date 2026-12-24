import { beforeEach, describe, expect, test, vi } from "vitest";

import { configScript } from "./support/config";
import { stubFetch } from "./support/fetch";
import { settle } from "./support/frame";

let commands: typeof import("../ts/commands");
let forms: typeof import("../ts/forms");
let live: typeof import("../ts/live");
let tc: typeof import("../ts/tc");

beforeEach(async () => {
	vi.useFakeTimers();
	vi.resetModules();
	commands = await import("../ts/commands");
	forms = await import("../ts/forms");
	live = await import("../ts/live");
	tc = await import("../ts/tc");
	document.body.innerHTML = configScript();
});

function form(inner: string, attrs = ""): HTMLFormElement {
	const el = document.createElement("form");
	el.innerHTML = inner;
	if (attrs) for (const a of attrs.split(" ")) el.setAttribute(a, "");
	document.body.append(el);
	return el;
}

function control(f: HTMLFormElement, selector: string): HTMLElement {
	const el = f.querySelector<HTMLElement>(selector);
	if (!el) throw new Error(`fixture missing ${selector}`);
	return el;
}

function submitSpy(f: HTMLFormElement): ReturnType<typeof vi.spyOn> {
	return vi.spyOn(f, "requestSubmit").mockImplementation(() => {});
}

function actionForm(inner: string): HTMLFormElement {
	const f = form(inner);
	f.setAttribute("action", "/save");
	return f;
}

describe("form body", () => {
	test("form body is the urlencoded body a native submit sends", () => {
		expect(forms.formBody([["day", "2026-11-22"]])).toBe("day=2026-11-22");
		expect(forms.formBody([["tag", "a"], ["n", "1"], ["tag", "b"]])).toBe("tag=a&n=1&tag=b");
		expect(forms.formBody([["q", "a b&c=d"]])).toBe("q=a+b%26c%3Dd");
		expect(forms.formBody([["note", "one\ntwo\rthree\r\nfour"]])).toBe("note=one%0D%0Atwo%0D%0Athree%0D%0Afour");
		expect(forms.formBody([["__proto__", "p"], ["constructor", "c"]])).toBe("__proto__=p&constructor=c");
	});

	test("form body carries a file field as its name (uploads ride the multipart path)", () => {
		expect(forms.formBody([["f", new File(["content"], "a.csv")], ["f", new File([""], "b.csv")]])).toBe("f=a.csv&f=b.csv");
	});
});

test("a multipart POST sends files, repeated fields and only the clicked submitter", async () => {
	tc.markReady();
	const calls = stubFetch({ status: 204 });
	const f = actionForm(`<input type="file" name="attachment"><input name="tag" value="a"><input name="tag" value="b">
		<button name="intent" value="draft">Draft</button><button name="intent" value="publish">Publish</button>`);
	f.setAttribute("method", "post");
	f.setAttribute("enctype", "multipart/form-data");
	f.setAttribute("data-tc-form", "note.save");
	const files = new DataTransfer();
	files.items.add(new File(["text"], "note.txt"));
	(control(f, 'input[type="file"]') as HTMLInputElement).files = files.files;
	const submitter = control(f, 'button[value="publish"]');
	forms.wireForms();
	const submit = () => f.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true, submitter }));
	expect(submit()).toBe(false);
	expect(submit()).toBe(false);
	await settle();
	expect(calls).toHaveLength(1);
	expect(calls[0].url).toBe("/save");
	const body = calls[0].init.body;
	expect(body).toBeInstanceOf(FormData);
	if (!(body instanceof FormData)) throw new Error("expected multipart FormData");
	expect(body.getAll("tag")).toEqual(["a", "b"]);
	expect(body.getAll("intent")).toEqual(["publish"]);
	expect(body.get("attachment")).toMatchObject({ name: "note.txt", size: 4 });
});

test("a submitter with a native override is not intercepted", async () => {
	tc.markReady();
	const calls = stubFetch({ status: 204 });
	const f = actionForm(`<button formaction="/draft" formtarget="_blank">Draft</button>`);
	f.setAttribute("method", "post");
	f.setAttribute("data-tc-form", "note.save");
	forms.wireForms();
	const ev = new SubmitEvent("submit", { bubbles: true, cancelable: true, submitter: control(f, "button") });
	expect(f.dispatchEvent(ev)).toBe(true);
	await settle();
	expect(calls).toHaveLength(0);
});

test("a form without an action posts to the command endpoint with its action", async () => {
	tc.markReady();
	const calls = stubFetch({ status: 204 });
	const f = form(`<input name="title" value="x">`);
	f.setAttribute("method", "POST");
	f.setAttribute("data-tc-form", "note.add");
	forms.wireForms();
	f.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
	await settle();
	expect(calls).toHaveLength(1);
	expect(calls[0].url).toBe("/live/commands");
	expect(calls[0].init.headers?.["X-TC-Action"]).toBe("note.add");
	expect(calls[0].init.headers?.["X-TC-Form"]).toBe("1");
	expect(String(calls[0].init.body)).toContain("title=x");
});

test("an actionless form queues a submit until the session is ready", async () => {
	const calls = stubFetch({ status: 204 });
	const f = form(`<input name="title" value="x">`);
	f.setAttribute("method", "POST");
	f.setAttribute("data-tc-form", "note.add");
	forms.wireForms();
	const ev = new Event("submit", { bubbles: true, cancelable: true });
	f.dispatchEvent(ev);
	expect(ev.defaultPrevented).toBe(true);
	expect(calls).toHaveLength(0);
	tc.markReady();
	await settle();
	expect(calls).toHaveLength(1);
	expect(String(calls[0].init.body)).toContain("title=x");
});

test("an actionless form shows a 5xx without a native submit", async () => {
	tc.markReady();
	stubFetch({ status: 500 });
	const f = form(`<input name="title" value="x"><span data-tc-form-error></span>`);
	f.setAttribute("method", "POST");
	f.setAttribute("data-tc-form", "note.add");
	const submit = submitSpy(f);
	forms.wireForms();
	f.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
	await settle();
	expect(submit).not.toHaveBeenCalled();
	expect(control(f, "[data-tc-form-error]").textContent).toBe("could not reach the server");
	expect(control(f, '[name="title"]').getAttribute("value")).toBe("x");
});

test("a same-document URL from a form never creates a POST replay entry", async () => {
	tc.markReady();
	const calls = stubFetch({ status: 200, body: { url: "/note/42" } });
	const historyWire = await import("../ts/history");
	const reload = vi.spyOn(location, "reload").mockImplementation(() => {});
	historyWire.wire();
	const f = actionForm(`<input name="title" value="note">`);
	f.setAttribute("method", "post");
	f.setAttribute("data-tc-form", "note.add");
	const success = vi.fn();
	f.addEventListener("tc-form-success", success);
	forms.wireForms();
	f.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
	await settle();
	expect(success).toHaveBeenCalledTimes(1);
	expect(history.state).toEqual({ tcReload: true });
	history.back();
	await settle();
	expect(reload).toHaveBeenCalledTimes(1);
	expect(calls).toHaveLength(1);
});

describe("redirect header", () => {
	test("a form post answered with X-TC-Redirect resolves with the target", async () => {
		tc.markReady();
		stubFetch({ status: 200, headers: { "X-TC-Redirect": "/room/1" } });
		const posted = commands.postForm("a", "/room", "day=1");
		await settle();
		expect(await posted).toEqual({ redirect: "/room/1" });
	});

	test("a form redirect loads a document instead of adding a POST replay entry", async () => {
		tc.markReady();
		stubFetch({ status: 200, body: { redirect: "/note/42" } });
		const assign = vi.spyOn(location, "assign").mockImplementation(() => {});
		const push = vi.spyOn(history, "pushState");
		const f = actionForm(`<input name="title" value="note">`);
		f.setAttribute("method", "post");
		f.setAttribute("data-tc-form", "note.add");
		forms.wireForms();
		f.dispatchEvent(new SubmitEvent("submit", { bubbles: true, cancelable: true }));
		await settle();
		expect(assign).toHaveBeenCalledWith(new URL("/note/42", location.href).href);
		expect(push).not.toHaveBeenCalled();
	});

	test("a bare redirect does not follow an opaque target", async () => {
		tc.markReady();
		stubFetch({ status: 303, type: "opaqueredirect" });
		const posted = commands.postForm("a", "/room", "day=1").then(() => null, (e: unknown) => e);
		await settle();
		expect(await posted).toMatchObject({ status: 0 });
	});
});

describe("failure handling", () => {
	test("native field and form errors use the authored ARIA relationships", () => {
		const f = form(`
			<input name="amount" value="0" aria-describedby="hint" aria-errormessage="amount-error">
			<p id="amount-error" aria-live="polite"></p>
			<p id="form-error" aria-live="polite"></p>`);
		f.setAttribute("aria-errormessage", "form-error");
		const input = control(f, "input") as HTMLInputElement;
		const slot = control(f, "#amount-error");
		const summary = control(f, "#form-error");
		const err = new commands.CommandError("add", 400, { fields: { amount: "out of range" }, formError: "not added" });
		expect(forms.formFailure(f, err)).toBe("marked");
		expect(input.value).toBe("0");
		expect(input.getAttribute("aria-invalid")).toBe("true");
		expect(f.getAttribute("aria-invalid")).toBe("true");
		expect(slot.textContent).toBe("out of range");
		expect(summary.textContent).toBe("not added");
		forms.formSuccess(f);
		expect(input.hasAttribute("aria-invalid")).toBe(false);
		expect(f.hasAttribute("aria-invalid")).toBe(false);
		expect(input.getAttribute("aria-describedby")).toBe("hint");
		expect(input.getAttribute("aria-errormessage")).toBe("amount-error");
		expect(slot.textContent).toBe("");
		expect(summary.textContent).toBe("");
	});
	test("form 400 marks every field, fills the slots and links them, without navigating", () => {
		const f = form(`
			<input name="title" aria-describedby="hint"><span data-tc-field-error="title"></span>
			<input name="n"><input name="body"><span data-tc-form-error></span>`);
		const submit = submitSpy(f);
		const title = control(f, '[name="title"]');
		const scroll = vi.fn();
		title.scrollIntoView = scroll;
		const n = control(f, '[name="n"]');
		const slot = control(f, '[data-tc-field-error="title"]');
		const err = new commands.CommandError("note.capture", 400, { fields: { title: "a title is required", n: "must be a whole number" }, formError: "" });
		expect(forms.formFailure(f, err)).toBe("marked");
		expect([title.getAttribute("aria-invalid"), n.getAttribute("aria-invalid")]).toEqual(["true", "true"]);
		expect(slot.textContent).toBe("a title is required");
		expect(slot.id).not.toBe("");
		expect(title.getAttribute("aria-describedby")).toBe(`hint ${slot.id}`);
		expect(n.hasAttribute("aria-describedby")).toBe(false);
		expect(control(f, "[data-tc-form-error]").textContent).toBe("");
		expect(f.getAttribute("data-tc-error")).toBe("a title is required");
		expect(submit).not.toHaveBeenCalled();
		expect(document.activeElement).toBe(title);
		expect(scroll).toHaveBeenCalledWith({ block: "nearest" });
		forms.clearFormErrors(f);
		expect(title.hasAttribute("aria-invalid") || n.hasAttribute("aria-invalid") || f.hasAttribute("data-tc-error")).toBe(false);
		expect(title.getAttribute("aria-describedby")).toBe("hint");
		expect(slot.textContent).toBe("");
	});

	test("form 400 with an error naming no field fills the form slot", () => {
		const f = form(`<span data-tc-form-error>rendered by the server</span>`);
		forms.formFailure(f, new commands.CommandError("x", 400, { formError: "nothing to add" }));
		const slot = control(f, "[data-tc-form-error]");
		expect(slot.textContent).toBe("nothing to add");
		expect(slot.getAttribute("tabindex")).toBe("-1");
		expect(document.activeElement).toBe(slot);
		forms.clearFormErrors(f);
		expect(slot.textContent).toBe("");
	});

	test("a 4xx the runtime cannot read falls back to the native POST when the form has an action", () => {
		const f = actionForm("");
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 401))).toBe("fallback");
		expect(submit).toHaveBeenCalledTimes(1);
	});

	test("form 5xx falls back to the native POST exactly once when the form has an action", () => {
		const f = actionForm("");
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 500))).toBe("fallback");
		expect(forms.formFailure(f, new commands.CommandError("x", 503))).toBe("ignored");
		expect(submit).toHaveBeenCalledTimes(1);
	});

	test("the fallback resubmits with the clicked button, so its name and value are posted", () => {
		const f = actionForm(`<button name="intent" value="archive">archive</button>`);
		const submit = submitSpy(f);
		const button = control(f, "button");
		expect(forms.formFailure(f, new commands.CommandError("x", 500), button)).toBe("fallback");
		expect(submit).toHaveBeenCalledWith(button);
	});

	test("form network error falls back the same way when the form has an action", () => {
		const f = actionForm("");
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 0))).toBe("fallback");
		expect(submit).toHaveBeenCalledTimes(1);
	});

	test("form 409 (session gone) falls back to the native submit once when the form has an action", () => {
		const f = actionForm("");
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 409))).toBe("fallback");
		expect(forms.formFailure(f, new commands.CommandError("x", 409))).toBe("ignored");
		expect(submit).toHaveBeenCalledTimes(1);
	});

	test("an actionless form marks 5xx, network and 409 failures inline without a native submit", () => {
		for (const err of [new commands.CommandError("x", 500), new commands.CommandError("x", 0), new commands.CommandError("x", 409)]) {
			const f = form(`<span data-tc-form-error></span>`);
			const submit = submitSpy(f);
			expect(forms.formFailure(f, err)).toBe("marked");
			expect(submit).not.toHaveBeenCalled();
			expect(control(f, "[data-tc-form-error]").textContent).toBe("could not reach the server");
			f.remove();
		}
	});

	test("an actionless form shows a parsed 4xx message without a native submit", () => {
		const f = form(`<span data-tc-form-error></span>`);
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 403, { formError: "not yours" }))).toBe("marked");
		expect(submit).not.toHaveBeenCalled();
		expect(control(f, "[data-tc-form-error]").textContent).toBe("not yours");
	});

	test("an actionless form without an error slot keeps its values and reports the failure", () => {
		const f = form(`<input name="title" value="x">`);
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 500))).toBe("ignored");
		expect(submit).not.toHaveBeenCalled();
		expect(f.getAttribute("data-tc-error")).toBe("could not reach the server");
		expect(control(f, "input").getAttribute("value")).toBe("x");
	});

	test("a 400 without an error slot keeps its values and reports the failure", () => {
		const f = form(`<input name="title" value="x">`);
		const submit = submitSpy(f);
		expect(forms.formFailure(f, new commands.CommandError("x", 400))).toBe("ignored");
		expect(submit).not.toHaveBeenCalled();
		expect(control(f, "input").getAttribute("value")).toBe("x");
	});
});

test("command error events carry the parsed refusal on both transports", async () => {
	tc.markReady();
	stubFetch({ status: 400, body: { error: { message: "bad form", fields: { title: "required" } } } });
	const events: Array<Record<string, unknown>> = [];
	tc.on("command", (e) => {
		if (e.phase === "error") events.push(e as unknown as Record<string, unknown>);
	});
	await commands.send("note.add").catch(() => {});
	await commands.postForm("note.add", "/live/commands", "title=").catch(() => {});
	expect(events).toHaveLength(2);
	for (const e of events) {
		expect(e).toMatchObject({
			action: "note.add",
			phase: "error",
			status: 400,
			formError: "bad form",
			fields: { title: "required" },
		});
	}
});

test("command errors carry status, fields and message", () => {
	const e = new commands.CommandError("a", 400, { fields: { f: "bad" } });
	expect(e).toBeInstanceOf(Error);
	expect([e.status, e.fields.f, e.formError, e.message]).toEqual([400, "bad", "", "bad"]);
	expect(new commands.CommandError("a", 400, { fields: { f: "bad" }, formError: "whole" }).message).toBe("whole");
	expect(new commands.CommandError("a", 500).message).toBe("live: command a failed (500)");
});

describe("send", () => {
	test("send answered 409 rejects: it reloads, or does not when the caller owns recovery", async () => {
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		tc.markReady();
		stubFetch({ status: 409 });
		const first = await commands.send("x.do").then(() => null, (e: unknown) => e);
		expect((first as InstanceType<typeof commands.CommandError>).status).toBe(409);
		expect(reload).toHaveBeenCalledTimes(1);
		const second = await commands.send("x.do", undefined, { noReload: true }).then(() => null, (e: unknown) => e);
		expect((second as InstanceType<typeof commands.CommandError>).status).toBe(409);
		expect(reload).toHaveBeenCalledTimes(1);
	});

	test("a send queued before ready rejects when a resync abandons it, and never fires", async () => {
		const reload = vi.spyOn(window.location, "reload").mockImplementation(() => {});
		const calls = stubFetch({ status: 204 });
		const queued = commands.send("x.do").then(() => null, (e: unknown) => e);
		live.apply({ kind: "resync" });
		const err = await queued;
		expect((err as InstanceType<typeof commands.CommandError>).status).toBe(0);
		expect(reload).toHaveBeenCalledTimes(1);
		tc.markReady();
		expect(calls).toHaveLength(0);
	});
});


describe("success policy", () => {
	test("ClearOnSuccess clears named fields, leaves the rest, and FocusOnSuccess focuses the named field", () => {
		const f = form(`
			<textarea name="body">hello</textarea>
			<input name="title" value="t">
			<select name="team"><option value="a">A</option><option value="b" selected>B</option></select>
			<input name="subscribe" type="checkbox" checked>
			<input name="other" value="keep">`);
		f.setAttribute("data-tc-clear-on-success", '["body","title","subscribe"]');
		f.setAttribute("data-tc-focus-on-success", "body");
		const body = control(f, '[name="body"]') as HTMLTextAreaElement;
		const title = control(f, '[name="title"]') as HTMLInputElement;
		const team = control(f, '[name="team"]') as HTMLSelectElement;
		const subscribe = control(f, '[name="subscribe"]') as HTMLInputElement;
		const other = control(f, '[name="other"]') as HTMLInputElement;
		forms.formSuccess(f);
		expect([body.value, title.value, subscribe.checked, other.value, team.value]).toEqual(["", "", false, "keep", "b"]);
		expect(document.activeElement).toBe(body);
	});

	test("ResetOnSuccess restores defaults, clears error marks, then focuses the requested field", () => {
		const f = form(`
			<input name="title" value="default">
			<input name="done" type="checkbox" checked>
			<span data-tc-field-error="title">required</span>`);
		f.setAttribute("data-tc-reset-on-success", "");
		f.setAttribute("data-tc-focus-on-success", "title");
		const title = control(f, '[name="title"]') as HTMLInputElement;
		const done = control(f, '[name="done"]') as HTMLInputElement;
		title.value = "typed";
		done.checked = false;
		f.setAttribute("data-tc-error", "old");
		forms.formSuccess(f);
		expect([title.value, done.checked]).toEqual(["default", true]);
		expect(control(f, '[data-tc-field-error="title"]').textContent).toBe("");
		expect(f.hasAttribute("data-tc-error")).toBe(false);
		expect(document.activeElement).toBe(title);
	});

	test("a successful submit applies the form's success policy", async () => {
		tc.markReady();
		stubFetch({ status: 204 });
		const f = form(`<input name="title"><span data-tc-form-error>old</span>`);
		f.setAttribute("method", "POST");
		f.setAttribute("data-tc-form", "note.add");
		f.setAttribute("data-tc-clear-on-success", '["title"]');
		f.setAttribute("data-tc-focus-on-success", "title");
		const title = control(f, '[name="title"]') as HTMLInputElement;
		title.value = "typed";
		forms.wireForms();
		f.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
		await settle();
		expect(title.value).toBe("");
		expect(control(f, "[data-tc-form-error]").textContent).toBe("");
		expect(f.hasAttribute("data-tc-error")).toBe(false);
		expect(document.activeElement).toBe(title);
	});

	test("a failed submit keeps its values even with ClearOnSuccess", async () => {
		tc.markReady();
		stubFetch({ status: 400, body: { error: { message: "bad", fields: { title: "required" } } } });
		const f = form(`<input name="title"><span data-tc-field-error="title"></span>`);
		f.setAttribute("method", "POST");
		f.setAttribute("data-tc-form", "note.add");
		f.setAttribute("data-tc-clear-on-success", '["title"]');
		const title = control(f, '[name="title"]') as HTMLInputElement;
		title.value = "typed";
		forms.wireForms();
		f.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
		await settle();
		expect(title.value).toBe("typed");
	});
});
