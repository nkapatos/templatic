import { ReactiveElement } from "lit";

import { bindings, type Bindings } from "./components";
import { recordListenerError } from "./tc";

interface Instance {
	root: HTMLElement;
	key: string | undefined;
	bound: Bindings;
	refresh?: () => void;
}

/** ComponentElement attaches a generated script to templ's existing light DOM. */
export abstract class ComponentElement extends ReactiveElement {
	private instance?: Instance;
	protected readonly rootSelector?: string;
	protected bindingKey?(): string;

	protected abstract setup(root: HTMLElement, bound: Bindings): (() => void) | undefined;

	protected override createRenderRoot(): HTMLElement {
		return this;
	}

	override connectedCallback(): void {
		super.connectedCallback();
		this.requestUpdate();
	}

	override disconnectedCallback(): void {
		super.disconnectedCallback();
		// DOM morphs may move a keyed instance by disconnecting and reinserting it.
		queueMicrotask(() => {
			if (!this.isConnected) this.disposeInstance();
		});
	}

	/** __tcAfterMorph schedules reconciliation after the entire morph completes. */
	__tcAfterMorph(): void {
		this.requestUpdate();
	}

	protected override updated(): void {
		if (!this.isConnected) return;
		const root = this.rootSelector ? this.closest<HTMLElement>(this.rootSelector) : this;
		try {
			const key = this.bindingKey?.();
			if (this.instance && (this.instance.root !== root || this.instance.key !== key)) this.disposeInstance();
			if (!root) return;
			if (this.instance) {
				this.instance.refresh?.();
				return;
			}
			const bound = bindings(root, this.rootSelector);
			try {
				this.instance = { root, key, bound, refresh: this.setup(root, bound) };
			} catch (err) {
				bound.dispose();
				throw err;
			}
		} catch (err) {
			recordListenerError(`component ${this.localName} update`, err);
		}
	}

	private disposeInstance(): void {
		const inst = this.instance;
		this.instance = undefined;
		try {
			inst?.bound.dispose();
		} catch (err) {
			recordListenerError(`component ${this.localName} cleanup`, err);
		}
	}
}
