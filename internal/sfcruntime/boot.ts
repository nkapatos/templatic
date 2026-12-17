type ComponentModule = {
	marker: string;
	mount(root: HTMLElement): void;
};

type Manifest = {
	modules?: Record<string, { file?: string; css?: string[] }>;
};

const linked = new Set(
	Array.from(document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]'), (l) => l.href),
);

function linkStylesheet(href: string): void {
	if (linked.has(href)) return;
	linked.add(href);
	const link = document.createElement("link");
	link.rel = "stylesheet";
	link.href = href;
	document.head.appendChild(link);
}

async function boot(): Promise<void> {
	const base = new URL("./", import.meta.url);
	const res = await fetch(new URL("tc.json", base));
	if (!res.ok) throw new Error(`templatic: manifest unavailable (${res.status})`);
	const manifest = (await res.json()) as Manifest;
	const entries = Object.entries(manifest.modules ?? {}).filter(([name]) => name.startsWith("components/"));
	await Promise.all(
		entries.map(async ([, mod]) => {
			for (const css of mod.css ?? []) linkStylesheet(new URL(css, base).href);
			if (!mod.file) return;
			const loaded = (await import(new URL(mod.file, base).href)) as ComponentModule;
			for (const root of document.querySelectorAll<HTMLElement>(`[data-tc-component="${loaded.marker}"]`)) {
				loaded.mount(root);
			}
		}),
	);
}

if (document.readyState === "loading") {
	document.addEventListener("DOMContentLoaded", () => void boot());
} else {
	void boot();
}
