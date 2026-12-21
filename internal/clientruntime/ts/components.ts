/** Signal is a reactive value used by generated component scripts. */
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

type BoundElement<Tag extends string> = Tag extends keyof HTMLElementTagNameMap ? HTMLElementTagNameMap[Tag]
	: Tag extends keyof SVGElementTagNameMap ? SVGElementTagNameMap[Tag] : Element;

/** Bindings wires generated element refs to a component script's signals and handlers. */
export interface Bindings {
	/** element returns the current target or null when it isn't rendered. */
	element<Tag extends string>(ref: string, tag: Tag): BoundElement<Tag> | null;
	/** text binds an element's textContent to a signal. */
	text<T>(ref: string, signal: Signal<T>): void;
	/** show binds an element's hidden property to a signal. */
	show<T>(ref: string, signal: Signal<T>): void;
	/** value binds an input's value to a signal in both directions. */
	value<T>(ref: string, signal: Signal<T>): void;
	/** on registers an event listener on a referenced element. */
	on(ref: string, event: string, handler: EventListener): void;
	/** refresh reconciles retained signals and listeners with the current DOM. */
	refresh(): void;
	/** onDispose registers a cleanup to run when the component element disconnects. */
	onDispose(fn: () => void): void;
	/** dispose runs every cleanup once. */
	dispose(): void;
}

/** bindings attaches generated bindings to a component's root element. */
export function bindings(root: HTMLElement): Bindings {
	const cleanups: Array<() => void> = [];
	let disposed = false;
	const add = (fn: () => void): void => {
		if (disposed) fn();
		else cleanups.push(fn);
	};
	const targets = new Map<string, {
		el: HTMLElement | null;
		listeners: [string, EventListener][];
		updates: (() => void)[];
	}>();
	const find = (id: string): HTMLElement | null => {
		const selector = `[data-tc-ref="${id}"]`;
		const first = root.querySelector<HTMLElement>(selector);
		if (!first || first.closest(root.localName) === root) return first;
		// Recursive instances have the same compile-time target identifiers.
		for (const el of root.querySelectorAll<HTMLElement>(selector)) {
			if (el.closest(root.localName) === root) return el;
		}
		return null;
	};
	const target = (id: string) => {
		let entry = targets.get(id);
		if (!entry) {
			entry = { el: find(id), listeners: [], updates: [] };
			targets.set(id, entry);
		}
		return entry;
	};
	const listen = (id: string, event: string, handler: EventListener): void => {
		const entry = target(id);
		entry.listeners.push([event, handler]);
		entry.el?.addEventListener(event, handler);
	};
	const watch = <T>(id: string, signal: Signal<T>, write: (el: HTMLElement) => void): void => {
		const entry = target(id);
		const apply = (): void => {
			if (entry.el) write(entry.el);
		};
		entry.updates.push(apply);
		apply();
		add(signal.subscribe(apply));
	};
	return {
		element<Tag extends string>(id: string, tag: Tag): BoundElement<Tag> | null {
			if (disposed) return null;
			const el = target(id).el;
			return el?.localName === tag ? el as BoundElement<Tag> : null;
		},
		text<T>(id: string, signal: Signal<T>): void {
			watch(id, signal, (el) => {
				const text = String(signal.value ?? "");
				if (el.textContent !== text) el.textContent = text;
			});
		},
		show<T>(id: string, signal: Signal<T>): void {
			watch(id, signal, (el) => { el.hidden = !signal.value; });
		},
		value<T>(id: string, signal: Signal<T>): void {
			type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
			watch(id, signal, (el) => {
				const v = String(signal.value ?? "");
				if ((el as Field).value !== v) (el as Field).value = v;
			});
			listen(id, "input", (event) => {
				signal.value = (event.currentTarget as Field).value as T;
			});
		},
		on: listen,
		refresh(): void {
			for (const [id, entry] of targets) {
				const next = find(id);
				if (next !== entry.el) {
					for (const [event, handler] of entry.listeners) {
						entry.el?.removeEventListener(event, handler);
						next?.addEventListener(event, handler);
					}
					entry.el = next;
				}
				for (const apply of entry.updates) apply();
			}
		},
		onDispose(fn: () => void): void {
			add(fn);
		},
		dispose(): void {
			if (disposed) return;
			disposed = true;
			for (const { el, listeners } of targets.values()) {
				for (const [event, handler] of listeners) el?.removeEventListener(event, handler);
			}
			targets.clear();
			for (const fn of cleanups.splice(0)) fn();
		},
	};
}
