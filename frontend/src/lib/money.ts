/**
 * Formats integer minor units (e.g. paise for INR) without floating-point arithmetic.
 */
export function formatMoneyMinor(minor: number, currency = 'INR'): string {
  const safe = Math.trunc(minor);
  const abs = Math.abs(safe);
  const major = Math.floor(abs / 100);
  const frac = String(abs % 100).padStart(2, '0');
  const sign = safe < 0 ? '-' : '';
  const symbol = currency === 'INR' ? '₹' : `${currency} `;
  return `${sign}${symbol}${major}.${frac}`;
}

/**
 * Parses a decimal price string (e.g. "180" or "180.50") into integer minor units.
 * Returns null if invalid or negative.
 */
export function parseMajorToMinor(raw: string): number | null {
  const trimmed = raw.trim();
  const match = /^(\d+)(?:\.(\d{1,2}))?$/.exec(trimmed);
  if (!match) {
    return null;
  }
  const major = Number.parseInt(match[1], 10);
  const fracRaw = match[2] ?? '';
  const frac = Number.parseInt(fracRaw.padEnd(2, '0'), 10);
  if (!Number.isSafeInteger(major) || !Number.isSafeInteger(frac)) {
    return null;
  }
  const total = major * 100 + frac;
  return Number.isSafeInteger(total) ? total : null;
}
