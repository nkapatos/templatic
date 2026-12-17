type ManifestModule = {
	file?: string;
	css?: string[];
};

type Manifest = {
	modules?: Record<string, ManifestModule>;
};

type Config = {
	assets?: string;
	manifest?: Manifest;
};

const linked = new Set(
	Array.from(document.querySelectorAll<HTMLLinkElement>('link[rel="stylesheet"]'), (l) => l.getAttribute("href")),
);

function linkStylesheet(href: string): void {
	if (linked.has(href)) return;
	linked.add(href);
	const link = document.createElement("link");
	link.rel = "stylesheet";
	link.href = href;
	document.head.appendChild(link);
}

function readConfig(): Config {
	const el = document.querySelector("script[type='application/tc-config']");
	if (!el?.textContent) return {};
	return JSON.parse(el.textContent) as Config;
}

async function boot(): Promise<void> {
	const config = readConfig();
	const assets = (config.assets ?? "").replace(/\/+$/, "");
	let manifest = config.manifest;
	if (!manifest) {
		const res = await fetch(`${assets}/tc.json`);
		if (!res.ok) throw new Error(`templatic: manifest unavailable (${res.status})`);
		manifest = (await res.json()) as Manifest;
	}
	const app = manifest.modules?.app;
	if (!app) return;
	for (const css of app.css ?? []) linkStylesheet(`${assets}/${css}`);
	if (!app.file) return;
	await import(`${assets}/${app.file}`);
}

if (document.readyState === "loading") {
	document.addEventListener("DOMContentLoaded", () => void boot());
} else {
	void boot();
}
