// Calendar months as the API uses them: "YYYY-MM".

const MONTH_RE = /^(\d{4})-(0[1-9]|1[0-2])$/

export function isMonth(s: string | null | undefined): s is string {
  return !!s && MONTH_RE.test(s)
}

/** The current month in the browser's local time zone. */
export function currentMonth(now: Date = new Date()): string {
  return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}`
}

/** shiftMonth("2026-01", -1) === "2025-12" */
export function shiftMonth(month: string, delta: number): string {
  const [y, m] = month.split('-').map(Number)
  const idx = y * 12 + (m - 1) + delta
  const year = Math.floor(idx / 12)
  return `${year}-${String(idx - year * 12 + 1).padStart(2, '0')}`
}

const monthName = new Intl.DateTimeFormat('en-US', { month: 'long', year: 'numeric', timeZone: 'UTC' })

/** formatMonth("2026-11") === "November 2026" */
export function formatMonth(month: string): string {
  const [y, m] = month.split('-').map(Number)
  return monthName.format(new Date(Date.UTC(y, m - 1, 1)))
}

const dayName = new Intl.DateTimeFormat('en-US', { weekday: 'short', month: 'short', day: 'numeric', timeZone: 'UTC' })

/** formatDay("2026-11-03") === "Tue, Nov 3" (a calendar date, no time zone shift). */
export function formatDay(date: string): string {
  const [y, m, d] = date.split('-').map(Number)
  return dayName.format(new Date(Date.UTC(y, m - 1, d)))
}

/** monthRange("2026-02") === ["2026-02-01", "2026-02-28"] (inclusive). */
export function monthRange(month: string): [string, string] {
  const [y, m] = month.split('-').map(Number)
  const last = new Date(Date.UTC(y, m, 0)).getUTCDate()
  return [`${month}-01`, `${month}-${String(last).padStart(2, '0')}`]
}
