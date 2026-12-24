import { Idiomorph } from "idiomorph";

import { applyOps, applyReset, forget, shown, subscribeShown, type GapHandler, type Op } from "./collections";
import { catchUp, reconcileReady, unsubscribeUnused } from "./subscribe";
import { subscribeUsed } from "./uses";
import { abandonPending } from "./commands";
import { applyDev, type DevFrame } from "./dev";
import { markupInserted, morphCallbacks } from "./markup";
import { CELL_ATTR_MARKER, CELL_ATTR_PREFIX, CELL_MARKER, REGION_MARKER } from "./live-markers";
import { emit, endSession, markReady, recordLive, setLatestCell, setPageToken, tcPhase } from "./tc";

/** WireEvent is one server event frame. */
export interface WireEvent {
	kind: string;
	topic?: string;
	v?: unknown;
	html?: string;
	/** viewVersion orders swaps rendered specifically for a session. */
	viewVersion?: number;
	/** ver is the collection version after an ops batch, or of a reset. */
	ver?: number;
	/** ops carry html for a rendered collection. */
	ops?: Op[];
	what?: string;
	css?: Record<string, string>;
	message?: string;
	/** reason says why a resync ended the session. */
	reason?: string;
	/** token replaces the page token for the next reconnect. */
	token?: string;
}

/** SwappedCallback is told which region was swapped or which collection container changed. */
export type SwappedCallback = (root: Element) => void;

// Arrival order, so a swap and a later op on a container inside it apply in that order (#43).
let pending: WireEvent[] = [];
let swappedCallback: SwappedCallback | null = null;
let flushScheduled = false;
let holds = 0;
const swapFloors = new Map<string, number>();

/** holdUpdates pauses DOM updates while a GET navigation changes the session's address. */
export function holdUpdates(): () => void {
	holds++;
	return () => {
		holds--;
		if (holds === 0 && pending.length > 0) scheduleFlush();
	};
}

function regionTopics(root: Element): Set<string> {
	const topics = new Set<string>();
	for (const region of root.querySelectorAll(`[${REGION_MARKER}]`)) topics.add(region.getAttribute(REGION_MARKER)!);
	const own = root.getAttribute(REGION_MARKER);
	if (own) topics.add(own);
	return topics;
}

/** navigationCommitted reconciles subscriptions and excludes old views of the navigated regions. */
export function navigationCommitted(root: Element, floor: number): void {
	for (const topic of regionTopics(root)) swapFloors.set(topic, floor);
	const present = regionTopics(document.documentElement);
	for (const topic of swapFloors.keys()) {
		if (!present.has(topic)) swapFloors.delete(topic);
	}
	for (const [topic, ver] of shown(root)) catchUp(topic, ver);
	reconcileMarkup(root);
	unsubscribeUnused();
}

// A container that missed ops, such as one a racing region swap rolled back, asks for them from the version it holds.
let gapHandler: GapHandler = catchUp;

/** onSwapped sets the callback run after a region swap or a collection change. */
export function onSwapped(fn: SwappedCallback): void {
	swappedCallback = fn;
}

/** onCollectionGap sets what runs when a collection container missed ops. */
export function onCollectionGap(fn: GapHandler): void {
	gapHandler = fn;
}

/** apply queues a wire event; cell, swap, ops and reset are flushed per animation frame, in arrival order. */
export function apply(ev: WireEvent): void {
	switch (ev.kind) {
		case "cell":
			if (!ev.topic) return;
			break;
		case "swap":
			if (!ev.topic || typeof ev.html !== "string") return;
			break;
		case "ops":
			if (!ev.topic || typeof ev.ver !== "number" || !Array.isArray(ev.ops)) return;
			break;
		case "reset":
			if (!ev.topic || typeof ev.ver !== "number" || typeof ev.html !== "string") return;
			break;
		case "ready":
			markReady();
			reconcileReady();
			return;
		case "token":
			if (ev.token) setPageToken(ev.token);
			return;
		case "resync": {
			const reason = ev.reason ?? "lost";
			recordLive("resync", reason);
			abandonPending();
			if (endSession(reason)) return;
			if (reason === "refused") {
				// a refusal is not transient: reloading or reconnecting asks again for the same answer
				console.warn(`tc: live refused; the page stays without a live connection`);
				return;
			}
			location.reload();
			return;
		}
		case "dev":
			applyDev(ev as DevFrame);
			return;
		default:
			return;
	}
	pending.push(ev);
	scheduleFlush();
}

// A hidden tab runs no animation frames, so its queue flushes on a timer and when the tab shows again.
function scheduleFlush(): void {
	if (flushScheduled || holds > 0) return;
	flushScheduled = true;
	const run = (): void => {
		if (!flushScheduled) return;
		flushScheduled = false;
		if (holds === 0) flush();
	};
	if (document.hidden) setTimeout(run, 0);
	else requestAnimationFrame(run);
}

