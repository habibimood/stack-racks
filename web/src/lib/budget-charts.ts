import type { Schemas } from '@/api/client'
import type { CategoryBudget } from '@/lib/budgets'
import { HEAT, toSlices, type Slice } from '@/lib/report-chart'

type MonthlyReport = Schemas['MonthlyReport']

/**
 * One slice per account with spending this month, largest first, in the
 * account's chart color. Accounts whose refunds outweigh their spending can't
 * be drawn (share 0). Shares are of the drawable total.
 */
export function accountSlices(accounts: MonthlyReport['accounts']): Slice[] {
  const spending = accounts.filter((a) => a.spending_cents !== 0)
  const drawable = spending.reduce((sum, a) => sum + Math.max(a.spending_cents, 0), 0)
  return spending
    .map((a) => ({
      key: String(a.account_id),
      categoryId: null,
      name: a.name,
      color: a.color,
      amountCents: a.spending_cents,
      transactionCount: 0,
      share: drawable > 0 && a.spending_cents > 0 ? a.spending_cents / drawable : 0,
    }))
    .sort((a, b) => b.amountCents - a.amountCents)
}

export interface IncomeSplit {
  incomeCents: number
  spentCents: number
  /** income - spending; negative when spending outran income. */
  savedCents: number
  /** savedCents / income, e.g. 0.63; null without income. */
  rate: number | null
  slices: Slice[]
}

/**
 * Where the month's income went: spent or saved (the "savings" donut). All
 * numbers are the server's report totals. Without income there is nothing to
 * split; when spending outran income the donut is all spending.
 */
export function incomeSplit(totals: MonthlyReport['totals']): IncomeSplit {
  const income = totals.income_cents
  const spent = Math.max(totals.spending_cents, 0)
  const saved = income - spent
  const rate = income > 0 ? saved / income : null
  const slice = (key: string, name: string, color: string, amountCents: number, total: number): Slice => ({
    key,
    categoryId: null,
    name,
    color,
    amountCents,
    transactionCount: 0,
    share: total > 0 && amountCents > 0 ? amountCents / total : 0,
  })
  const slices =
    income <= 0
      ? []
      : saved >= 0
        ? [slice('spent', 'Spent', HEAT.over, spent, income), slice('saved', 'Saved', HEAT.under, saved, income)]
        : [slice('spent', 'Spent', HEAT.over, spent, spent)]
  return { incomeCents: income, spentCents: spent, savedCents: saved, rate, slices }
}

export interface OtherLine {
  slice: Slice
  /** Set for expense categories, which can be given a budget. */
  budgetRow?: CategoryBudget
}

/**
 * The "Other" lines: the report's spending by category without the budgeted
 * categories, largest first. That covers unbudgeted expense categories and
 * spending that is in no expense category (uncategorized, money sent to
 * people, payments to unlinked cards).
 */
export function otherSpending(
  spending: MonthlyReport['spending_by_category'],
  categories: CategoryBudget[],
): OtherLine[] {
  const rows = new Map(categories.map((c) => [c.category.id, c]))
  return toSlices(spending)
    .filter((s) => s.amountCents !== 0 && (s.categoryId === null || rows.get(s.categoryId)?.budgeted_cents == null))
    .map((slice) => {
      const row = slice.categoryId === null ? undefined : rows.get(slice.categoryId)
      return row ? { slice, budgetRow: row } : { slice }
    })
}

/** Share of the budget used, rounded down (so 79.9% reads 79%). Null without a budget. */
export function usedPercent(c: CategoryBudget): number | null {
  const budget = c.budgeted_cents
  if (budget === null) return null
  if (budget === 0) return c.spent_cents > 0 ? null : 0
  return Math.floor((Math.max(c.spent_cents, 0) * 100) / budget)
}
