import { Modal } from "bootstrap";
import { defineHook } from "templatic";

// The modal's args name its form's command. The data API opens it; the
// hook closes it and clears the form after the command succeeds.
defineHook<string>("report-modal", {
	mounted({ el, args, on }) {
		const form = el.querySelector("form");
		on("command", (d) => {
			if (d.action !== args || d.phase !== "ok") return;
			Modal.getInstance(el)?.hide();
			form?.reset();
		});
	},
	destroyed({ el }) {
		Modal.getInstance(el)?.dispose();
	},
});
