import { expect, test, vi } from "vitest";

import { configScript } from "./support/config";
import { stubFetch } from "./support/fetch";

test("send returns the command result and applies the server's in-place URL", async () => {
	vi.resetModules();
	document.body.innerHTML = configScript();
	stubFetch({ status: 200, body: { result: { id: 21 }, url: "/notes/21" } });
	const { markReady } = await import("../ts/tc");
	const { send } = await import("../ts/index");
	markReady();

	await expect(send<{ id: number }>("note.open", { id: 21 })).resolves.toEqual({ id: 21 });
	expect(location.pathname).toBe("/notes/21");
	expect(history.state).toMatchObject({ action: "note.open", args: { id: 21 } });
});
