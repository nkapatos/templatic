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


/** ComponentCallbacks is the lifecycle generated component scripts implement. */
export interface ComponentCallbacks {
	mounted?(root: HTMLElement, props: unknown): void | (() => void);
	unmounted?(root: HTMLElement): void;
}

const defs = new Map<string, ComponentCallbacks>();
const mounted = new WeakSet<Element>();
const cleanups = new WeakMap<Element, () => void>();

/** trackCleanup stores a mounted component's cleanup; a remount replaces and disposes the previous one. */
export function trackCleanup(root: HTMLElement, cleanup: () => void): void {
	const old = cleanups.get(root);
	if (old) old();
	cleanups.set(root, cleanup);
	mounted.add(root);
}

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
		if (!def) continue;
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
