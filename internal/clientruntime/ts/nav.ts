// One navigation runs at a time; of those that arrive meanwhile only the newest waits.
let running = false;
let waiting: { run: () => Promise<unknown>; done: (v: undefined) => void; go: () => void } | null = null;

/** navigate runs a navigation after the one in flight settles; one dropped for a newer arrival resolves undefined. */
export function navigate<T>(run: () => Promise<T>): Promise<T | undefined> {
	return new Promise<T | undefined>((resolve, reject) => {
		const go = (): void => {
			running = true;
			run().then(resolve, reject).finally(() => {
				running = false;
				const next = waiting;
				waiting = null;
				next?.go();
			});
		};
		if (!running) {
			go();
			return;
		}
		waiting?.done(undefined);
		waiting = { run, done: resolve as (v: undefined) => void, go };
	});
}
