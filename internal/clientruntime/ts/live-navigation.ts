import { recordNav } from "./commands";
import { submitField } from "./form-data";
import { holdUpdates, navigationCommitted } from "./live";
import type { NavigationUpdate } from "./navigation";
import { isReady, pageToken, readConfig, sessionID } from "./tc";

let previous: Promise<void> = Promise.resolve();
let reloading = false;

/** applyLiveNavigation keeps the current session when navigation replaces part of the page. */
export function applyLiveNavigation(update: NavigationUpdate): Promise<void> {
	if (!pageToken()) {
		update.commit();
		return Promise.resolve();
	}
	const apply = async (): Promise<void> => {
		if (reloading || update.signal.aborted) return;
		if (!isReady()) throw new Error("live session not ready");
		const release = holdUpdates();
		try {
			// The HTML response minted IDs for its own document, not the retained session.
			for (const field of update.incoming.querySelectorAll(submitField)) field.remove();
			const decision = update.commit();
			if (!decision) return;
			try {
				const res = await fetch(readConfig().commands, {
					method: "POST",
					headers: { "Content-Type": "application/json" },
					body: JSON.stringify({ sid: sessionID(), page: update.url.pathname + update.url.search }),
					signal: AbortSignal.timeout(3000),
				});
				if (!res.ok) throw new Error("live session could not follow navigation");
				const { swapFloor } = await res.json() as { swapFloor?: number };
				if (typeof swapFloor !== "number") throw new Error("missing live navigation boundary");
				navigationCommitted(update.root, swapFloor);
				recordNav(decision, update.url.href);
			} catch {
				// The report may have reached the server; restart from the browser's current address.
				reloading = true;
				recordNav("reload", location.href);
				location.reload();
			}
		} finally {
			release();
		}
	};
	// Before reporting the next view, acknowledge the last committed one and filter its queued swaps.
	const next = previous.then(apply);
	previous = next.catch(() => {});
	return next;
}
