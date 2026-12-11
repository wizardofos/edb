// Types and calls for the edb backend (/api). Field names match the Go structs.

export interface Phase {
	name: string;
	voltage_v: number | null;
	current_a: number | null;
	delivered_kw: number | null;
	returned_kw: number | null;
}

export interface Gas {
	value_m3: number;
	captured_at: string;
	flow_m3_per_hour: number | null;
}

export interface Snapshot {
	time: string;
	connected: boolean;
	error?: string;
	delivered_kw: number;
	returned_kw: number;
	/** delivered minus returned: negative while exporting */
	net_kw: number;
	tariff?: number;
	phases: Phase[];
	delivered_total_kwh?: number;
	returned_total_kwh?: number;
	gas?: Gas;
}

export type Bucket = 'hour' | 'day' | 'week' | 'month' | 'year';

export interface EnergyUsage {
	period_start: string;
	period_end: string;
	delivered_kwh: number;
	returned_kwh: number;
	net_kwh: number;
	delivered_tariff1_kwh: number;
	delivered_tariff2_kwh: number;
	returned_tariff1_kwh: number;
	returned_tariff2_kwh: number;
	samples: number;
}

export interface GasUsage {
	channel: number;
	period_start: string;
	period_end: string;
	consumption_m3: number;
	meter_end_m3: number;
	samples: number;
}

export interface UsageQuery {
	bucket: Bucket;
	from?: Date;
	to?: Date;
}

function usageParams(q: UsageQuery): string {
	const p = new URLSearchParams({ bucket: q.bucket });
	if (q.from) p.set('from', q.from.toISOString());
	if (q.to) p.set('to', q.to.toISOString());
	return p.toString();
}

async function getJSON<T>(url: string, signal?: AbortSignal): Promise<T> {
	const res = await fetch(url, { signal, headers: { Accept: 'application/json' } });
	if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
	return (await res.json()) as T;
}

export const energyUsage = (q: UsageQuery, signal?: AbortSignal) =>
	getJSON<EnergyUsage[]>(`/api/energy/usage?${usageParams(q)}`, signal);

export const gasUsage = (q: UsageQuery, signal?: AbortSignal) =>
	getJSON<GasUsage[]>(`/api/gas/usage?${usageParams(q)}`, signal);

export type PeriodKind = 'day' | 'month' | 'year';

export interface Totals {
	delivered_kwh: number;
	returned_kwh: number;
	net_kwh: number;
	delivered_tariff1_kwh: number;
	delivered_tariff2_kwh: number;
	returned_tariff1_kwh: number;
	returned_tariff2_kwh: number;
	gas_m3: number;
}

export interface PeriodBucket extends Totals {
	start: string;
	end: string;
	has_data: boolean;
}

export interface PeriodData {
	kind: PeriodKind;
	tz: string;
	/** Start of the period, YYYY-MM-DD */
	date: string;
	start: string;
	end: string;
	bucket: 'hour' | 'day' | 'month';
	prev: string;
	next: string | null;
	current: boolean;
	has_data: boolean;
	totals: Totals;
	buckets: PeriodBucket[];
}

export const period = (kind: PeriodKind, date: string | null, signal?: AbortSignal) =>
	getJSON<PeriodData>(`/api/period/${kind}${date ? `?date=${encodeURIComponent(date)}` : ''}`, signal);
