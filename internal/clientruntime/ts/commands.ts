import { pushEntry } from "./nav";
import { emit, isReady, onReady, readConfig, sessionID } from "./tc";

/** Payload is what a command carries: its JSON args. */
export interface Payload {
	args?: unknown;
}

interface CommandBody extends Payload {
	sid: string;
	action: string;
	submit?: string;
}

/** ResultEnvelope carries a result, an in-place URL change or a new document URL. */
export interface ResultEnvelope {
	result?: unknown;
	url?: string;
	replace?: boolean;
	redirect?: string;
}

/** ReplayPair is the receipt stored on a pushed history entry; tc is the pair format version. */
export interface ReplayPair {
	tc: number;
	action: string;
	args?: unknown;
}

const HISTORY_VERSION = 1;

/** CommandError is what send rejects with; status is the HTTP status (0 for a network error). */
export class CommandError extends Error {
	readonly status: number;
	readonly fields: Readonly<Record<string, string>>;
	readonly formError: string;
	constructor(action: string, status: number, input?: { fields?: Record<string, string>; formError?: string }) {
		const fields = input?.fields ?? {};
		const formError = input?.formError ?? "";
		super(formError || Object.values(fields)[0] || `live: command ${action} failed (${status})`);
		this.name = "CommandError";
		this.status = status;
		this.fields = fields;
		this.formError = formError;
	}
}

async function failure(action: string, res: Response): Promise<CommandError> {
	if (res.status !== 400 && res.status !== 409 && res.status >= 400 && res.status < 500) {
		// a handler's StatusError: its plain-text message is the form's error
		try {
			const text = (await res.text()).trim();
			if (text) return new CommandError(action, res.status, { formError: text });
		} catch {
			// no readable body: the bare status stands
		}
		return new CommandError(action, res.status);
	}
	if (res.status !== 400) return new CommandError(action, res.status);
	try {
		const env = (await res.json()) as { error?: { message?: string; fields?: Record<string, string> } };
		return new CommandError(action, 400, { fields: env.error?.fields, formError: env.error?.message });
	} catch {
		return new CommandError(action, 400); // a plain-text 400 (bad payload): nothing to mark
	}
}

/** pairOf reads the replay pair off a history entry, or null when the entry is not ours. */
export function pairOf(state: unknown): ReplayPair | null {
	if (typeof state !== "object" || state === null) return null;
	const candidate = state as { tc?: unknown; action?: unknown; form?: unknown; post?: unknown };
	if (candidate.tc !== HISTORY_VERSION || typeof candidate.action !== "string") return null;
	if (candidate.form !== undefined || candidate.post !== undefined) return null;
	return state as ReplayPair;
}

/** NavRecord is the URL layer's last navigation decision. */
export interface NavRecord {
	decision: "push" | "replace" | "replay" | "reload" | "ignored";
	url: string;
}
let lastNav: NavRecord = { decision: "ignored", url: "" };

/** recordNav records a navigation decision and emits nav for push, replace and replay. */
export function recordNav(decision: NavRecord["decision"], url: string): void {
	lastNav = { decision, url };
	if (decision === "push" || decision === "replace" || decision === "replay") emit("nav", { url });
}

/** lastNavRecord returns the last navigation decision. */
export function lastNavRecord(): NavRecord {
	return { ...lastNav };
}

function emitError(action: string, err: CommandError): void {
	emit("command", { action, phase: "error", status: err.status, formError: err.formError, fields: err.fields });
}

function reportSuccess(action: string, res: Response, opts?: FormPostOptions): void {
	emit("command", { action, phase: "ok", status: res.status });
	const next = res.headers?.get("X-TC-Submit");
	if (next) opts?.onSubmit?.(next);
}

/** SendOptions tunes a dispatch for the runtime's internal replays. */
export interface SendOptions {
	/** navHandled makes send resolve with the whole envelope; the caller applies the url. */
	navHandled?: boolean;
	/** noReload rejects on 409 (session gone) instead of reloading. */
	noReload?: boolean;
	/** submit is the form's submission id, sent beside the payload so history replays never carry it. */
	submit?: string;
	/** onSubmit receives the fresh submission id a successful form command answers with. */
	onSubmit?: (id: string) => void;
}

// Sends queued until the session is ready; each entry rejects its promise and leaves the ready queue.
const pending = new Set<() => void>();

function whenReady(fire: () => void, abort: () => void): void {
	if (isReady()) {
		fire();
		return;
	}
	const cancel = onReady(() => {
		pending.delete(entry);
		fire();
	});
	const entry = (): void => {
		cancel();
		abort();
	};
	pending.add(entry);
}

/** abandonPending rejects every queued send and form post. */
export function abandonPending(): void {
	for (const abort of [...pending]) {
		pending.delete(abort);
		abort();
	}
}

/** send raises a command once the session is ready and resolves with the handler's result (null if none). */
export function send(action: string, args?: unknown, opts?: SendOptions): Promise<unknown> {
	return raise(action, args === undefined ? {} : { args }, opts);
}

