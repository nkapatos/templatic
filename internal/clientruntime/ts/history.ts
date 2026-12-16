import { navigate } from "./nav";
import { pairOf, postForm, recordNav, send, type ReplayPair } from "./commands";

/** wire mounts the popstate handler that replays a pushed entry's command or reloads; idempotent. */
export function wire(): void {
	if (historyWired) return;
	historyWired = true;
	window.addEventListener("popstate", (ev) => {
		const pair = pairOf(ev.state);
		const detail = {
			state: ev.state,
			pair,
			replay: () => (pair ? replayPair(pair) : Promise.resolve()),
		};
		// A page-swap integrator may claim an entry (including a replay-pair entry,
		// which it can restore after swapping the page). Unclaimed entries keep the
		// runtime's default reload/replay path.
		if (!window.dispatchEvent(new CustomEvent("tc:popstate", { detail, cancelable: true }))) {
			return;
		}
		if (!pair) {
			recordNav("reload", location.href);
			location.reload();
			return;
		}
		void detail.replay();
	});
}

async function replayPair(pair: ReplayPair): Promise<void> {
	const serial = ++popSerial;
	try {
		const raw = await navigate(() =>
			pair.post !== undefined
				? postForm(pair.action, pair.post, pair.form ?? "")
				: send(pair.action, pair.args, { navHandled: true }),
		);
		if (raw === undefined) return; // dropped for a newer navigation
		if (popSerial !== serial) return; // a later pop owns this entry
		const url = (raw as { url?: string }).url;
		if (typeof url !== "string" || url === "") {
			recordNav("replay", location.href);
			return;
		}
		const target = new URL(url, location.href);
		if (target.origin !== location.origin) {
			recordNav("replay", location.href); // apply, never move cross-origin
			return;
		}
		if (target.href !== location.href) {
			history.replaceState(pair, "", target.href);
		}
		recordNav("replay", target.href);
	} catch {
		// the receipt no longer redeems: GET the URL instead
		recordNav("reload", location.href);
		location.reload();
	}
}

let historyWired = false;
let popSerial = 0;
