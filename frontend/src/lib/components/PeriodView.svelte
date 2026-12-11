<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import ChevronLeft from '@lucide/svelte/icons/chevron-left';
	import ChevronRight from '@lucide/svelte/icons/chevron-right';
	import { onMount } from 'svelte';
	import { period, type PeriodData, type PeriodKind } from '#lib/api.js';
	import UsageBars from '#lib/components/UsageBars.svelte';
	import { cubic, cubicTotal, kwh } from '#lib/format.js';
	import { fromPicker, kindNames, labels, pickerValue } from '#lib/period.js';

	let { kind }: { kind: PeriodKind } = $props();

	let date = $derived(page.url.searchParams.get('date'));
	let data = $state<PeriodData | null>(null);
	let error = $state<string | null>(null);
	let loading = $state(true);
	let showTable = $state(false);

	async function load(signal?: AbortSignal) {
		try {
			const d = await period(kind, date, signal);
			data = d;
			error = null;
		} catch (e) {
			if ((e as Error).name !== 'AbortError') error = 'Could not load data from the meter service.';
		} finally {
			loading = false;
		}
	}

	$effect(() => {
		// Reload whenever the kind or date changes.
		void kind;
		void date;
		const ctrl = new AbortController();
		loading = true;
		load(ctrl.signal);
		return () => ctrl.abort();
	});

	// Keep the current period fresh.
	onMount(() => {
		const t = setInterval(() => {
			if (data?.current) load();
		}, 60_000);
		return () => clearInterval(t);
	});

	const go = (d: string | null) => goto(d ? `?date=${d}` : '?', { reset: false });

	let fmt = $derived(data ? labels(data.tz) : null);
	let t = $derived(data?.totals);
	let exporting = $derived((t?.net_kwh ?? 0) < 0);
</script>