function raise(action: string, payload: Payload, opts?: SendOptions): Promise<unknown> {
	return new Promise((resolve, reject) => {
		const fire = (): void => {
			const cfg = readConfig();
			const body: CommandBody = { sid: sessionID(), action, ...payload };
			if (opts?.submit) body.submit = opts.submit;
			emit("command", { action, phase: "sent" });
			void fetch(cfg.commands, {
				method: "POST",
				headers: { "Content-Type": "application/json" },
				body: JSON.stringify(body),
			}).then(async (res) => {
				if (res.status === 409) {
					// unknown session: reload re-renders and reconnects; the promise still rejects
					const err = new CommandError(action, 409);
					emitError(action, err);
					if (!opts?.noReload) location.reload();
					reject(err);
					return;
				}
				if (!res.ok) {
					const err = await failure(action, res);
					emitError(action, err);
					reject(err);
					return;
				}
				reportSuccess(action, res, opts);
				if (res.status === 204) {
					resolve(opts?.navHandled ? { result: null } : null);
					return;
				}
				let envelope: ResultEnvelope;
				try {
					envelope = (await res.json()) as ResultEnvelope;
				} catch {
					resolve(opts?.navHandled ? { result: null } : null);
					return;
				}
				if (!opts?.navHandled) {
					if (typeof envelope.redirect === "string") followRedirect(envelope.redirect);
					else if (typeof envelope.url === "string") applyPush(action, payload, envelope.url, envelope.replace);
				}
				resolve(opts?.navHandled ? envelope : (envelope.result ?? null));
			}, () => {
				const err = new CommandError(action, 0);
				emitError(action, err);
				reject(err);
			});
		};

		whenReady(fire, () => reject(new CommandError(action, 0)));
	});
}

/** FormPostOptions tunes postForm. */
export interface FormPostOptions {
	/** onSubmit receives the fresh submission id a successful form POST answers with. */
	onSubmit?: (id: string) => void;
}

/** postForm POSTs a form to its own url with the session in X-TC-Sid; X-TC-Redirect moves the page, a bare redirect rejects with status 0. */
export function postForm(action: string, url: string, body: FormData | string, opts?: FormPostOptions): Promise<ResultEnvelope> {
	return new Promise((resolve, reject) => {
		const fire = (): void => {
			const headers: Record<string, string> = { "X-TC-Sid": sessionID(), "X-TC-Form": "1", "X-TC-Action": action };
			if (typeof body === "string") headers["Content-Type"] = "application/x-www-form-urlencoded";
			emit("command", { action, phase: "sent" });
			void fetch(url, { method: "POST", headers, body, redirect: "manual" }).then(async (res) => {
				if (res.type === "opaqueredirect" || (res.status >= 300 && res.status < 400)) {
					const err = new CommandError(action, 0);
					emitError(action, err);
					reject(err);
					return;
				}
				if (!res.ok) {
					const err = await failure(action, res);
					emitError(action, err);
					reject(err);
					return;
				}
				reportSuccess(action, res, opts);
				const target = res.headers?.get("X-TC-Redirect");
				if (target) {
					resolve({ redirect: target });
					return;
				}
				if (res.status === 204) {
					resolve({});
					return;
				}
				try {
					resolve((await res.json()) as ResultEnvelope);
				} catch {
					resolve({});
				}
			}, () => {
				const err = new CommandError(action, 0);
				emitError(action, err);
				reject(err);
			});
		};
		whenReady(fire, () => reject(new CommandError(action, 0)));
	});
}

/** followRedirect loads a document without creating a command replay entry. */
export function followRedirect(url: string, replace = false): void {
	try {
		const target = new URL(url, location.href);
		if (target.origin !== location.origin) {
			recordNav("ignored", url);
			return;
		}
		recordNav("reload", target.href);
		if (replace) location.replace(target.href);
		else location.assign(target.href);
	} catch (err) {
		recordNav("ignored", url);
		console.warn(`tc: redirect failed for ${url}`, err);
	}
}

/**
 * applyPush pushes a server-declared same-origin URL with its receipt; other origins are refused and recorded.
 * It replaces the current entry instead when replace is set or the URL is the current one.
 */
export function applyPush(action: string, payload: Payload, url: string, replace?: boolean): void {
	try {
		const target = new URL(url, location.href);
		if (target.origin !== location.origin) {
			recordNav("ignored", url);
			console.warn(`tc: refusing cross-origin push ${url}`);
			return;
		}
		const pair: ReplayPair = { tc: HISTORY_VERSION, action, ...payload };
		if (replace || target.href === location.href) {
			history.replaceState(pair, "", target.href);
			recordNav("replace", target.href);
		} else {
			pushEntry(pair, target.href);
			recordNav("push", target.href);
		}
	} catch (err) {
		recordNav("ignored", url);
		console.warn(`tc: pushState failed for ${url}`, err);
	}
}

/** submitKey returns a fresh run-once key for this session: a send or form submission carrying it runs at most once. */
export function submitKey(): string {
	// getRandomValues, unlike randomUUID, exists outside secure contexts (plain HTTP to a LAN host)
	const bytes = crypto.getRandomValues(new Uint8Array(16));
	return `c.${sessionID()}.` + Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");
}
