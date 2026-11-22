import type { Schemas } from '@/api/client'
import type { CategoryBudget, MonthBudget } from '@/lib/budgets'
import type { Bill } from '@/lib/recurring'

/** greeting("Sam") === "Hello, Sam!", greeting("") === "Hello!" */
export function greeting(name: string | undefined): string {
  const n = name?.trim()
  return n ? `Hello, ${n}!` : 'Hello!'
}

/** The month's biggest spending categories, largest first (nothing spent left out). */
export function topSpends(b: MonthBudget, count = 3): CategoryBudget[] {
  return b.categories
    .filter((c) => c.spent_cents > 0)
    .toSorted((x, y) => y.spent_cents - x.spent_cents || x.category.name.localeCompare(y.category.name))
    .slice(0, count)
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
