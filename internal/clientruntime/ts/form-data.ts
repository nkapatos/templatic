/** submitField selects the runtime's submission ID input. */
export const submitField = 'input[name="_tc_submit"]';

/** formBody encodes successful controls with native URL-encoded form semantics. */
export function formBody(entries: Iterable<[string, FormDataEntryValue]>): string {
	const crlf = (v: string): string => v.replace(/\r\n|\r|\n/g, "\r\n");
	const out = new URLSearchParams();
	for (const [name, value] of entries) {
		out.append(crlf(name), crlf(value instanceof File ? value.name : value));
	}
	return out.toString();
}