<!-- Period navigation -->
<div class="mb-4 flex flex-wrap items-center gap-3">
	<div class="flex items-center gap-1">
		<button
			type="button"
			class="hover:bg-muted focus-visible:ring-ring rounded-full p-2 outline-none focus-visible:ring-2 disabled:opacity-40"
			onclick={() => data && go(data.prev)}
			disabled={!data}
			aria-label="Previous"
		>
			<ChevronLeft class="size-5" />
		</button>
		<button
			type="button"
			class="hover:bg-muted focus-visible:ring-ring rounded-full p-2 outline-none focus-visible:ring-2 disabled:opacity-40"
			onclick={() => data?.next && go(data.next)}
			disabled={!data?.next}
			aria-label="Next"
		>
			<ChevronRight class="size-5" />
		</button>
	</div>

	<h1 class="text-xl font-semibold tracking-tight">{data && fmt ? fmt.title(data) : ' '}</h1>

	<div class="ml-auto flex items-center gap-2">
		{#if data && !data.current}
			<button type="button" class="bg-muted hover:bg-border rounded-full px-3 py-1.5 text-sm" onclick={() => go(null)}>
				{kindNames[kind].now}
			</button>
		{/if}
		{#if data}
			{#if kind === 'year'}
				<input
					type="number"
					min="2000"
					max={new Date().getFullYear()}
					value={pickerValue(kind, data.date)}
					aria-label="Year"
					class="bg-card w-24 rounded-lg border px-2 py-1.5 text-sm tabular-nums"
					onchange={(e) => {
						const d = fromPicker(kind, e.currentTarget.value);
						if (d) go(d);
					}}
				/>
			{:else}
				<input
					type={kind === 'day' ? 'date' : 'month'}
					value={pickerValue(kind, data.date)}
					aria-label={kind === 'day' ? 'Day' : 'Month'}
					class="bg-card rounded-lg border px-2 py-1.5 text-sm tabular-nums"
					onchange={(e) => {
						const d = fromPicker(kind, e.currentTarget.value);
						if (d) go(d);
					}}
				/>
			{/if}
		{/if}
	</div>
</div>

{#if error && !data}
	<div class="bg-card text-muted-foreground rounded-2xl border p-8 text-center text-sm">{error}</div>
{:else if data && t}
	<div class="grid gap-4 transition-opacity {loading ? 'opacity-60' : ''}">
		<!-- Totals -->
		<section class="grid grid-cols-2 gap-4 lg:grid-cols-4" aria-label="Totals">
			<div class="bg-card rounded-2xl border p-5 shadow-sm">
				<h2 class="text-muted-foreground flex items-center gap-1.5 text-sm"><span class="bg-import size-2 rounded-full"></span>From grid</h2>
				<p class="mt-1 text-3xl font-semibold tracking-tight tabular-nums">{kwh(t.delivered_kwh)} <span class="text-muted-foreground text-base font-normal">kWh</span></p>
				<p class="text-muted-foreground mt-1 text-xs tabular-nums">Low {kwh(t.delivered_tariff1_kwh)} · Normal {kwh(t.delivered_tariff2_kwh)}</p>
			</div>
			<div class="bg-card rounded-2xl border p-5 shadow-sm">
				<h2 class="text-muted-foreground flex items-center gap-1.5 text-sm"><span class="bg-export size-2 rounded-full"></span>To grid</h2>
				<p class="mt-1 text-3xl font-semibold tracking-tight tabular-nums">{kwh(t.returned_kwh)} <span class="text-muted-foreground text-base font-normal">kWh</span></p>
				<p class="text-muted-foreground mt-1 text-xs tabular-nums">Low {kwh(t.returned_tariff1_kwh)} · Normal {kwh(t.returned_tariff2_kwh)}</p>
			</div>
			<div class="bg-card rounded-2xl border p-5 shadow-sm">
				<h2 class="text-muted-foreground text-sm">Net</h2>
				<p class="mt-1 text-3xl font-semibold tracking-tight tabular-nums">{kwh(Math.abs(t.net_kwh))} <span class="text-muted-foreground text-base font-normal">kWh</span></p>
				<p class="text-muted-foreground mt-1 text-xs">{exporting ? 'More returned than taken' : 'More taken than returned'}</p>
			</div>
			<div class="bg-card rounded-2xl border p-5 shadow-sm">
				<h2 class="text-muted-foreground flex items-center gap-1.5 text-sm"><span class="bg-gas size-2 rounded-full"></span>Gas</h2>
				<p class="mt-1 text-3xl font-semibold tracking-tight tabular-nums">{cubicTotal(t.gas_m3)} <span class="text-muted-foreground text-base font-normal">m³</span></p>
			</div>
		</section>

		{#if !data.has_data}
			<div class="bg-card text-muted-foreground rounded-2xl border p-8 text-center text-sm">No readings for this period.</div>
		{:else}
			<section class="bg-card min-w-0 rounded-2xl border p-5 shadow-sm">
				<div class="mb-3 flex items-baseline justify-between">
					<h2 class="text-sm font-medium">Electricity {kindNames[kind].unit}</h2>
				</div>
				<UsageBars {data} series="energy" />
			</section>

			<section class="bg-card min-w-0 rounded-2xl border p-5 shadow-sm">
				<h2 class="mb-3 text-sm font-medium">Gas {kindNames[kind].unit}</h2>
				<UsageBars {data} series="gas" />
			</section>

			<section class="bg-card rounded-2xl border shadow-sm">
				<button
					type="button"
					class="flex w-full items-center justify-between px-5 py-4 text-left text-sm font-medium"
					aria-expanded={showTable}
					onclick={() => (showTable = !showTable)}
				>
					Table
					<ChevronRight class="text-muted-foreground size-4 transition {showTable ? 'rotate-90' : ''}" />
				</button>
				{#if showTable && fmt}
					<div class="overflow-x-auto px-5 pb-5">
						<table class="w-full text-sm tabular-nums">
							<thead class="text-muted-foreground text-xs">
								<tr>
									<th class="py-2 text-left font-normal"></th>
									<th class="text-right font-normal">From grid (kWh)</th>
									<th class="text-right font-normal">To grid (kWh)</th>
									<th class="text-right font-normal">Net (kWh)</th>
									<th class="text-right font-normal">Gas (m³)</th>
								</tr>
							</thead>
							<tbody>
								{#each data.buckets as b (b.start)}
									<tr class="border-t {b.has_data ? '' : 'text-muted-foreground'}">
										<td class="py-1.5 pr-4 whitespace-nowrap">{fmt.long(b, data.bucket)}</td>
										<td class="text-right">{b.has_data ? kwh(b.delivered_kwh) : '–'}</td>
										<td class="text-right">{b.has_data ? kwh(b.returned_kwh) : '–'}</td>
										<td class="text-right">{b.has_data ? kwh(b.net_kwh) : '–'}</td>
										<td class="text-right">{b.has_data ? cubic(b.gas_m3) : '–'}</td>
									</tr>
								{/each}
							</tbody>
						</table>
					</div>
				{/if}
			</section>
		{/if}
	</div>
{:else}
	<div class="grid gap-4">
		<div class="bg-card h-28 animate-pulse rounded-2xl border"></div>
		<div class="bg-card h-72 animate-pulse rounded-2xl border"></div>
	</div>
{/if}
