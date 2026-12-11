import type { PeriodBucket, PeriodData, PeriodKind } from './api.js';

/** Formatters that render instants in the dashboard's time zone, not the browser's. */
export function labels(tz: string) {
	const f = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat(undefined, { timeZone: tz, ...o });
	const hour = f({ hour: '2-digit', minute: '2-digit' });
	const hourShort = f({ hour: '2-digit', hourCycle: 'h23' });
	const day = f({ weekday: 'short', day: 'numeric', month: 'short' });
	const dayShort = f({ day: 'numeric' });
	const month = f({ month: 'long', year: 'numeric' });
	const monthShort = f({ month: 'short' });
	const fullDay = f({ weekday: 'long', day: 'numeric', month: 'long', year: 'numeric' });
	const year = f({ year: 'numeric' });

	return {
		/** Short axis label for a bucket. */
		tick(b: PeriodBucket, bucket: PeriodData['bucket']) {
			const s = new Date(b.start);
			if (bucket === 'hour') return hourShort.format(s);
			if (bucket === 'day') return dayShort.format(s);
			return monthShort.format(s);
		},
		/** Full label for a tooltip or table row. */
		long(b: PeriodBucket, bucket: PeriodData['bucket']) {
			const s = new Date(b.start);
			if (bucket === 'hour') return `${hour.format(s)} – ${hour.format(new Date(b.end))}`;
			if (bucket === 'day') return day.format(s);
			return month.format(s);
		},
		/** Heading for the whole period. */
		title(p: PeriodData) {
			const s = new Date(p.start);
			if (p.kind === 'day') return fullDay.format(s);
			if (p.kind === 'month') return month.format(s);
			return year.format(s);
		}
	};
}

export const kindNames: Record<PeriodKind, { now: string; unit: string }> = {
	day: { now: 'Today', unit: 'per hour' },
	month: { now: 'This month', unit: 'per day' },
	year: { now: 'This year', unit: 'per month' }
};

/** The value the native picker for a period kind expects. */
export function pickerValue(kind: PeriodKind, date: string): string {
	if (kind === 'day') return date;
	if (kind === 'month') return date.slice(0, 7);
	return date.slice(0, 4);
}

/** Turns a picker value back into a YYYY-MM-DD date parameter. */
export function fromPicker(kind: PeriodKind, v: string): string | null {
	if (kind === 'day' && /^\d{4}-\d{2}-\d{2}$/.test(v)) return v;
	if (kind === 'month' && /^\d{4}-\d{2}$/.test(v)) return `${v}-01`;
	if (kind === 'year' && /^\d{4}$/.test(v)) return `${v}-01-01`;
	return null;
}
