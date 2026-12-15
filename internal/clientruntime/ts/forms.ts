import { swapTargetMissing } from "./actions";
import { applyPush, CommandError, postForm, recordNav, submitKey } from "./commands";
import { isReady, readConfig } from "./tc";

/** formBody encodes entries as a native submit would: CRLF line breaks, file fields as their name. */
export function formBody(entries: Iterable<[string, FormDataEntryValue]>): string {
	const crlf = (v: string): string => v.replace(/\r\n|\r|\n/g, "\r\n");
	const out = new URLSearchParams();
	for (const [name, value] of entries) {
		out.append(crlf(name), crlf(value instanceof File ? value.name : value));
	}
	return out.toString();
}

interface FailElement {
	id: string;
	textContent: string | null;
	getAttribute(name: string): string | null;
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
}

/** FailForm is the form surface failure handling touches. */
export interface FailForm {
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
	hasAttribute(name: string): boolean;
	querySelectorAll(selector: string): ArrayLike<FailElement>;
	requestSubmit(submitter?: HTMLElement | null): void;
}

const FALLBACK = "data-tc-fallback";
const SUBMIT = "_tc_submit";
// records the slot id we added to aria-describedby so clearing removes only it
const DESCRIBED = "data-tc-described";
let slotSeq = 0;

function attrValue(name: string): string {
	return name.replace(/["\\]/g, "\\$&");
}

function each(list: ArrayLike<FailElement>, fn: (el: FailElement) => void): void {
	for (let i = 0; i < list.length; i++) fn(list[i]);
}

/** clearFormErrors clears the marks and slot messages of a previous failed submit. */
export function clearFormErrors(form: FailForm): void {
	form.removeAttribute("data-tc-error");
	each(form.querySelectorAll('[aria-invalid="true"]'), (el) => el.removeAttribute("aria-invalid"));
	each(form.querySelectorAll(`[${DESCRIBED}]`), (el) => {
		const id = el.getAttribute(DESCRIBED) ?? "";
		const rest = (el.getAttribute("aria-describedby") ?? "").split(/\s+/).filter((t) => t && t !== id);
		if (rest.length) el.setAttribute("aria-describedby", rest.join(" "));
		else el.removeAttribute("aria-describedby");
		el.removeAttribute(DESCRIBED);
	});
	each(form.querySelectorAll("[data-tc-field-error], [data-tc-form-error]"), (el) => {
		el.textContent = "";
	});
}

/** formFailure marks a 400, or a 4xx carrying a form error, on the form, falls back to a native submit for anything else the runtime cannot interpret, and returns what it did. */
export function formFailure(form: FailForm, err: unknown, submitter: HTMLElement | null = null): "marked" | "fallback" | "ignored" {
	if (err instanceof CommandError && err.status === 400) {
		clearFormErrors(form);
		form.setAttribute("data-tc-error", err.message);
		for (const [name, message] of Object.entries(err.fields)) {
			const slot = form.querySelectorAll(`[data-tc-field-error="${attrValue(name)}"]`)[0];
			if (slot) {
				slot.textContent = message;
				if (!slot.id) slot.id = `tc-field-error-${++slotSeq}`;
			}
			each(form.querySelectorAll(`[name="${attrValue(name)}"]`), (el) => {
				el.setAttribute("aria-invalid", "true");
				if (!slot) return;
				const tokens = (el.getAttribute("aria-describedby") ?? "").split(/\s+/).filter(Boolean);
				if (!tokens.includes(slot.id)) tokens.push(slot.id);
				el.setAttribute("aria-describedby", tokens.join(" "));
				el.setAttribute(DESCRIBED, slot.id);
			});
		}
		each(form.querySelectorAll("[data-tc-form-error]"), (el) => {
			el.textContent = err.formError;
		});
		return "marked";
	}
	const formSlots = form.querySelectorAll("[data-tc-form-error]").length;
	if (err instanceof CommandError && err.status > 400 && err.status < 500 && err.status !== 409 && err.formError && formSlots > 0) {
		clearFormErrors(form);
		form.setAttribute("data-tc-error", err.formError);
		each(form.querySelectorAll("[data-tc-form-error]"), (el) => {
			el.textContent = err.formError;
		});
		return "marked";
	}
	const status = err instanceof CommandError ? err.status : 0;
	// A 4xx the runtime cannot read, a 409 (the session is gone) and a server error
	// all go out natively: the browser renders whatever the server answered, and
	// the input is not lost.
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
			history.replaceState(null, "", target.href);
			recordNav("replace", target.href);
		} else {
			history.pushState(null, "", target.href);
			recordNav("push", target.href);
		}
	} catch (err) {
		recordNav("ignored", url);
		console.warn(`tc: pushState failed for ${url}`, err);
	}
}

// forms with a command in flight; a repeat submit is swallowed until it settles
const inflight = new WeakSet<object>();

/** wireForms posts data-tc-form forms to their action URL, or to the command endpoint when it is absent, or leaves the post native. */
export function wireForms(): void {
	document.addEventListener("submit", (ev) => {
		if (ev.defaultPrevented) return;
		const form = ev.target instanceof HTMLFormElement ? ev.target : null;
		if (!form?.dataset.tcForm) return;
		// formFailure's resubmit: the browser posts it natively
		if (form.hasAttribute(FALLBACK)) return;
		// the page has no region for the form's swap: the browser posts natively
		if (swapTargetMissing(form, document)) return;

		// no live session: submit natively rather than queue
		if (!isReady()) return;
		ev.preventDefault();
		if (inflight.has(form)) return;
		inflight.add(form);
		const action = form.dataset.tcForm;
		// a form rendered without an id (it came in a swap) gets a key in its field, so a native fallback carries it too
		let field = form.querySelector<HTMLInputElement>(`input[name="${SUBMIT}"]`);
		if (!field) {
			field = document.createElement("input");
			field.type = "hidden";
			field.name = SUBMIT;
			form.prepend(field);
		}
		if (!field.value) field.value = submitKey();
		const data = new FormData(form, ev.submitter);
		// a morph may have replaced the button, and requestSubmit refuses one outside the form
		const submitter = ev.submitter;
		const fallbackSubmitter = (): HTMLElement | null =>
			submitter && submitter.isConnected && (submitter as HTMLButtonElement).form === form ? submitter : null;
		const actionURL = form.getAttribute("action") ?? "";
		const target = actionURL || readConfig().commands;
		const multipart = form.hasAttribute("data-tc-multipart");
		const urlencoded = (): string => formBody([...data.entries()]);
		const sent = postForm(action, target, multipart ? data : urlencoded(), {
			onSubmit: (id) => {
				const field = form.querySelector<HTMLInputElement>(`input[name="${SUBMIT}"]`);
				if (field) field.value = id;
			},
		}).then((envelope) => {
			clearFormErrors(form);
			if (typeof envelope.url !== "string") return;
			if (multipart) {
				// no replay state for a file body: Back reloads the URL
				pushWithoutReplay(envelope.url, envelope.replace);
				return;
			}
			const replay = formBody([...data.entries()].filter(([name]) => name !== SUBMIT));
			applyPush(action, { form: replay }, envelope.url, target, envelope.replace);
		});
		void sent
			.catch((err) => {
				if (formFailure(form, err, fallbackSubmitter()) === "ignored") {
					console.warn(`tc: form command ${action} failed`, err);
				}
			})
			.finally(() => inflight.delete(form));
	});
}
