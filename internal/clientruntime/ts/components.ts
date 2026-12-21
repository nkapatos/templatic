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

/** Bindings wires generated element refs to a component script's signals and handlers. */
export interface Bindings {
	/** text binds an element's textContent to a signal. */
	text<T>(ref: string, signal: Signal<T>): void;
	/** show binds an element's hidden property to a signal. */
	show<T>(ref: string, signal: Signal<T>): void;
	/** value binds an input's value to a signal in both directions. */
	value<T>(ref: string, signal: Signal<T>): void;
	/** on registers an event listener on a referenced element. */
	on(ref: string, event: string, handler: EventListener): void;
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
	const ref = (id: string): HTMLElement => {
		const el = root.matches(`[data-tc-ref="${id}"]`) ? root : root.querySelector(`[data-tc-ref="${id}"]`);
		if (!el) throw new Error(`tc: missing element ref ${id}`);
		return el as HTMLElement;
	};
	return {
		text<T>(id: string, signal: Signal<T>): void {
			const el = ref(id);
			const apply = (): void => {
				el.textContent = String(signal.value ?? "");
			};
			apply();
			add(signal.subscribe(apply));
		},
		show<T>(id: string, signal: Signal<T>): void {
			const el = ref(id);
			const apply = (): void => {
				el.hidden = !signal.value;
			};
			apply();
			add(signal.subscribe(apply));
		},
		value<T>(id: string, signal: Signal<T>): void {
			const el = ref(id) as HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement;
			const apply = (): void => {
				const v = String(signal.value ?? "");
				if (el.value !== v) el.value = v;
			};
			apply();
			const input = (): void => {
				signal.value = el.value as T;
			};
			el.addEventListener("input", input);
			add(() => el.removeEventListener("input", input));
			add(signal.subscribe(apply));
		},
		on(id: string, event: string, handler: EventListener): void {
			const el = ref(id);
			el.addEventListener(event, handler);
			add(() => el.removeEventListener(event, handler));
		},
		onDispose(fn: () => void): void {
			add(fn);
		},
		dispose(): void {
			if (disposed) return;
			disposed = true;
			for (const fn of cleanups.splice(0)) fn();
		},
	};
}
