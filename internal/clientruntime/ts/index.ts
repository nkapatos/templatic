import { send as rawSend } from "./commands";
import { tcState, type TcState } from "./tc";

export { cell, on, onReady, onSessionEnd } from "./tc";
export type { Cell, LiveEvent, LiveRecord, TcEvents, TcState, Unsubscribe } from "./tc";
export { CommandError, submitKey } from "./commands";
export type { ComponentContext } from "./context";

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
