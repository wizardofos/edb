<script lang="ts">
	import { onMount } from 'svelte';
	import { LiveStream, type LiveStatus } from '#lib/live.svelte.js';

	// Step 2 skeleton: proves the live stream end to end. The power-flow view
	// (step 3) and the day/month/year history (step 4) replace this page.
	const live = new LiveStream();
	onMount(() => {
		live.start();
		return () => live.stop();
	});

	const kw = (v: number | undefined) => (v ?? 0).toLocaleString(undefined, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
	const statusText: Record<LiveStatus, string> = { connecting: 'Connecting…', live: 'Live', stale: 'No recent data', offline: 'Meter offline' };

	let s = $derived(live.snapshot);
	let exporting = $derived((s?.net_kw ?? 0) < 0);
</script>

<section class="grid gap-4 sm:grid-cols-3">
	<div class="bg-card rounded-2xl border p-5 shadow-sm sm:col-span-3">
		<div class="flex items-center justify-between">
			<h1 class="text-muted-foreground text-sm font-medium">{exporting ? 'Returning to grid' : 'Taking from grid'}</h1>
			<span class="text-muted-foreground flex items-center gap-2 text-xs">
				<span
					class="size-2 rounded-full {live.status === 'live'
						? 'bg-export animate-pulse'
						: live.status === 'connecting'
							? 'bg-import'
							: 'bg-red-500'}"
				></span>
				{statusText[live.status]}
			</span>
		</div>
		<p class="mt-2 text-5xl font-semibold tracking-tight {exporting ? 'text-export' : 'text-import'}">
			{kw(Math.abs(s?.net_kw ?? 0))}<span class="text-muted-foreground ml-1 text-2xl font-normal">kW</span>
		</p>
		{#if s?.error}
			<p class="text-muted-foreground mt-2 text-sm">{s.error}</p>
		{/if}
	</div>

	<div class="bg-card rounded-2xl border p-5 shadow-sm">
		<h2 class="text-muted-foreground text-sm font-medium">Import</h2>
		<p class="text-import mt-1 text-2xl font-semibold">{kw(s?.delivered_kw)} kW</p>
	</div>
	<div class="bg-card rounded-2xl border p-5 shadow-sm">
		<h2 class="text-muted-foreground text-sm font-medium">Export</h2>
		<p class="text-export mt-1 text-2xl font-semibold">{kw(s?.returned_kw)} kW</p>
	</div>
	<div class="bg-card rounded-2xl border p-5 shadow-sm">
		<h2 class="text-muted-foreground text-sm font-medium">Gas meter</h2>
		<p class="text-gas mt-1 text-2xl font-semibold">
			{s?.gas ? s.gas.value_m3.toLocaleString(undefined, { maximumFractionDigits: 3 }) : '–'} m³
		</p>
	</div>
</section>
