import { swapTargetMissing } from "./swap-target";
import { CommandError, followRedirect, postForm, recordNav, submitKey } from "./commands";
import { pushEntry, reloadEntry } from "./nav";
import { isReady, readConfig, recordListenerError } from "./tc";

import { formBody, submitField } from "./form-data";

export { formBody } from "./form-data";

interface FailElement {
	id: string;
	textContent: string | null;
	getAttribute(name: string): string | null;
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
	focus?(options?: FocusOptions): void;
	scrollIntoView?(options?: ScrollIntoViewOptions): void;
}

/** FailForm is the form surface failure handling touches. */
export interface FailForm {
	getAttribute(name: string): string | null;
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
	hasAttribute(name: string): boolean;
	querySelectorAll(selector: string): ArrayLike<FailElement>;
	requestSubmit(submitter?: HTMLElement | null): void;
	reset(): void;
}

const FALLBACK = "data-tc-fallback";
const SUBMIT = "_tc_submit";
const RESET_ON_SUCCESS = "data-tc-reset-on-success";
const CLEAR_ON_SUCCESS = "data-tc-clear-on-success";
const FOCUS_ON_SUCCESS = "data-tc-focus-on-success";
// records the slot id we added to aria-describedby so clearing removes only it
const DESCRIBED = "data-tc-described";
let slotSeq = 0;

