const PROPS_SCRIPT = ":scope > script[type='application/tc-props']";

/** readProps parses a component's server-rendered props payload. */
export function readProps<T>(el: Element): T | null {
	const script = el.querySelector(PROPS_SCRIPT);
	if (!script?.textContent?.trim()) return null;
	try {
		return JSON.parse(script.textContent) as T;
	} catch (err) {
		console.warn("tc: bad props payload", err);
		return null;
	}
}

export function clearPropsScript(el: Element): void {
	el.querySelector(PROPS_SCRIPT)?.remove();
}
