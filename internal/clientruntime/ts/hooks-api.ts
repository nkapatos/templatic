import { scanHooks } from "./hooks";

export { defineHook } from "./hooks";
export type { HookCallbacks, HookContext } from "./hooks";
export type { ComponentContext } from "./context";
export type { Cell, TcEvents, Unsubscribe } from "./tc";

/** scan mounts hooks under root. */
export function scan(root: ParentNode): Promise<void> {
	scanHooks(root);
	return Promise.resolve();
}
