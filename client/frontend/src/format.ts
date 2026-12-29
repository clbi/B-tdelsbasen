const kronor = new Intl.NumberFormat('sv-SE', { style: 'currency', currency: 'SEK' });
const dateTime = new Intl.DateTimeFormat('sv-SE', { dateStyle: 'short', timeStyle: 'short' });

export const formatPrice = (ore: number | null) => (ore === null ? '' : kronor.format(ore / 100));
export const formatTime = (iso: string) => dateTime.format(new Date(iso));

const monthName = new Intl.DateTimeFormat('sv-SE', { month: 'long', year: 'numeric' });

/** Reads 2026-12 as december 2026. */
export const formatMonth = (month: string) => monthName.format(new Date(`${month}-01T00:00`));

/** The day where the user is, as 2026-12-26. */
export const formatDay = (day: Date) => day.toLocaleDateString('sv-SE');

/** Named the way the Windows client names its backups. */
export function backupName(now: Date): string {
  const time = [now.getHours(), now.getMinutes(), now.getSeconds()].map((n) => String(n).padStart(2, '0')).join('.');
  return `Batdelsbasen ${formatDay(now)} ${time}.zip`;
}

const DAY = 24 * 60 * 60 * 1000;

/** Whole days since then. */
export const daysSince = (iso: string, now = Date.now()) => Math.floor((now - Date.parse(iso)) / DAY);

/** Bytes as MB or GB. */
export function formatSize(bytes: number): string {
  const [value, unit] = bytes < 1e9 ? [bytes / 1e6, 'MB'] : [bytes / 1e9, 'GB'];
  return `${value.toLocaleString('sv-SE', { maximumFractionDigits: 1 })} ${unit}`;
}

/** Öre as it is typed in a price field. */
export const priceToText = (ore: number | null) => (ore === null ? '' : (ore / 100).toFixed(2).replace('.', ','));

/** Reads "1 249,50" as 124950. Empty is no price, and undefined is not a price at all. */
export function textToPrice(text: string): number | null | undefined {
  const compact = text.replace(/\s|kr$/gi, '');
  if (compact === '') return null;
  const match = /^(\d{1,9})(?:[.,](\d{1,2}))?$/.exec(compact);
  if (!match) return undefined;
  return Number(match[1]) * 100 + Number((match[2] ?? '').padEnd(2, '0'));
}

/**
 * Suggests how many to take from each place. From one place if it has enough, the one with
 * the fewest of those, and otherwise from the places with the most.
 */
export function pickParts(stock: { quantity: number }[], needed: number): number[] {
  const picks = stock.map(() => 0);
  const order = stock.map((s, i) => ({ i, quantity: s.quantity })).sort((a, b) => b.quantity - a.quantity);
  const enough = order.findLast((s) => s.quantity >= needed);
  for (const s of enough ? [enough] : order) {
    picks[s.i] = Math.min(s.quantity, needed);
    needed -= picks[s.i]!;
  }
  return picks;
}

/** Reads a whole number of parts, or undefined. */
export function textToQuantity(text: string): number | undefined {
  return /^\d{1,9}$/.test(text.trim()) ? Number(text) : undefined;
}
