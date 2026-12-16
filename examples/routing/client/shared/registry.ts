// Shared page lifecycle registry. The runtime and every generated page-module
// wrapper import this module, so esbuild splits it into one shared chunk and
// all entries see the same registry instance without a window global.

export interface PageHooks {
	init?: (root: ParentNode) => void | Promise<void>;
	destroy?: (root: ParentNode) => void;
}

const pages = new Map<string, PageHooks>();

export function registerPage(name: string, hooks: PageHooks): void {
	pages.set(name, hooks);
}

export function pageHooks(name: string): PageHooks | undefined {
	return pages.get(name);
}
