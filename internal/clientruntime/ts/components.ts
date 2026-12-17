import { readProps } from "./props";

/** Signal is a small reactive value bound into component markup with ui directives. */
export interface Signal<T> {
	get value(): T;
	set value(v: T);
	subscribe(fn: (v: T) => void): () => void;
}

/** state creates a reactive value for a component script. */
export function state<T>(initial: T): Signal<T> {
	let value = initial;
	const listeners = new Set<(v: T) => void>();
	return {
		get value(): T {
			return value;
		},
		set value(v: T) {
			if (Object.is(v, value)) return;
			value = v;
			for (const fn of [...listeners]) fn(value);
		},
		subscribe(fn: (v: T) => void): () => void {
			listeners.add(fn);
			return () => listeners.delete(fn);
		},
	};
}

/** wireBindings binds generated ui directive markers under root to the component script's signals and handlers. */
export function wireBindings(root: HTMLElement, defs: Record<string, unknown>, onCleanup: (fn: () => void) => void): void {
	const els: Element[] = [root];
	for (const el of root.querySelectorAll<HTMLElement>("*")) {
		if (nestedComponent(root, el)) continue;
		els.push(el);
	}
	for (const el of els) {
		const text = el.getAttribute("data-tc-text");
		if (text) {
			const sig = defs[text] as Signal<unknown> | undefined;
			if (sig) {
				const apply = (): void => {
					el.textContent = String(sig.value ?? "");
				};
				apply();
				onCleanup(sig.subscribe(apply));
			}
		}
		const model = el.getAttribute("data-tc-model");
		if (model && (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement)) {
			const sig = defs[model] as Signal<string> | undefined;
			if (sig) {
				const apply = (): void => {
					const next = String(sig.value ?? "");
					if (el.value !== next) el.value = next;
				};
				apply();
				const onInput = (): void => {
					sig.value = el.value;
				};
				el.addEventListener("input", onInput);
				onCleanup(() => el.removeEventListener("input", onInput));
				onCleanup(sig.subscribe(apply));
			}
		}
		const show = el.getAttribute("data-tc-show");
		if (show) {
			const sig = defs[show] as Signal<unknown> | undefined;
			if (sig) {
				const apply = (): void => {
					(el as HTMLElement).hidden = !sig.value;
				};
				apply();
				onCleanup(sig.subscribe(apply));
			}
		}
		for (const attr of Array.from(el.attributes)) {
			if (!attr.name.startsWith("data-tc-on-")) continue;
			const event = attr.name.slice("data-tc-on-".length);
			const fn = defs[attr.value];
			if (typeof fn !== "function") continue;
			const listener = (ev: Event): void => {
				(fn as (ev: Event) => void).call(defs, ev);
			};
			el.addEventListener(event, listener);
			onCleanup(() => el.removeEventListener(event, listener));
		}
	}
}

// nestedComponent reports whether el lives inside another generated component
// under root, so the outer component does not bind another component's markup.
function nestedComponent(root: HTMLElement, el: Element): boolean {
	for (let p = el.parentElement; p && p !== root; p = p.parentElement) {
		if (p.hasAttribute("data-tc-component")) return true;
	}
	return false;
}

/** ComponentCallbacks is the lifecycle generated component scripts implement. */
export interface ComponentCallbacks {
	mounted?(root: HTMLElement, props: unknown): void | (() => void);
	unmounted?(root: HTMLElement): void;
}

const defs = new Map<string, ComponentCallbacks>();
const mounted = new WeakSet<Element>();
const cleanups = new WeakMap<Element, () => void>();

/** defineComponent registers a generated component module and mounts matching roots already on the page. */
export function defineComponent(name: string, callbacks: ComponentCallbacks): void {
	if (defs.has(name)) {
		console.warn(`tc: component ${name} defined twice — keeping the first`);
		return;
	}
	defs.set(name, callbacks);
}

/** scanComponents mounts every marked component under root whose module is registered. */
export function scanComponents(root: ParentNode = document): void {
	const self = root as Partial<Element>;
	const roots: Element[] = [];
	if (typeof self.getAttribute === "function" && self.getAttribute("data-tc-component") !== null) roots.push(root as Element);
	for (const el of root.querySelectorAll<HTMLElement>("[data-tc-component]")) roots.push(el);
	for (const el of roots) {
		if (mounted.has(el)) continue;
		const name = el.getAttribute("data-tc-component");
		if (!name) continue;
		const def = defs.get(name);
		if (!def) {
			console.warn(`tc: component ${name} is not registered in the client bundle`);
			continue;
		}
		mounted.add(el);
		const cleanup = def.mounted?.(el as HTMLElement, readProps(el));
		cleanups.set(el, () => {
			cleanup?.();
			def.unmounted?.(el as HTMLElement);
		});
	}
}

/** destroyComponents unmounts generated components in root and calls their cleanup. */
export function destroyComponents(root: ParentNode): void {
	const els: Element[] = [];
	const self = root as Partial<Element>;
	if (typeof self.getAttribute === "function" && self.getAttribute("data-tc-component") !== null) els.push(root as Element);
	for (const el of root.querySelectorAll<HTMLElement>("[data-tc-component]")) els.push(el);
	for (const el of els) {
		const cleanup = cleanups.get(el);
		if (!cleanup) continue;
		cleanups.delete(el);
		mounted.delete(el);
		cleanup();
	}
}
