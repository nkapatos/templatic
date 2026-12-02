import { defineHook } from "templatic";

// After a successful command the runtime leaves the form's fields as they
// are; the hooked element's form is cleared and its first field focused
// when the command named by args succeeds, so the next entry starts blank.
defineHook<string>("reset-on-ok", {
	mounted({ el, args, on }) {
		on("command", (d) => {
			if (d.action !== args || d.phase !== "ok") return;
			const form = el.querySelector("form");
			form?.reset();
			form?.querySelector<HTMLElement>("input, textarea, select")?.focus();
		});
	},
});
