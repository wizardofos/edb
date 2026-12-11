import type { Snapshot } from './api.js';

export type LiveStatus = 'connecting' | 'live' | 'stale' | 'offline';

/**
 * Reactive connection to /api/live. The browser's EventSource reconnects on
 * its own; status turns "stale" when no message arrived for a while.
 */
export class LiveStream {
	snapshot = $state<Snapshot | null>(null);
	status = $state<LiveStatus>('connecting');

	#source: EventSource | null = null;
	#lastMessage = 0;
	#timer: ReturnType<typeof setInterval> | undefined;

	start() {
		if (this.#source) return;
		const es = new EventSource('/api/live');
		this.#source = es;

		es.addEventListener('snapshot', (e) => {
			const s = JSON.parse((e as MessageEvent<string>).data) as Snapshot;
			this.snapshot = s;
			this.#lastMessage = Date.now();
			this.status = s.connected ? 'live' : 'offline';
		});
		es.onerror = () => {
			this.status = es.readyState === EventSource.CLOSED ? 'offline' : 'connecting';
		};

		this.#timer = setInterval(() => {
			if (this.status === 'live' && Date.now() - this.#lastMessage > 10_000) this.status = 'stale';
		}, 2_000);
	}

	stop() {
		this.#source?.close();
		this.#source = null;
		clearInterval(this.#timer);
	}
}