document.addEventListener("visibilitychange", () => {
	if (flushScheduled && holds === 0) {
		flushScheduled = false;
		flush();
	}
});

// A throwing tcBind, morph or hook must neither block later events nor stay queued (it would re-throw every frame).
function flush(): void {
	const batch = pending.filter(ev => ev.kind !== "swap" || ev.viewVersion === undefined ||
		ev.viewVersion > (swapFloors.get(ev.topic!) ?? -1));
	pending = [];
	let structureChanged = false;
	// cells and swaps are latest-wins: one superseded by a later one of its kind and topic is skipped
	const last = new Map<string, number>();
	batch.forEach((ev, i) => {
		if (ev.kind === "cell" || ev.kind === "swap") last.set(`${ev.kind}\0${ev.topic}`, i);
	});
	batch.forEach((ev, i) => {
		const topic = ev.topic!;
		if ((ev.kind === "cell" || ev.kind === "swap") && last.get(`${ev.kind}\0${topic}`) !== i) return;
		try {
			switch (ev.kind) {
				case "cell":
					deliverCell(topic, ev.v, ev.ver);
					break;
				case "swap":
					morph(topic, ev.html!);
					structureChanged = true;
					break;
				case "ops":
				case "reset": {
					const changed = ev.kind === "ops"
						? applyOps(topic, ev.ver!, ev.ops!, gapHandler)
						: applyReset(topic, ev.ver!, ev.html!);
					for (const container of changed) {
						swappedCallback?.(container);
						subscribeShown(container);
						subscribeUsed(container);
						structureChanged = true;
					}
					break;
				}
			}
		} catch (err) {
			console.error(`tc: ${ev.kind} failed for ${topic} — later updates still apply; window.tcState() carries the record`, err);
			tcPhase("live", err);
		}
	});
	if (structureChanged) unsubscribeUnused();
}

function deliverCell(topic: string, value: unknown, version?: number): void {
	setLatestCell(topic, value, version);
	for (const el of document.querySelectorAll(`[${CELL_MARKER}="${topic}"]`)) {
		el.textContent = renderValue(value);
	}
	for (const el of document.querySelectorAll(`[${CELL_ATTR_MARKER}]`)) {
		applyCellAttrs(el, topic, value);
	}
	emit("cell", { topic, value });
}

function morph(topic: string, html: string): void {
	const region = document.querySelector(`[${REGION_MARKER}="${topic}"]`);
	if (!region) return;
	emit("swap:before", { topic, el: region });
	// innerHTML keeps the region marker; outerHTML would replace it and the next swap would find nothing.
	Idiomorph.morph(region, html, { morphStyle: "innerHTML", callbacks: morphCallbacks });
	reconcileMarkup(region);
	emit("swap:after", { topic, el: region });
}

function reconcileMarkup(region: Element): void {
	forget(region);
	subscribeShown(region);
	subscribeUsed(region);
	markupInserted(region);
	swappedCallback?.(region);
}

// The Go allowlist is re-checked so hand-written markup cannot turn a cell into a URL, style or script sink.
const BINDABLE = /^(class|value|data-(?!tc-)[a-z0-9_.-]+|aria-[a-z0-9_.-]+)$/;

/** AttrTarget is the element surface applyCellAttrs touches. */
export interface AttrTarget {
	getAttributeNames(): string[];
	getAttribute(name: string): string | null;
	setAttribute(name: string, value: string): void;
	removeAttribute(name: string): void;
}

/** applyCellAttrs writes value into el's attributes bound to topic (empty removes) and returns the count written. */
export function applyCellAttrs(el: AttrTarget, topic: string, value: unknown): number {
	let n = 0;
	for (const name of el.getAttributeNames()) {
		if (!name.startsWith(CELL_ATTR_PREFIX) || el.getAttribute(name) !== topic) continue;
		const attr = name.slice(CELL_ATTR_PREFIX.length);
		if (!BINDABLE.test(attr)) {
			console.warn(`tc: refusing cell binding to attribute ${attr}`);
			continue;
		}
		const text = renderValue(value);
		if (text === "") el.removeAttribute(attr);
		else el.setAttribute(attr, text);
		if (attr === "value" && "value" in el) (el as unknown as { value: string }).value = text;
		n++;
	}
	return n;
}

// Must match the server's first-paint render rule character for character, or text changes on first publish.
function renderValue(v: unknown): string {
	if (v == null) return "";
	if (typeof v === "string") return v;
	if (typeof v === "number" || typeof v === "boolean") return String(v);
	return JSON.stringify(v);
}
