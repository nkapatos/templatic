import { send as rawSend } from "./commands";
import { destroyUnder, scanHooks } from "./hooks";
import { scan as scanIslands } from "./islands";
import { scanModules } from "./modules";
import { pageToken, tcState, type TcState } from "./tc";
import { subscribeUsed } from "./uses";

export { cell, on, onReady, onSessionEnd } from "./tc";
export type { Cell, LiveEvent, LiveRecord, TcEvents, TcState, Unsubscribe } from "./tc";
export { collection } from "./data";
export type { Collection, DataOp } from "./data";
export { CommandError, submitKey } from "./commands";
export type { IslandContext } from "./context";
export { defineHook } from "./hooks";
export type { HookCallbacks, HookContext } from "./hooks";

/** SendOptions tunes send. */
export interface SendOptions {
	/** once is a key from submitKey(): sends with the same key run the command at most once per session, and a repeat gets the first outcome. Keep it until the submission succeeds. */
	once?: string;
}

/** Send raises a command; it resolves with the handler's result and rejects with a CommandError. */
export function send<R = unknown>(action: string, args?: unknown, opts?: SendOptions): Promise<R | null> {
	return rawSend(action, args, opts?.once ? { submit: opts.once } : undefined) as Promise<R | null>;
}

/** State returns the runtime's window.tcState() snapshot. */
export function state(): TcState {
	return tcState();
}

/** Scan mounts hooks, islands and modules under root and updates live subscriptions. */
export function scan(root: ParentNode): Promise<void> {
	scanHooks(root);
	if (pageToken()) subscribeUsed(root);
	return Promise.all([scanIslands(root), scanModules(root)]).then(() => undefined);
}

/** Teardown destroys the hooks mounted under root before its DOM is replaced. */
export function teardown(root: ParentNode): void {
	destroyUnder(root);
}