function attrValue(name: string): string {
	return name.replace(/["\\]/g, "\\$&");
}

function each(list: ArrayLike<FailElement>, fn: (el: FailElement) => void): void {
	for (let i = 0; i < list.length; i++) fn(list[i]);
}

function namedError(form: FailForm, owner: Pick<FailElement, "getAttribute">): FailElement | undefined {
	for (const id of (owner.getAttribute("aria-errormessage") ?? "").split(/\s+/).filter(Boolean)) {
		const slot = form.querySelectorAll(`[id="${attrValue(id)}"]`)[0];
		if (slot) return slot;
	}
	return undefined;
}

function formErrorSlots(form: FailForm): FailElement[] {
	const slots = Array.from(form.querySelectorAll("[data-tc-form-error]"));
	const native = namedError(form, form);
	if (native && !slots.includes(native)) slots.push(native);
	return slots;
}

function showFormError(form: FailForm, slots: FailElement[], message: string): void {
	for (const slot of slots) slot.textContent = message;
	if (message && namedError(form, form)) form.setAttribute("aria-invalid", "true");
}

function focusError(form: FailForm): void {
	const field = form.querySelectorAll('[aria-invalid="true"]')[0];
	if (field) {
		field.focus?.();
		field.scrollIntoView?.({ block: "nearest" });
		return;
	}
	const slot = formErrorSlots(form)[0];
	if (!slot || (slot.textContent ?? "").trim() === "") return;
	if (slot.getAttribute("tabindex") === null) slot.setAttribute("tabindex", "-1");
	slot.focus?.();
	slot.scrollIntoView?.({ block: "nearest" });
}

/** clearFormErrors clears the marks and slot messages of a previous failed submit. */
export function clearFormErrors(form: FailForm): void {
	form.removeAttribute("data-tc-error");
	if (namedError(form, form)) form.removeAttribute("aria-invalid");
	each(form.querySelectorAll('[aria-invalid="true"]'), (el) => {
		const slot = namedError(form, el);
		if (slot) slot.textContent = "";
		el.removeAttribute("aria-invalid");
	});
	each(form.querySelectorAll(`[${DESCRIBED}]`), (el) => {
		const id = el.getAttribute(DESCRIBED) ?? "";
		const rest = (el.getAttribute("aria-describedby") ?? "").split(/\s+/).filter((t) => t && t !== id);
		if (rest.length) el.setAttribute("aria-describedby", rest.join(" "));
		else el.removeAttribute("aria-describedby");
		el.removeAttribute(DESCRIBED);
	});
	each(form.querySelectorAll("[data-tc-field-error]"), (el) => { el.textContent = ""; });
	showFormError(form, formErrorSlots(form), "");
}

function clearNames(form: FailForm): string[] {
	const raw = form.getAttribute(CLEAR_ON_SUCCESS);
	if (raw === null || raw === "") return [];
	try {
		const parsed: unknown = JSON.parse(raw);
		if (!Array.isArray(parsed)) return [];
		return parsed.filter((name): name is string => typeof name === "string" && name !== "");
	} catch (err) {
		recordListenerError("form clear-on-success", err);
		return [];
	}
}

function clearField(el: FailElement): void {
	const control = el as unknown;
	if (!(control instanceof HTMLInputElement || control instanceof HTMLTextAreaElement || control instanceof HTMLSelectElement)) return;
	if (control instanceof HTMLInputElement) {
		if (control.type === "checkbox" || control.type === "radio") control.checked = false;
		else control.value = "";
	} else if (control instanceof HTMLTextAreaElement) {
		control.value = "";
	} else if (control.multiple) {
		for (const option of control.options) option.selected = false;
	} else {
		control.selectedIndex = -1;
	}
	control.dispatchEvent(new Event("input", { bubbles: true }));
	control.dispatchEvent(new Event("change", { bubbles: true }));
}

/** formSuccess clears errors and applies the form's success policy: reset, clear named fields, then focus a named field. */
export function formSuccess(form: FailForm): void {
	clearFormErrors(form);
	if (form.hasAttribute(RESET_ON_SUCCESS)) form.reset();
	for (const name of clearNames(form)) {
		each(form.querySelectorAll(`[name="${attrValue(name)}"]`), clearField);
	}
	const focusName = form.getAttribute(FOCUS_ON_SUCCESS);
	if (focusName) form.querySelectorAll(`[name="${attrValue(focusName)}"]`)[0]?.focus?.();
}

/** formFailure marks a 400, or a 4xx carrying a form error, on the form; falls back to a native submit only when the form has an action URL; and returns what it did. */
export function formFailure(form: FailForm, err: unknown, submitter: HTMLElement | null = null): "marked" | "fallback" | "ignored" {
	if (err instanceof CommandError && err.status === 400) {
		clearFormErrors(form);
		form.setAttribute("data-tc-error", err.message);
		const slots = formErrorSlots(form);
		const marked = slots.length > 0 || Object.keys(err.fields).length > 0;
		for (const [name, message] of Object.entries(err.fields)) {
			const slot = form.querySelectorAll(`[data-tc-field-error="${attrValue(name)}"]`)[0];
			if (slot) {
				slot.textContent = message;
				if (!slot.id) slot.id = `tc-field-error-${++slotSeq}`;
			}
			each(form.querySelectorAll(`[name="${attrValue(name)}"]`), (el) => {
				el.setAttribute("aria-invalid", "true");
				const native = namedError(form, el);
				if (native) {
					native.textContent = message;
					return;
				}
				if (!slot) return;
				const tokens = (el.getAttribute("aria-describedby") ?? "").split(/\s+/).filter(Boolean);
				if (!tokens.includes(slot.id)) {
					tokens.push(slot.id);
					el.setAttribute("aria-describedby", tokens.join(" "));
					el.setAttribute(DESCRIBED, slot.id);
				}
			});
		}
		showFormError(form, slots, err.formError);
		if (marked) focusError(form);
		return marked ? "marked" : "ignored";
	}
	const formSlots = formErrorSlots(form);
	if (err instanceof CommandError && err.status > 400 && err.status < 500 && err.status !== 409 && err.formError && formSlots.length > 0) {
		clearFormErrors(form);
		form.setAttribute("data-tc-error", err.formError);
		showFormError(form, formSlots, err.formError);
		focusError(form);
		return "marked";
	}
	const status = err instanceof CommandError ? err.status : 0;
	if (!form.hasAttribute("action")) {
		if (status === 0 || status >= 400) {
			const message = err instanceof CommandError && err.formError ? err.formError : "could not reach the server";
			clearFormErrors(form);
			form.setAttribute("data-tc-error", message);
			showFormError(form, formSlots, message);
			if (formSlots.length > 0) {
				focusError(form);
				return "marked";
			}
			return "ignored";
		}
		return "ignored";
	}
	// A 4xx the runtime cannot read, a 409 (the session is gone) and a server error
	// go out natively only when the form has an action URL to post to.
	if ((status === 0 || status >= 400) && !form.hasAttribute(FALLBACK)) {
		form.setAttribute(FALLBACK, "");
		form.requestSubmit(submitter);
		return "fallback";
	}
	return "ignored";
}

function pushWithoutReplay(url: string, replace?: boolean): void {
	try {
		const target = new URL(url, location.href);
		if (target.origin !== location.origin) {
			recordNav("ignored", url);
			console.warn(`tc: refusing cross-origin push ${url}`);
			return;
		}
		if (replace || target.href === location.href) {
			history.replaceState(reloadEntry, "", target.href);
			recordNav("replace", target.href);
		} else {
			pushEntry(reloadEntry, target.href);
			recordNav("push", target.href);
		}
	} catch (err) {
		recordNav("ignored", url);
		console.warn(`tc: pushState failed for ${url}`, err);
	}
}

// forms with a command in flight; a repeat submit is swallowed until it settles
const inflight = new WeakSet<object>();

function submissionField(form: HTMLFormElement): HTMLInputElement {
	const existing = form.querySelector<HTMLInputElement>(submitField);
	if (existing) return existing;
	const field = document.createElement("input");
	field.type = "hidden";
	field.name = SUBMIT;
	form.prepend(field);
	return field;
}

/** wireForms posts data-tc-form forms to their action URL, or to the command endpoint when it is absent, or leaves the post native. */
export function wireForms(): void {
	document.addEventListener("submit", (ev) => {
		if (ev.defaultPrevented) return;
		const form = ev.target instanceof HTMLFormElement ? ev.target : null;
		if (!form?.dataset.tcForm) return;
		// formFailure's resubmit: the browser posts it natively
		if (form.hasAttribute(FALLBACK)) return;
		const actionless = !form.hasAttribute("action");
		const submitter = ev.submitter;
		if (!actionless && (form.method !== "post" || (form.target && form.target !== "_self")
			|| form.enctype === "text/plain" || ["formaction", "formmethod", "formenctype", "formtarget"].some((attr) => submitter?.hasAttribute(attr)))) return;
		// the page has no region for the form's swap: a form with an action posts natively;
		// an actionless form has no fallback
		if (swapTargetMissing(form, document)) {
			if (actionless) {
				ev.preventDefault();
				console.warn(`tc: form ${form.dataset.tcForm} swaps a region absent here`);
			}
			return;
		}

		// before the session is ready, an actionless form waits in postForm's queue;
		// a form with an action falls back to its native post
		if (!actionless && !isReady()) return;
		ev.preventDefault();
		if (inflight.has(form)) return;
		inflight.add(form);
		const action = form.dataset.tcForm;
		// a form rendered without an id (it came in a swap) gets a key in its field, so a native fallback carries it too
		const submission = submissionField(form);
		if (!submission.value) submission.value = submitKey();
		const id = submission.value;
		const data = new FormData(form, submitter);
		// a morph may have replaced the button, and requestSubmit refuses one outside the form
		const fallbackSubmitter = (): HTMLElement | null =>
			submitter && submitter.isConnected && (submitter as HTMLButtonElement).form === form ? submitter : null;
		const actionURL = form.getAttribute("action") ?? "";
		const target = actionURL || readConfig().commands;
		const multipart = form.enctype === "multipart/form-data";
		const urlencoded = (): string => formBody([...data.entries()]);
		const sent = postForm(action, target, multipart ? data : urlencoded(), {
			onSubmit: (id) => {
				const field = form.querySelector<HTMLInputElement>(submitField);
				if (field) field.value = id;
			},
		}).then((envelope) => {
			formSuccess(form);
			form.dispatchEvent(new CustomEvent("tc-form-success"));
			if (typeof envelope.redirect === "string") {
				followRedirect(envelope.redirect);
				return;
			}
			if (typeof envelope.url !== "string") return;
			// History restores the address, never the mutation that led there.
			pushWithoutReplay(envelope.url, envelope.replace);
		});
		void sent
			.catch((err) => {
				// Don't retry a mutation using another form that replaced this one during the POST.
				if (!form.isConnected || form.dataset.tcForm !== action || (form.getAttribute("action") ?? "") !== actionURL) return;
				submissionField(form).value = id;
				if (formFailure(form, err, fallbackSubmitter()) === "ignored") {
					console.warn(`tc: form command ${action} failed`, err);
				}
			})
			.finally(() => inflight.delete(form));
	});
}
