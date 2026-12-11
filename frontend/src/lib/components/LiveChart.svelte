<script lang="ts">
	import { clock, clockSeconds, fixed, powerText } from '#lib/format.js';

	export interface Point {
		/** epoch ms */
		t: number;
		delivered: number;
		returned: number;
	}

	interface Props {
		points: Point[];
		/** Visible window in ms, ending now. */
		windowMs: number;
		now: number;
	}
	let { points, windowMs, now }: Props = $props();

	let width = $state(600);
	const height = 220;
	const m = { top: 20, right: 12, bottom: 26, left: 44 };

	let x0 = $derived(now - windowMs);
	let innerW = $derived(Math.max(10, width - m.left - m.right));
	const innerH = height - m.top - m.bottom;

	let visible = $derived(points.filter((p) => p.t >= x0 - 5_000));

	// One axis in kW: positive = taken from the grid, negative = returned.
	let extent = $derived.by(() => {
		let lo = 0;
		let hi = 0;
		for (const p of visible) {
			const v = p.delivered - p.returned;
			if (v < lo) lo = v;
			if (v > hi) hi = v;
		}
		return niceDomain(lo, hi);
	});

	function niceDomain(lo: number, hi: number) {
		const span = Math.max(hi - lo, 0.5);
		const raw = span / 4;
		const mag = 10 ** Math.floor(Math.log10(raw));
		const step = [1, 2, 2.5, 5, 10].map((f) => f * mag).find((s) => s >= raw) ?? raw;
		const min = Math.floor(lo / step) * step;
		const max = Math.max(Math.ceil(hi / step) * step, min + step);
		const ticks: number[] = [];
		for (let v = min; v <= max + step / 2; v += step) ticks.push(Math.round(v * 1e6) / 1e6);
		return { min, max, ticks };
	}

	// Axis labels in kW with a true minus sign for the export side.
	let tickDigits = $derived(extent.ticks.some((v) => Math.abs(v * 10 - Math.round(v * 10)) > 1e-6) ? 2 : 1);
	const tickLabel = (v: number) => (v === 0 ? '0' : (v < 0 ? '−' : '') + fixed(Math.abs(v), tickDigits));

	const xs = (t: number) => m.left + ((t - x0) / windowMs) * innerW;
	const ys = (v: number) => m.top + (1 - (v - extent.min) / (extent.max - extent.min)) * innerH;

	let line = $derived(
		visible.map((p, i) => `${i ? 'L' : 'M'}${xs(p.t).toFixed(1)},${ys(p.delivered - p.returned).toFixed(1)}`).join('')
	);
	let area = $derived(
		visible.length > 1
			? `${line}L${xs(visible[visible.length - 1]!.t).toFixed(1)},${ys(0)}L${xs(visible[0]!.t).toFixed(1)},${ys(0)}Z`
			: ''
	);

	let timeTicks = $derived.by(() => {
		// Roughly one label per 90 px, on whole minutes.
		const want = (windowMs / Math.max(2, Math.floor(innerW / 90))) / 60_000;
		const step = ([1, 2, 5, 10, 15, 30].find((m) => m >= want) ?? 60) * 60_000;
		const out: number[] = [];
		for (let t = Math.ceil(x0 / step) * step; t <= now; t += step) out.push(t);
		return out;
	});

	let hover = $state<Point | null>(null);
	function onMove(e: PointerEvent) {
		const svg = e.currentTarget as SVGSVGElement;
		const r = svg.getBoundingClientRect();
		const px = ((e.clientX - r.left) / r.width) * width;
		const t = x0 + ((px - m.left) / innerW) * windowMs;
		let best: Point | null = null;
		let bd = Infinity;
		for (const p of visible) {
			const d = Math.abs(p.t - t);
			if (d < bd) {
				bd = d;
				best = p;
			}
		}
		hover = best;
	}

	const uid = Math.random().toString(36).slice(2, 8);
</script>

<div class="relative w-full min-w-0" bind:clientWidth={width}>
	<svg
		{width}
		{height}
		viewBox="0 0 {width} {height}"
		class="absolute inset-x-0 top-0 block touch-none select-none"
		role="img"
		aria-label="Net power over the last {Math.round(windowMs / 60_000)} minutes"
		onpointermove={onMove}
		onpointerleave={() => (hover = null)}
	>
		<defs>
			<clipPath id="above-{uid}"><rect x="0" y="0" {width} height={ys(0)} /></clipPath>
			<clipPath id="below-{uid}"><rect x="0" y={ys(0)} {width} height={height - ys(0)} /></clipPath>
		</defs>

		<!-- Grid and axes stay recessive -->
		<g class="text-[11px]">
			<text x={m.left - 8} y="10" text-anchor="end" class="fill-muted-foreground">kW</text>
			{#each extent.ticks as v (v)}
				<line x1={m.left} x2={width - m.right} y1={ys(v)} y2={ys(v)} class={v === 0 ? 'stroke-foreground/35' : 'stroke-border'} stroke-width="1" />
				<text x={m.left - 8} y={ys(v)} dy="0.32em" text-anchor="end" class="fill-muted-foreground tabular-nums">
					{tickLabel(v)}
				</text>
			{/each}
			{#each timeTicks as t (t)}
				<text x={xs(t)} y={height - 6} text-anchor="middle" class="fill-muted-foreground tabular-nums">{clock(t)}</text>
			{/each}
		</g>

		{#if visible.length > 1}
			<g clip-path="url(#above-{uid})">
				<path d={area} class="fill-import" fill-opacity="0.18" />
				<path d={line} class="stroke-import" fill="none" stroke-width="2" stroke-linejoin="round" />
			</g>
			<g clip-path="url(#below-{uid})">
				<path d={area} class="fill-export" fill-opacity="0.18" />
				<path d={line} class="stroke-export" fill="none" stroke-width="2" stroke-linejoin="round" />
			</g>
		{/if}

		{#if hover}
			{@const net = hover.delivered - hover.returned}
			<line x1={xs(hover.t)} x2={xs(hover.t)} y1={m.top} y2={m.top + innerH} class="stroke-foreground/40" stroke-width="1" />
			<circle cx={xs(hover.t)} cy={ys(net)} r="4.5" class="{net < 0 ? 'fill-export' : 'fill-import'} stroke-card" stroke-width="2" />
		{/if}
	</svg>
	<div style:height="{height}px"></div>

	{#if hover}
		{@const net = hover.delivered - hover.returned}
		{@const left = Math.min(Math.max(xs(hover.t), 80), width - 80)}
		<div
			class="bg-card pointer-events-none absolute top-1 -translate-x-1/2 rounded-lg border px-3 py-2 text-xs shadow-md"
			style:left="{left}px"
		>
			<div class="text-muted-foreground tabular-nums">{clockSeconds(hover.t)}</div>
			<div class="mt-1 flex items-center gap-2 font-medium">
				<span class="size-2 rounded-full {net < 0 ? 'bg-export' : 'bg-import'}"></span>
				{net < 0 ? 'Returning' : 'Taking'}
				<span class="tabular-nums">{powerText(net)}</span>
			</div>
		</div>
	{/if}

	<div class="text-muted-foreground mt-2 flex gap-4 text-xs">
		<span class="flex items-center gap-1.5"><span class="bg-import h-0.5 w-4 rounded"></span>From grid</span>
		<span class="flex items-center gap-1.5"><span class="bg-export h-0.5 w-4 rounded"></span>To grid</span>
	</div>
</div>
