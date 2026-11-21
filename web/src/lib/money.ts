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

const DOLLARS_RE = /^\$?\s*(\d{1,3}(?:,\d{3})+|\d*)(?:\.(\d{0,2}))?$/

/**
 * Parses a typed dollar amount into whole cents with string and integer math
 * only: parseDollars("1,234.5") === 123450. Accepts an optional "$", thousands
 * commas, and up to two decimals. Returns null for anything else (negative
 * amounts, more than two decimals, letters, or an empty string).
 */
export function parseDollars(input: string): number | null {
  const m = DOLLARS_RE.exec(input.trim())
  if (!m) return null
  const whole = m[1].replace(/,/g, '')
  const frac = m[2] ?? ''
  if (whole === '' && frac === '') return null
  if (whole.length > 13) return null
  const cents = Number(whole || '0') * 100 + Number(frac.padEnd(2, '0'))
  return Number.isSafeInteger(cents) ? cents : null
}

/** The plain editable form of an amount: centsToInput(50000) === "500.00". */
export function centsToInput(cents: number): string {
  const abs = Math.abs(cents)
  const rest = abs % 100
  return `${cents < 0 ? '-' : ''}${(abs - rest) / 100}.${String(rest).padStart(2, '0')}`
}

const compactDollars = new Intl.NumberFormat('en-US', { notation: 'compact', maximumFractionDigits: 1 })

/** Whole-dollar chart axis label: formatDollarsCompact(123456) === "$1.2K". */
export function formatDollarsCompact(cents: number): string {
  const rest = cents % 100
  return `${cents < 0 ? '-' : ''}$${compactDollars.format(Math.abs((cents - rest) / 100))}`
}
