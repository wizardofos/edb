<script lang="ts">
	import Flame from '@lucide/svelte/icons/flame';
	import House from '@lucide/svelte/icons/house';
	import UtilityPole from '@lucide/svelte/icons/utility-pole';
	import { cubic, powerText } from '#lib/format.js';

	interface Props {
		/** Delivered minus returned, in kW: negative while exporting. */
		netKW: number;
		/** Average gas flow over the last capture interval, m³/h. */
		gasFlow: number | null;
		active: boolean;
	}
	let { netKW, gasFlow, active }: Props = $props();

	// Below these values the flow counts as idle.
	const IDLE_KW = 0.005;
	const IDLE_GAS = 0.0005;

	let exporting = $derived(netKW < -IDLE_KW);
	let importing = $derived(netKW > IDLE_KW);
	let gasOn = $derived((gasFlow ?? 0) > IDLE_GAS);

	// Faster dashes for more power, within readable bounds.
	const speed = (v: number, scale: number) => `${Math.min(4, Math.max(0.35, scale / Math.abs(v)))}s`;
	let elecDur = $derived(speed(netKW, 1.2));
	let gasDur = $derived(speed(gasFlow ?? 0, 0.6));

	let label = $derived(
		!active
			? 'Waiting for meter data'
			: `${exporting ? 'Returning' : importing ? 'Taking' : 'No power'} ${importing || exporting ? powerText(netKW) : ''} ${exporting ? 'to' : 'from'} the grid; gas ${gasOn ? cubic(gasFlow ?? 0) + ' cubic metres per hour' : 'idle'}`
	);
</script>

<svg viewBox="0 0 600 190" class="h-auto w-full" role="img" aria-label={label}>
	<!-- Links -->
	<g fill="none" stroke-linecap="round">
		<line x1="122" y1="80" x2="258" y2="80" class="stroke-border" stroke-width="6" />
		<line x1="342" y1="80" x2="478" y2="80" class="stroke-border" stroke-width="6" />

		{#if active && (importing || exporting)}
			<line
				x1="122"
				y1="80"
				x2="258"
				y2="80"
				stroke-width="6"
				stroke-dasharray="2 14"
				class="flow {exporting ? 'stroke-export reverse' : 'stroke-import'}"
				style:animation-duration={elecDur}
			/>
		{/if}
		{#if active && gasOn}
			<line
				x1="342"
				y1="80"
				x2="478"
				y2="80"
				stroke-width="6"
				stroke-dasharray="2 14"
				class="flow reverse stroke-gas"
				style:animation-duration={gasDur}
			/>
		{/if}
	</g>

	<!-- Link values (text inks; the line colour carries identity) -->
	<g text-anchor="middle" class="fill-foreground">
		<text x="190" y="62" class="text-[15px] font-semibold tabular-nums">
			{active && (importing || exporting) ? powerText(netKW) : '–'}
		</text>
		<text x="190" y="108" class="fill-muted-foreground text-[12px]">
			{exporting ? '← to grid' : importing ? 'from grid →' : 'idle'}
		</text>
		<text x="410" y="62" class="text-[15px] font-semibold tabular-nums">
			{active && gasOn ? `${cubic(gasFlow ?? 0)} m³/h` : '–'}
		</text>
		<text x="410" y="108" class="fill-muted-foreground text-[12px]">{gasOn ? '← gas' : 'idle'}</text>
	</g>

	<!-- Nodes -->
	{#each [{ x: 80, name: 'Grid', ring: exporting ? 'stroke-export' : importing ? 'stroke-import' : 'stroke-border' }, { x: 300, name: 'Home', ring: 'stroke-foreground/30' }, { x: 520, name: 'Gas', ring: gasOn ? 'stroke-gas' : 'stroke-border' }] as n (n.name)}
		<g transform="translate({n.x} 80)">
			<circle r="40" class="fill-card {n.ring}" stroke-width="3" />
			<text y="68" text-anchor="middle" class="fill-muted-foreground text-[13px] font-medium">{n.name}</text>
		</g>
	{/each}
	<g class="text-foreground">
		<UtilityPole x={66} y={66} width={28} height={28} strokeWidth={1.75} />
		<House x={286} y={66} width={28} height={28} strokeWidth={1.75} />
		<Flame x={506} y={66} width={28} height={28} strokeWidth={1.75} />
	</g>
</svg>

<style>
	.flow {
		animation-name: dash;
		animation-timing-function: linear;
		animation-iteration-count: infinite;
	}
	.flow.reverse {
		animation-direction: reverse;
	}
	@keyframes dash {
		to {
			stroke-dashoffset: -16;
		}
	}
	@media (prefers-reduced-motion: reduce) {
		.flow {
			animation: none;
			stroke-dasharray: none;
		}
	}
</style>
