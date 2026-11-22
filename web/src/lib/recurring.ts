import type { Schemas } from '@/api/client'

export type Recurring = Schemas['Recurring']
export type Bill = Schemas['Bill']
export type BillEntry = Schemas['BillEntry']

const cadences: Record<Bill['cadence'], string> = {
  weekly: 'Every week',
  biweekly: 'Every 2 weeks',
  monthly: 'Monthly',
  quarterly: 'Every 3 months',
  semiannual: 'Every 6 months',
  yearly: 'Yearly',
}

export function cadenceLabel(c: Bill['cadence']): string {
  return cadences[c]
}

/**
 * The month as weeks of 7 days, Sunday first. Days outside the month are null.
 * calendarWeeks("2026-11")[0] === ["2026-11-01", …, "2026-11-07"]
 */
export function calendarWeeks(month: string): (string | null)[][] {
  const [y, m] = month.split('-').map(Number)
  const first = new Date(Date.UTC(y, m - 1, 1)).getUTCDay()
  const days = new Date(Date.UTC(y, m, 0)).getUTCDate()
  const cells: (string | null)[] = Array.from({ length: first }, () => null)
  for (let d = 1; d <= days; d++) cells.push(`${month}-${String(d).padStart(2, '0')}`)
  while (cells.length % 7 !== 0) cells.push(null)
  const weeks: (string | null)[][] = []
  for (let i = 0; i < cells.length; i += 7) weeks.push(cells.slice(i, i + 7))
  return weeks
}

/** Calendar entries grouped by date, in the server's order. */
export function byDate(entries: BillEntry[]): Map<string, BillEntry[]> {
  const out = new Map<string, BillEntry[]>()
  for (const e of entries) {
    const list = out.get(e.date)
    if (list) list.push(e)
    else out.set(e.date, [e])
  }
  return out
}

/** What the ticked bills cost: the server's amounts added up (whole cents). */
export function whatIf(bills: Bill[], ticked: ReadonlySet<string>): { count: number; monthly: number; yearly: number } {
  let count = 0
  let monthly = 0
  let yearly = 0
  for (const b of bills) {
    if (!ticked.has(b.id)) continue
    count++
    monthly += b.monthly_cents
    yearly += b.yearly_cents
  }
  return { count, monthly, yearly }
}
