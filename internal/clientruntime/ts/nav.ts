/** getEntry reads the target of an ordinary GET history entry. */
export function getEntry(state: unknown): string | undefined {
	if (state === null || typeof state !== "object") return undefined;
	const id = (state as { tcGet?: unknown }).tcGet;
	return typeof id === "string" && id !== "" ? id : undefined;
}

/** reloadEntry is an address that history restores by loading the document. */
export const reloadEntry = { tcReload: true };

/** reloadOnPop recognizes document entries without treating native fragment navigation as a reload. */
export function reloadOnPop(state: unknown): boolean {
	if (state === null || typeof state !== "object") return false;
	const entry = state as { tcReload?: unknown; tc?: unknown; post?: unknown; form?: unknown };
	return entry.tcReload === true || (entry.tc === 1 && (entry.post !== undefined || entry.form !== undefined));
}

/** pushEntry marks an unowned predecessor for reload before adding a runtime entry. */
export function pushEntry(state: unknown, url: string): void {
	if (history.state == null) history.replaceState(reloadEntry, "");
	history.pushState(state, "", url);
}

// One navigation runs at a time; of those that arrive meanwhile only the newest waits.
let running = false;
let waiting: { run: () => Promise<unknown>; done: (v: undefined) => void; go: () => void } | null = null;

/** navigate runs a navigation after the one in flight settles; one dropped for a newer arrival resolves undefined. */
export function navigate<T>(run: () => Promise<T>): Promise<T | undefined> {
	return new Promise<T | undefined>((resolve, reject) => {
		const go = (): void => {
			running = true;
			run().then(resolve, reject).finally(() => {
				running = false;
				const next = waiting;
				waiting = null;
				next?.go();
			});
		};
		if (!running) {
			go();
			return;
		}
		waiting?.done(undefined);
		waiting = { run, done: resolve as (v: undefined) => void, go };
	});
}
