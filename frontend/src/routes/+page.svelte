<script lang="ts">
	import { onMount } from 'svelte';
	import LiveChart, { type Point } from '#lib/components/LiveChart.svelte';
	import PowerFlow from '#lib/components/PowerFlow.svelte';
	import { cubic, fixed, kwh, power } from '#lib/format.js';
	import { LiveStream, type LiveStatus } from '#lib/live.svelte.js';

	const WINDOW_MS = 10 * 60_000;

	const live = new LiveStream();
	let points = $state<Point[]>([]);
	let now = $state(Date.now());

	onMount(() => {
		live.start();
		const tick = setInterval(() => (now = Date.now()), 1000);

		// Seed the chart with the last minutes from the database.
		const ctrl = new AbortController();
		fetch(`/api/power/recent?minutes=${WINDOW_MS / 60_000}&points=600`, { signal: ctrl.signal })
			.then((r) => (r.ok ? r.json() : []))
			.then((rows: { time: string; delivered_kw: number; returned_kw: number }[]) => {
				const seeded = rows.map((r) => ({ t: Date.parse(r.time), delivered: r.delivered_kw, returned: r.returned_kw }));
				const first = points[0]?.t ?? Infinity;
				points = [...seeded.filter((p) => p.t < first), ...points];
			})
			.catch(() => {});

		return () => {
			live.stop();
			clearInterval(tick);
			ctrl.abort();
		};
	});

	// Append each live snapshot to the chart, once per reading.
	$effect(() => {
		const s = live.snapshot;
		if (!s?.connected) return;
		const t = Date.parse(s.time);
		const last = points[points.length - 1];
		if (last && t <= last.t) return;
		const cutoff = Date.now() - WINDOW_MS - 10_000;
		points = [...points.filter((p) => p.t >= cutoff), { t, delivered: s.delivered_kw, returned: s.returned_kw }];
	});

	const statusText: Record<LiveStatus, string> = {
		connecting: 'Connecting…',
		live: 'Live',
		stale: 'No recent data',
		offline: 'Meter offline'
	};

	let s = $derived(live.snapshot);
	let active = $derived(live.status === 'live' && !!s?.connected);
	let net = $derived(s?.net_kw ?? 0);
	let exporting = $derived(net < -0.005);
	let hero = $derived(power(net));
	let phases = $derived(s?.phases ?? []);
</script>

<div class="grid gap-4 lg:grid-cols-3">
	<!-- Hero: what the house is doing right now -->
	<section class="bg-card min-w-0 rounded-2xl border p-5 shadow-sm sm:p-6 lg:col-span-3">
		<div class="flex items-center justify-between">
			<h1 class="text-muted-foreground text-sm font-medium">Right now</h1>
			<span class="text-muted-foreground flex items-center gap-2 text-xs" aria-live="polite">
				<span
					class="size-2 rounded-full {live.status === 'live'
						? 'bg-export animate-pulse'
						: live.status === 'connecting'
							? 'bg-muted-foreground'
							: 'bg-red-500'}"
				></span>
				{statusText[live.status]}
			</span>
		</div>

		<div class="mt-1 grid items-center gap-6 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
			<div>
				<p class="flex items-baseline gap-2">
					<span class="text-6xl font-semibold tracking-tight tabular-nums">{active ? hero.value : '–'}</span>
					<span class="text-muted-foreground text-2xl">{hero.unit}</span>
				</p>
				<p class="mt-2 flex items-center gap-2 text-sm">
					<span class="size-2.5 rounded-full {exporting ? 'bg-export' : 'bg-import'}"></span>
					{#if !active}
						<span class="text-muted-foreground">{s?.error ?? 'Waiting for the meter'}</span>
					{:else if exporting}
						Returning to the grid
					{:else}
						Taking from the grid
					{/if}
				</p>
				{#if s?.tariff}
					<p class="text-muted-foreground mt-1 text-xs">Tariff {s.tariff === 1 ? 'low (1)' : 'normal (2)'}</p>
				{/if}
			</div>
			<PowerFlow netKW={net} gasFlow={s?.gas?.flow_m3_per_hour ?? null} {active} />
		</div>
	</section>

	<!-- Rolling chart -->
	<section class="bg-card min-w-0 rounded-2xl border p-5 shadow-sm lg:col-span-2">
		<div class="mb-3 flex items-baseline justify-between">
			<h2 class="text-sm font-medium">Last 10 minutes</h2>
			<span class="text-muted-foreground hidden text-xs sm:inline">above zero: from grid · below: to grid</span>
		</div>
		<LiveChart {points} windowMs={WINDOW_MS} {now} />
	</section>

	<!-- Meter details -->
	<section class="bg-card flex min-w-0 flex-col gap-5 rounded-2xl border p-5 shadow-sm">
		<div>
			<h2 class="text-sm font-medium">Phases</h2>
			{#if phases.length}
				<table class="mt-2 w-full text-sm tabular-nums">
					<thead class="text-muted-foreground text-xs">
						<tr><th class="py-1 text-left font-normal"></th><th class="text-right font-normal">Power</th><th class="text-right font-normal">Current</th><th class="text-right font-normal">Voltage</th></tr>
					</thead>
					<tbody>
						{#each phases as p (p.name)}
							{@const pnet = (p.delivered_kw ?? 0) - (p.returned_kw ?? 0)}
							<tr class="border-t">
								<td class="text-muted-foreground py-1.5">{p.name}</td>
								<td class="text-right">
									<span class="mr-1 inline-block size-1.5 rounded-full align-middle {pnet < 0 ? 'bg-export' : 'bg-import'}"></span>{power(pnet).value} {power(pnet).unit}
								</td>
								<td class="text-right">{p.current_a != null ? `${fixed(p.current_a, 0)} A` : '–'}</td>
								<td class="text-right">{p.voltage_v != null ? `${fixed(p.voltage_v, 0)} V` : '–'}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{:else}
				<p class="text-muted-foreground mt-2 text-sm">–</p>
			{/if}
		</div>

		<div class="grid grid-cols-2 gap-4 border-t pt-4">
			<div>
				<h3 class="text-muted-foreground flex items-center gap-1.5 text-xs"><span class="bg-import size-1.5 rounded-full"></span>Meter, from grid</h3>
				<p class="mt-1 text-lg font-semibold tabular-nums">{s?.delivered_total_kwh != null ? kwh(s.delivered_total_kwh) : '–'} <span class="text-muted-foreground text-sm font-normal">kWh</span></p>
			</div>
			<div>
				<h3 class="text-muted-foreground flex items-center gap-1.5 text-xs"><span class="bg-export size-1.5 rounded-full"></span>Meter, to grid</h3>
				<p class="mt-1 text-lg font-semibold tabular-nums">{s?.returned_total_kwh != null ? kwh(s.returned_total_kwh) : '–'} <span class="text-muted-foreground text-sm font-normal">kWh</span></p>
			</div>
			<div class="col-span-2">
				<h3 class="text-muted-foreground flex items-center gap-1.5 text-xs"><span class="bg-gas size-1.5 rounded-full"></span>Gas meter</h3>
				<p class="mt-1 text-lg font-semibold tabular-nums">{s?.gas ? cubic(s.gas.value_m3) : '–'} <span class="text-muted-foreground text-sm font-normal">m³</span></p>
			</div>
		</div>
	</section>
</div>
