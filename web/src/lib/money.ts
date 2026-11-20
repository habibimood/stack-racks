// Money is int64 cents everywhere (CLAUDE.md rule 1). This is the display edge:
// the only place cents become a dollar string. The math stays in integers so
// no amount ever passes through a float.

const dollars = new Intl.NumberFormat('en-US', { maximumFractionDigits: 0 })

export interface FormatCentsOptions {
  /** Show "+" on positive amounts (e.g. income in a transaction list). */
  plusSign?: boolean
}

/** formatCents(-123456) === "-$1,234.56" */
export function formatCents(cents: number, opts: FormatCentsOptions = {}): string {
  if (!Number.isSafeInteger(cents)) {
    throw new RangeError('formatCents: amount must be a whole number of cents')
  }
  const abs = Math.abs(cents)
  const rest = abs % 100
  const whole = (abs - rest) / 100
  const sign = cents < 0 ? '-' : cents > 0 && opts.plusSign ? '+' : ''
  return `${sign}$${dollars.format(whole)}.${String(rest).padStart(2, '0')}`
}
