import type { Schemas } from '@/api/client'

export type Insights = Schemas['Insights']
export type CategoryChange = Schemas['CategoryChange']
export type Overspend = Schemas['Overspend']
export type SavingsPoint = Schemas['SavingsPoint']

/** formatRate(2345) === "23.5%", formatRate(null) === "—". Basis points, rounded to a tenth of a percent. */
export function formatRate(bp: number | null): string {
  if (bp === null) return '—'
  const tenths = Math.sign(bp) * Math.round(Math.abs(bp) / 10)
  const sign = tenths < 0 ? '-' : ''
  const abs = Math.abs(tenths)
  return `${sign}${Math.floor(abs / 10)}.${abs % 10}%`
}

/** formatChange(12) === "+12%", formatChange(-8) === "-8%", formatChange(null) === "New". */
export function formatChange(percent: number | null): string {
  if (percent === null) return 'New'
  return `${percent > 0 ? '+' : ''}${percent}%`
}

const short = new Intl.DateTimeFormat('en-US', { month: 'short', timeZone: 'UTC' })
const shortYear = new Intl.DateTimeFormat('en-US', { month: 'short', year: 'numeric', timeZone: 'UTC' })

function monthDate(month: string): Date {
  const [y, m] = month.split('-').map(Number)
  return new Date(Date.UTC(y, m - 1, 1))
}

/** shortMonth("2026-11") === "Nov" */
export function shortMonth(month: string): string {
  return short.format(monthDate(month))
}

/** shortMonthYear("2026-11") === "Nov 2026" */
export function shortMonthYear(month: string): string {
  return shortYear.format(monthDate(month))
}

/**
 * The days a month's comparison covers: "Nov 1–22" for the current month
 * (through_day, capped at the month's length), else null.
 */
export function throughLabel(month: string, throughDay: number | null): string | null {
  if (throughDay === null) return null
  const [y, m] = month.split('-').map(Number)
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate()
  const day = Math.min(throughDay, last)
  return day === 1 ? `${shortMonth(month)} 1` : `${shortMonth(month)} 1–${day}`
}
