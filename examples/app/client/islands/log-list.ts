// The log-list island: every row of the log in a TanStack Virtual list. Only
// the rows in view are in the DOM. The log is a bound collection: the server
// sends each new row, and the runtime hands the island a new array per frame.

import { html, type PropertyValues } from "lit";
import { createRef, ref } from "lit/directives/ref.js";
import { VirtualizerController } from "@tanstack/lit-virtual";
import { LogListBase } from "templatic/islands/log-list.base";
import type { Row } from "templatic/islands/log-list.types";

const rowHeight = 28;

// levelClass matches levelClass in internal/monitor/pages.templ.
const levelClass: Record<string, string> = {
	warn: "text-amber-700 dark:text-amber-400",
	error: "text-red-700 dark:text-red-400",
};

customElements.define(
	"log-list",
	class extends LogListBase {
		viewport = createRef<HTMLDivElement>();
		virtual = new VirtualizerController<HTMLDivElement, HTMLElement>(this, {
			getScrollElement: () => this.viewport.value ?? null,
			count: 0,
			estimateSize: () => rowHeight,
			getItemKey: (i) => this.rows()[i]?.id ?? i,
			overscan: 10,
		});

		rows(): Row[] {
			return this.props?.rows ?? [];
		}

		// Each bind push assigns a new props object, so the count follows every change.
		protected willUpdate(changed: PropertyValues<this>): void {
			super.willUpdate(changed);
			this.virtual.setOptions({ count: this.rows().length });
		}

		protected render(): unknown {
			const rows = this.rows();
			const v = this.virtual.getVirtualizer();
			return html`
				<p class="mt-4 text-sm text-slate-500 dark:text-slate-400">${rows.length.toLocaleString()} rows, newest first</p>
				<div class="mt-2 h-112 overflow-auto rounded-md border border-slate-200 [contain:strict] dark:border-slate-700" ${ref(this.viewport)}>
					<ol class="relative font-mono text-[13px] leading-7" style="height: ${v.getTotalSize()}px">
						${v.getVirtualItems().map((item) => {
							const r = rows[item.index]!;
							return html`<li class="absolute inset-x-0 top-0 flex h-7 gap-4 whitespace-nowrap px-2" style="transform: translateY(${item.start}px)">
								<span class="w-18 text-slate-500">#${r.id}</span><span>${r.at}</span><span class="w-12 ${levelClass[r.level] ?? ""}">${r.level}</span><span>${r.text}</span>
							</li>`;
						})}
					</ol>
				</div>
			`;
		}
	},
);
