import { destroyComponents } from "./components";
import { scope, type IslandContext, type Mounted } from "./context";
import { on, recordListenerError } from "./tc";

/** HookContext is the scoped context a hook callback receives, plus its element and parsed args. */
export interface HookContext<A = unknown> extends IslandContext {
	el: Element;
	args: A;
}

/** HookCallbacks is the optional lifecycle a hook implements; a throw is recorded and contained. */
export interface HookCallbacks<A = unknown> {
	mounted?(ctx: HookContext<A>): void;
	/** beforeUpdate runs before a morph changes the element; ctx.args are still the old ones. */
	beforeUpdate?(ctx: HookContext<A>): void;
	updated?(ctx: HookContext<A>): void;
	destroyed?(ctx: HookContext<A>): void;
	disconnected?(ctx: HookContext<A>): void;
	reconnected?(ctx: HookContext<A>): void;
}

interface Spec {
	name: string;
	args: unknown;
}

interface Instance {
	name: string;
	ctx: HookContext;
	scope: Mounted;
	def: HookCallbacks;
	updating: boolean;
}

const defs = new Map<string, HookCallbacks>();
const instances = new Map<Element, Instance[]>();
const SELECTOR = "[data-tc-hook]";

function readHookSpecs(el: Element): Spec[] {
	const names = (el.getAttribute("data-tc-hook") ?? "").split(/\s+/).filter(Boolean);
	if (names.length === 0) return [];
	const raw = el.getAttribute("data-tc-hook-args");
	let parsed: unknown = null;
	if (raw !== null && raw !== "") {
		try {
			parsed = JSON.parse(raw);
		} catch (err) {
			recordListenerError(`hook args (${names.join(" ")})`, err);
			return names.map((name) => ({ name, args: null }));
		}
	}
	if (names.length === 1) return [{ name: names[0], args: parsed }];
	const keyed = typeof parsed === "object" && parsed !== null && !Array.isArray(parsed) ? (parsed as Record<string, unknown>) : null;
	if (parsed !== null && keyed === null) {
		recordListenerError(`hook args (${names.join(" ")})`, new Error("multi-hook args must be an object keyed by hook name"));
	}
	return names.map((name) => ({
		name,
		args: keyed !== null && Object.prototype.hasOwnProperty.call(keyed, name) ? keyed[name] : null,
	}));
}

function call(inst: Instance, phase: keyof HookCallbacks): void {
	const fn = inst.def[phase];
	if (!fn) return;
	try {
		fn.call(inst.def, inst.ctx);
	} catch (err) {
		recordListenerError(`hook ${inst.name}.${phase}`, err);
	}
}

function insideIsland(el: Element): boolean {
	for (let n = el.parentNode as (ParentNode & Partial<Element>) | null; n; n = n.parentNode as typeof n) {
		if (typeof n.getAttribute === "function" && n.getAttribute("data-tc-island") !== null) return true;
	}
	return false;
}

function newInstance(el: Element, spec: Spec): Instance {
	const sc = scope();
	const ctx = Object.assign(Object.create(null) as object, sc.ctx, { el, args: spec.args }) as HookContext;
	return { name: spec.name, ctx, scope: sc, def: defs.get(spec.name)!, updating: false };
}

function mount(el: Element): void {
	const specs = readHookSpecs(el).filter((s) => defs.has(s.name));
	if (specs.length === 0) {
		instances.delete(el);
		return;
	}
	const list = specs.map((spec) => newInstance(el, spec));
	instances.set(el, list);
	for (const inst of list) call(inst, "mounted");
}

function destroy(el: Element): void {
	const list = instances.get(el);
	if (!list) return;
	instances.delete(el);
	for (let i = list.length - 1; i >= 0; i--) {
		const inst = list[i];
		inst.scope.dispose();
		call(inst, "destroyed");
	}
}

function hookElements(root: ParentNode): Element[] {
	const out: Element[] = [];
	const self = root as Partial<Element>;
	if (typeof self.getAttribute === "function" && self.getAttribute("data-tc-hook") !== null) out.push(root as Element);
	for (const el of root.querySelectorAll(SELECTOR)) out.push(el);
	return out;
}

function sameNames(insts: Instance[], specs: Spec[]): boolean {
	return insts.length === specs.length && insts.every((inst, i) => inst.name === specs[i].name);
}

