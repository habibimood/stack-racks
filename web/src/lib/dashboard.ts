import type { Schemas } from '@/api/client'
import { splitBlank, type CategoryBudget, type MonthBudget } from '@/lib/budgets'
import type { Bill } from '@/lib/recurring'

/** greeting("Sam") === "Hello, Sam!", greeting("") === "Hello!" */
export function greeting(name: string | undefined): string {
  const n = name?.trim()
  return n ? `Hello, ${n}!` : 'Hello!'
}

/**
 * The month's biggest budgets: categories with a budget above $0, in the
 * server's order (largest budget first). Blank budgets ($0 or none) are left out.
 */
export function topBudgets(b: MonthBudget, count = 3): CategoryBudget[] {
  return splitBlank(b.categories)[0].slice(0, count)
}

export type UpcomingBill = Bill & { late: boolean }

/**
 * Bills by their next expected date, soonest first. One whose date has passed
 * without a payment is late and comes first.
 */
export function upcomingBills(bills: Bill[], today: string, count = 5): UpcomingBill[] {
  return bills
    .map((b) => ({ ...b, late: b.next_date < today }))
    .toSorted((x, y) => x.next_date.localeCompare(y.next_date) || x.name.localeCompare(y.name))
    .slice(0, count)
}

/** Open accounts in the strip: checking and savings first, then cards and the rest; by name within a type. */
const TYPE_ORDER: Schemas['AccountType'][] = ['checking', 'savings', 'cash', 'credit_card', 'loan', 'investment', 'other']

export function stripAccounts(accounts: Schemas['Account'][]): Schemas['Account'][] {
  return accounts
    .filter((a) => !a.archived)
    .toSorted((x, y) => TYPE_ORDER.indexOf(x.type) - TYPE_ORDER.indexOf(y.type) || x.name.localeCompare(y.name))
}
