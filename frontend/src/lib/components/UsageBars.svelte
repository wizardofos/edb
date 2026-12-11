<script lang="ts">
	import type { PeriodBucket, PeriodData } from '#lib/api.js';
	import { cubic, fixed, kwh } from '#lib/format.js';
	import { labels } from '#lib/period.js';

	interface Props {
		data: PeriodData;
		/** energy: import up, export down. gas: one series up. */
		series: 'energy' | 'gas';
	}
	let { data, series }: Props = $props();

	let width = $state(640);
	const height = 240;
	const m = { top: 20, right: 8, bottom: 24, left: 44 };
	const innerH = height - m.top - m.bottom;
	let innerW = $derived(Math.max(10, width - m.left - m.right));

	let fmt = $derived(labels(data.tz));
	let buckets = $derived(data.buckets);
	let n = $derived(Math.max(1, buckets.length));

	const up = (b: PeriodBucket) => (series === 'gas' ? b.gas_m3 : b.delivered_kwh);
	const down = (b: PeriodBucket) => (series === 'gas' ? 0 : b.returned_kwh);
	const unit = $derived(series === 'gas' ? 'm³' : 'kWh');

	let scale = $derived.by(() => {
		let hi = 0;
		let lo = 0;
		for (const b of buckets) {
			hi = Math.max(hi, up(b));
			lo = Math.min(lo, -down(b));
		}
		return nice(lo, hi);
	});

	function nice(lo: number, hi: number) {
		const span = Math.max(hi - lo, series === 'gas' ? 0.1 : 0.5);
		const raw = span / 4;
		const mag = 10 ** Math.floor(Math.log10(raw));
		const step = [1, 2, 2.5, 5, 10].map((f) => f * mag).find((s) => s >= raw) ?? raw;
		const min = Math.floor(lo / step + 1e-9) * step;
		const max = Math.max(Math.ceil(hi / step - 1e-9) * step, min + step);
		const ticks: number[] = [];
		for (let v = min; v <= max + step / 2; v += step) ticks.push(Math.round(v * 1e6) / 1e6);
		const digits = step >= 1 ? 0 : step >= 0.1 ? 1 : 2;
		return { min, max, ticks, digits };
	}

	const ys = (v: number) => m.top + (1 - (v - scale.min) / (scale.max - scale.min)) * innerH;
	let slot = $derived(innerW / n);
	let barW = $derived(Math.max(2, slot - Math.max(2, slot * 0.28)));
	const bx = (i: number) => m.left + i * slot + (slot - barW) / 2;

	// A bar anchored at the zero line with a 4 px rounded data end.
	function bar(x: number, w: number, from: number, to: number): string {
		const h = Math.abs(to - from);
		if (h < 0.5) return '';
		const r = Math.min(4, w / 2, h);
		if (to < from) {
			// grows upward: rounded top
			return `M${x},${from}V${to + r}Q${x},${to} ${x + r},${to}H${x + w - r}Q${x + w},${to} ${x + w},${to + r}V${from}Z`;
		}
		return `M${x},${from}V${to - r}Q${x},${to} ${x + r},${to}H${x + w - r}Q${x + w},${to} ${x + w},${to - r}V${from}Z`;
	}

	// About one label per 36 px.
	let every = $derived(Math.max(1, Math.ceil(n / Math.max(1, Math.floor(innerW / 36)))));

	let hover = $state<number | null>(null);
	let hb = $derived(hover != null ? buckets[hover] : undefined);
</script>

<div class="relative w-full min-w-0" bind:clientWidth={width}>
	<svg
		{width}
		{height}
		viewBox="0 0 {width} {height}"
		class="absolute inset-x-0 top-0 block select-none"
		role="img"
		aria-label="{series === 'gas' ? 'Gas' : 'Electricity'} {data.bucket === 'hour' ? 'per hour' : data.bucket === 'day' ? 'per day' : 'per month'}"
		onpointerleave={() => (hover = null)}
	>
		<g class="text-[11px]">
			<text x={m.left - 8} y="10" text-anchor="end" class="fill-muted-foreground">{unit}</text>
			{#each scale.ticks as v (v)}
				<line x1={m.left} x2={width - m.right} y1={ys(v)} y2={ys(v)} class={v === 0 ? 'stroke-foreground/35' : 'stroke-border'} />
				<text x={m.left - 8} y={ys(v)} dy="0.32em" text-anchor="end" class="fill-muted-foreground tabular-nums">
					{v === 0 ? '0' : (v < 0 ? '−' : '') + fixed(Math.abs(v), scale.digits)}
				</text>
			{/each}
			{#each buckets as b, i (b.start)}
				{#if i % every === 0}
					<text x={m.left + (i + 0.5) * slot} y={height - 6} text-anchor="middle" class="fill-muted-foreground tabular-nums">
						{fmt.tick(b, data.bucket)}
					</text>
				{/if}
			{/each}
		</g>

		{#each buckets as b, i (b.start)}
			{@const dim = hover != null && hover !== i}
			<g opacity={dim ? 0.45 : 1}>
				<path d={bar(bx(i), barW, ys(0), ys(up(b)))} class={series === 'gas' ? 'fill-gas' : 'fill-import'} />
				{#if series === 'energy'}
					<path d={bar(bx(i), barW, ys(0), ys(-down(b)))} class="fill-export" />
				{/if}
			</g>
			<!-- Hit target: the whole slot, taller than the bar -->
			<rect
				x={m.left + i * slot}
				y={m.top}
				width={slot}
				height={innerH}
				fill="transparent"
				role="presentation"
				onpointerenter={() => (hover = i)}
			/>
		{/each}
	</svg>
	<div style:height="{height}px"></div>

	{#if hb && hover != null}
		{@const left = Math.min(Math.max(m.left + (hover + 0.5) * slot, 90), width - 90)}
		<div class="bg-card pointer-events-none absolute top-0 z-10 -translate-x-1/2 rounded-lg border px-3 py-2 text-xs shadow-md" style:left="{left}px">
			<div class="text-muted-foreground">{fmt.long(hb, data.bucket)}</div>
			{#if !hb.has_data}
				<div class="mt-1">No data</div>
			{:else if series === 'gas'}
				<div class="mt-1 flex items-center gap-2"><span class="bg-gas size-2 rounded-full"></span>Gas <span class="ml-auto pl-3 font-medium tabular-nums">{cubic(hb.gas_m3)} m³</span></div>
			{:else}
				<div class="mt-1 flex items-center gap-2"><span class="bg-import size-2 rounded-full"></span>From grid <span class="ml-auto pl-3 font-medium tabular-nums">{kwh(hb.delivered_kwh)} kWh</span></div>
				<div class="mt-0.5 flex items-center gap-2"><span class="bg-export size-2 rounded-full"></span>To grid <span class="ml-auto pl-3 font-medium tabular-nums">{kwh(hb.returned_kwh)} kWh</span></div>
				<div class="text-muted-foreground mt-1 flex border-t pt-1">Net <span class="text-foreground ml-auto pl-3 font-medium tabular-nums">{kwh(hb.net_kwh)} kWh</span></div>
			{/if}
		</div>
	{/if}

	{#if series === 'energy'}
		<div class="text-muted-foreground mt-2 flex gap-4 text-xs">
			<span class="flex items-center gap-1.5"><span class="bg-import size-2.5 rounded-sm"></span>From grid</span>
			<span class="flex items-center gap-1.5"><span class="bg-export size-2.5 rounded-sm"></span>To grid</span>
		</div>
	{/if}
</div>
