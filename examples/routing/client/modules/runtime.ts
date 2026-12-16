// The global page runtime in the head. It resolves page descriptors through
// the generated manifest, imports the generated page-module entries, and owns
// their lifecycle. Full loads and body swaps take the same scan path.

import { pageHooks, type PageHooks } from "../shared/registry";

interface Manifest {
	modules?: Record<string, { file?: string }>;
}

interface Descriptor {
	modules?: unknown;
}

interface PageEventDetail {
	root: ParentNode;
	done?: (ok: boolean) => void;
}

const manifestURL = new URL("../tc.json", import.meta.url);
let manifest: Promise<Manifest> | null = null;
const loaded = new Map<string, Promise<void>>();

let active: Array<{ name: string; hooks: PageHooks }> = [];
let activeRoot: ParentNode | null = null;

function readManifest(): Promise<Manifest> {
	manifest ??= fetch(manifestURL).then(async (res) => {
		if (!res.ok) throw new Error(`manifest answered ${res.status}`);
		return (await res.json()) as Manifest;
	});
	return manifest;
}

async function loadPage(name: string): Promise<void> {
	const m = await readManifest();
	const mod = m.modules?.["pages/" + name];
	if (!mod?.file) throw new Error(`page module ${name} missing from the manifest`);
	const url = new URL(mod.file, manifestURL).href;
	let p = loaded.get(url);
	if (!p) {
		p = import(/* @vite-ignore */ url).then(() => undefined);
		loaded.set(url, p);
	}
	await p;
}

function descriptorNames(root: ParentNode): string[] {
	const names = new Set<string>();
	for (const el of root.querySelectorAll('script[type="application/tc-page"]')) {
		let parsed: Descriptor;
		try {
			parsed = JSON.parse(el.textContent || "{}") as Descriptor;
		} catch {
			throw new Error("malformed tc-page descriptor");
		}
		if (!Array.isArray(parsed.modules)) continue;
		for (const name of parsed.modules) {
			if (typeof name === "string" && name) names.add(name);
		}
	}
	return Array.from(names);
}

async function scan(root: ParentNode): Promise<boolean> {
	try {
		const names = descriptorNames(root);
		// Import every generated wrapper before touching init; a failed import
		// therefore still allows the caller to fall back before showing half a page.
		await Promise.all(names.map(loadPage));
		const modules = names.map((name) => {
			const hooks = pageHooks(name);
			if (!hooks) throw new Error(`page module ${name} did not register hooks`);
			return { name, hooks };
		});
		for (const { hooks } of modules) await hooks.init?.(root);
		active = modules;
		activeRoot = root;
		return true;
	} catch (err) {
		console.error("tc: page initialization failed", err);
		return false;
	}
}

function destroyActive(): void {
	const root = activeRoot;
	if (!root) return;
	for (const { name, hooks } of [...active].reverse()) {
		try {
			hooks.destroy?.(root);
		} catch (err) {
			console.error(`tc: page module ${name} destroy failed`, err);
		}
	}
	active = [];
	activeRoot = null;
}

document.addEventListener("tc:before", () => {
	destroyActive();
});

document.addEventListener("tc:page", (ev) => {
	const e = ev as CustomEvent<PageEventDetail>;
	if (!e.detail?.root) return;
	e.preventDefault();
	const { root, done } = e.detail;
	void scan(root).then((ok) => done?.(ok));
});

void scan(document.body);