// preservesOrder reports whether every mounted hook still appears in specs in the same relative order.
function preservesOrder(insts: Instance[], specs: Spec[]): boolean {
	let at = 0;
	for (const inst of insts) {
		while (at < specs.length && specs[at].name !== inst.name) at++;
		if (at >= specs.length) return false;
		at++;
	}
	return true;
}

/** scanHooks mounts every defined, unmounted hook under root; idempotent. */
export function scanHooks(root: ParentNode = document): void {
	for (const el of hookElements(root)) {
		if (insideIsland(el)) continue;
		const specs = readHookSpecs(el).filter((s) => defs.has(s.name));
		const cur = instances.get(el) ?? [];
		if (sameNames(cur, specs)) continue;
		if (cur.length > 0 && preservesOrder(cur, specs)) {
			const existing = new Map(cur.map((inst) => [inst.name, inst]));
			const next: Instance[] = [];
			const added: Instance[] = [];
			for (const spec of specs) {
				const kept = existing.get(spec.name);
				if (kept) {
					next.push(kept);
				} else {
					const fresh = newInstance(el, spec);
					next.push(fresh);
					added.push(fresh);
				}
			}
			instances.set(el, next);
			for (const inst of added) call(inst, "mounted");
			continue;
		}
		if (cur.length > 0) destroy(el);
		mount(el);
	}
}

/** defineHook defines a hook and mounts matching elements already on the page. */
export function defineHook<A = unknown>(name: string, callbacks: HookCallbacks<A>): void {
	if (defs.has(name)) {
		console.warn(`tc: hook ${name} defined twice — keeping the first`);
		return;
	}
	defs.set(name, callbacks as HookCallbacks);
	if (typeof document !== "undefined") scanHooks(document);
}

/** morphCallbacks are the idiomorph callbacks that drive hook updates and removal and keep a focused field's value. */
export const morphCallbacks = {
	// The focused field keeps what the user typed or chose; the server's value lands once it loses focus.
	beforeAttributeUpdated(attr: string, node: Node): boolean {
		const active = document.activeElement;
		if (!active) return true;
		if ((attr === "value" || attr === "checked") && node === active) {
			return !(node instanceof HTMLInputElement || node instanceof HTMLTextAreaElement);
		}
		if (attr === "selected" && node instanceof HTMLOptionElement) {
			return !(active instanceof HTMLSelectElement && node.closest("select") === active);
		}
		return true;
	},
	beforeNodeMorphed(oldNode: Node, newNode: Node): boolean {
		const insts = instances.get(oldNode as Element);
		if (insts && insts.length > 0 && (oldNode as Element).outerHTML !== (newNode as Element).outerHTML) {
			for (const inst of insts) {
				inst.updating = true;
				call(inst, "beforeUpdate");
			}
		}
		return true;
	},
	afterNodeMorphed(oldNode: Node): void {
		const el = oldNode as Element;
		const insts = instances.get(el);
		if (!insts || insts.length === 0) return;
		const specs = readHookSpecs(el).filter((s) => defs.has(s.name));
		if (!sameNames(insts, specs)) {
			destroy(el);
			mount(el);
			return;
		}
		if (!insts.some((inst) => inst.updating)) return;
		const argsByName = new Map(specs.map((spec) => [spec.name, spec.args]));
		for (const inst of insts) {
			inst.ctx.args = argsByName.has(inst.name) ? argsByName.get(inst.name) : null;
			if (!inst.updating) continue;
			inst.updating = false;
			call(inst, "updated");
		}
	},
	beforeNodeRemoved(node: Node): boolean {
		if (typeof (node as Partial<Element>).querySelectorAll === "function" || typeof (node as Partial<Element>).getAttribute === "function") {
			destroyComponents(node as unknown as ParentNode);
			destroyUnder(node as unknown as ParentNode);
		}
		return true;
	},
};

/** destroyUnder destroys every mounted hook at or under root. */
export function destroyUnder(root: ParentNode): void {
	const self = root as Partial<Element>;
	if (typeof self.getAttribute === "function" && instances.has(root as Element)) destroy(root as Element);
	if (typeof root.querySelectorAll !== "function") return;
	for (const el of root.querySelectorAll(SELECTOR)) destroy(el);
}

let wired = false;

/** wireHooks routes live-channel disconnect and resume to hooks. */
export function wireHooks(): void {
	if (wired) return;
	wired = true;
	on("disconnect", () => {
		for (const inst of [...instances.values()].flat()) call(inst, "disconnected");
	});
	on("resume", () => {
		for (const inst of [...instances.values()].flat()) call(inst, "reconnected");
	});
}
