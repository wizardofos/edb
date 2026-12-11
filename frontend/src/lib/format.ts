const nf = (digits: number) =>
	new Intl.NumberFormat(undefined, { minimumFractionDigits: digits, maximumFractionDigits: digits });

const kw2 = nf(2);
const m3 = nf(3);
const one = nf(1);
const zero = nf(0);

/** Power in kW, switching to W below 1 kW for readability. */
export function power(kw: number): { value: string; unit: string } {
	const a = Math.abs(kw);
	if (a < 1) return { value: zero.format(a * 1000), unit: 'W' };
	return { value: kw2.format(a), unit: 'kW' };
}

export const powerText = (kw: number) => {
	const p = power(kw);
	return `${p.value} ${p.unit}`;
};

export const kwh = (v: number) => (Math.abs(v) >= 100 ? zero : one).format(v);
export const cubic = (v: number) => m3.format(v);
/** Gas totals: fewer decimals as the number grows. */
export const cubicTotal = (v: number) => (Math.abs(v) >= 100 ? zero : Math.abs(v) >= 10 ? one : m3).format(v);
export const fixed = (v: number, digits = 1) => nf(digits).format(v);

const hm = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit' });
const hms = new Intl.DateTimeFormat(undefined, { hour: '2-digit', minute: '2-digit', second: '2-digit' });
export const clock = (t: number | Date) => hm.format(t);
export const clockSeconds = (t: number | Date) => hms.format(t);
