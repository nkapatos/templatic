// The global page runtime in the head. It resolves declarative body markers
// through the generated manifest and owns page initialization: on a full load
// it scans after parsing (head module scripts are deferred); after a body swap
// the routing module dispatches tc:page with the new root. It never fetches
// pages or chooses routes.

interface Manifest {
	modules?: Record<string, { file?: string }>;
}

interface PageEventDetail {
	root: ParentNode;
	done?: () => void;
}

const manifestURL = new URL("../tc.json", import.meta.url);
let manifest: Promise<Manifest> | null = null;
const loaded = new Map<string, Promise<{ init?: () => void }>>();

function readManifest(): Promise<Manifest> {
	manifest ??= fetch(manifestURL)
		.then(async (res) => {
			if (!res.ok) throw new Error(`manifest answered ${res.status}`);
			return (await res.json()) as Manifest;
		});
	return manifest;
}

async function loadPageModule(name: string): Promise<{ init?: () => void }> {
	const m = await readManifest();
	const mod = m.modules?.["modules/" + name];
	if (!mod?.file) {
		throw new Error(`module ${name} missing from the manifest`);
	}
	const url = new URL(mod.file, manifestURL).href;
	let p = loaded.get(url);
	if (!p) {
		p = import(/* @vite-ignore */ url) as Promise<{ init?: () => void }>;
		loaded.set(url, p);
	}
	return p;
}

async function scan(root: ParentNode): Promise<void> {
	const names = new Set<string>();
	for (const marker of root.querySelectorAll("[data-tc-module]")) {
		const name = marker.getAttribute("data-tc-module");
		if (name) names.add(name);
	}
	await Promise.all(Array.from(names, async (name) => {
		try {
			const mod = await loadPageModule(name);
			mod.init?.();
		} catch (err) {
			console.error(`tc: page module ${name} failed to initialize`, err);
		}
	}));
}

document.addEventListener("tc:page", (ev) => {
	const e = ev as CustomEvent<PageEventDetail>;
	if (!e.detail?.root) return;
	e.preventDefault();
	const { root, done } = e.detail;
	void scan(root).finally(() => done?.());
});

void scan(document.body);
