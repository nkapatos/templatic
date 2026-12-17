import { loadEntry } from "./modules";

/** ComponentCallbacks is the lifecycle generated component scripts implement. */
export interface ComponentCallbacks {
	mounted?(root: HTMLElement): void;
}

const defs = new Map<string, ComponentCallbacks>();
const mounted = new WeakSet<Element>();

/** defineComponent registers a generated component module and mounts matching roots already on the page. */
export function defineComponent(name: string, callbacks: ComponentCallbacks): void {
	if (defs.has(name)) {
		console.warn(`tc: component ${name} defined twice — keeping the first`);
		return;
	}
	defs.set(name, callbacks);
	if (typeof document !== "undefined") {
		void scanComponents(document).catch((err: unknown) => {
			console.error(`tc: component ${name} scan failed`, err);
		});
	}
}

/** scanComponents loads the manifest entry for each marked component under root and mounts it once. */
export async function scanComponents(root: ParentNode = document): Promise<void> {
	const names = new Set<string>();
	for (const el of root.querySelectorAll<HTMLElement>("[data-tc-component]")) {
		const name = el.getAttribute("data-tc-component");
		if (name) names.add(name);
	}
	await Promise.allSettled(
		[...names].map(async (name) => {
			await loadEntry(`components/${name}`);
			const def = defs.get(name);
			if (!def) {
				console.warn(`tc: component ${name} missing from the client bundle`);
				return;
			}
			const roots: Element[] = [];
			const self = root as Partial<Element>;
			if (typeof self.getAttribute === "function" && self.getAttribute("data-tc-component") === name) {
				roots.push(root as Element);
			}
			for (const el of root.querySelectorAll<HTMLElement>(`[data-tc-component="${name}"]`)) roots.push(el);
			for (const el of roots) {
				if (mounted.has(el)) continue;
				mounted.add(el);
				def.mounted?.(el as HTMLElement);
			}
		}),
	);
}
