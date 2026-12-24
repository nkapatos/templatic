/** Signal is a reactive value used by generated component scripts. */
export interface Signal<T> {
	get value(): T;
	set value(v: T);
	subscribe(fn: (v: T) => void): () => void;
}

type Source<T> = Signal<T> | (() => T);
let reads: Set<Signal<unknown>> | undefined;

/** state creates a reactive value for a component script. */
export function state<T>(initial: T): Signal<T> {
	let value = initial;
	const listeners = new Set<(v: T) => void>();
	return {
		get value(): T {
			reads?.add(this);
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
	/** elements returns a snapshot of a loop's targets in render order. */
	elements<Tag extends string>(ref: string, tag: Tag): readonly BoundElement<Tag>[];
	/** text renders a signal or a computed value as text. */
	text<T>(ref: string, source: Source<T>): void;
	/** show controls visibility from a signal or a computed value. */
	show<T>(ref: string, source: Source<T>): void;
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
export function bindings(root: HTMLElement, scope = root.localName): Bindings {
	const cleanups: Array<() => void> = [];
	let disposed = false;
	const add = (fn: () => void): void => {
		if (disposed) fn();
		else cleanups.push(fn);
	};
	const targets = new Map<string, {
		nodes: HTMLElement[];
		listeners: [string, EventListener][];
		updates: (() => void)[];
	}>();
	// Recursive instances have the same compile-time target identifiers.
	const find = (id: string): HTMLElement[] => {
		const selector = `[data-tc-ref="${id}"]`;
		const nodes = Array.from(root.querySelectorAll<HTMLElement>(selector)).filter(el => el.closest(scope) === root);
		if (root.matches(selector)) nodes.unshift(root);
		return nodes;
	};
	const target = (id: string) => {
		let entry = targets.get(id);
		if (!entry) {
			entry = { nodes: find(id), listeners: [], updates: [] };
			targets.set(id, entry);
		}
		return entry;
	};
	const listen = (id: string, event: string, handler: EventListener): void => {
		const entry = target(id);
		entry.listeners.push([event, handler]);
		for (const el of entry.nodes) el.addEventListener(event, handler);
	};
	const watch = <T>(id: string, source: Source<T>, write: (el: HTMLElement, value: T) => void): void => {
		const entry = target(id);
		const render = (value: T): void => {
			for (const el of entry.nodes) write(el, value);
		};
		if (typeof source !== "function") {
			entry.updates.push(() => render(source.value));
			render(source.value);
			add(source.subscribe(render));
			return;
		}
		// A conditional getter can read different signals on each evaluation.
		const stops = new Map<Signal<unknown>, () => void>();
		const apply = (): void => {
			if (disposed) return;
			const previous = reads;
			const deps = new Set<Signal<unknown>>();
			let value: T;
			try {
				reads = deps;
				value = source();
			} finally {
				reads = previous;
			}
			for (const [signal, stop] of stops) {
				if (deps.has(signal)) continue;
				stop();
				stops.delete(signal);
			}
			for (const signal of deps) {
				if (!stops.has(signal)) stops.set(signal, signal.subscribe(apply));
			}
			render(value);
		};
		entry.updates.push(apply);
		add(() => { for (const stop of stops.values()) stop(); });
		apply();
	};
	return {
		element<Tag extends string>(id: string, tag: Tag): BoundElement<Tag> | null {
			if (disposed) return null;
			const el = target(id).nodes[0];
			return el?.localName === tag ? el as BoundElement<Tag> : null;
		},
		elements<Tag extends string>(id: string, tag: Tag): readonly BoundElement<Tag>[] {
			if (disposed) return [];
			return target(id).nodes.filter((el) => el.localName === tag) as BoundElement<Tag>[];
		},
		text<T>(id: string, source: Source<T>): void {
			watch(id, source, (el, value) => {
				const text = String(value ?? "");
				if (el.textContent !== text) el.textContent = text;
			});
		},
		show<T>(id: string, source: Source<T>): void {
			watch(id, source, (el, value) => { el.hidden = !value; });
		},
		value<T>(id: string, signal: Signal<T>): void {
			type Field = HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
			watch(id, signal, (el, value) => {
				const v = String(value ?? "");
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
				const prev = entry.nodes;
				if (entry.listeners.length && (prev.length !== next.length || prev.some((el, i) => el !== next[i]))) {
					// Moving a keyed row must not detach or duplicate its listeners.
					const before = new Set(prev);
					const after = new Set(next);
					for (const el of prev) {
						if (after.has(el)) continue;
						for (const [event, handler] of entry.listeners) el.removeEventListener(event, handler);
					}
					for (const el of next) {
						if (before.has(el)) continue;
						for (const [event, handler] of entry.listeners) el.addEventListener(event, handler);
					}
				}
				entry.nodes = next;
			}
			// A getter can read refs declared later in the template.
			for (const entry of targets.values()) {
				for (const apply of entry.updates) apply();
			}
		},
		onDispose(fn: () => void): void {
			add(fn);
		},
		dispose(): void {
			if (disposed) return;
			disposed = true;
			for (const { nodes, listeners } of targets.values()) {
				for (const el of nodes) {
					for (const [event, handler] of listeners) el.removeEventListener(event, handler);
				}
			}
			targets.clear();
			for (const fn of cleanups.splice(0)) fn();
		},
	};
}
