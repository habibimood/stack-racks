import type { Schemas } from '@/api/client'
import { formatCents } from '@/lib/money'

export type MonthBudget = Schemas['MonthBudget']
export type CategoryBudget = MonthBudget['categories'][number]
export type PeriodStatus = MonthBudget['period']['status']

/** joinNames(["A", "B", "C"]) === "A, B and C" */
export function joinNames(names: string[]): string {
  if (names.length <= 1) return names.join('')
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`
}

/** Budgeted categories first, then the rest, keeping the server's order in each. */
export function splitBudgeted(categories: CategoryBudget[]): [CategoryBudget[], CategoryBudget[]] {
  return [categories.filter((c) => c.budgeted_cents !== null), categories.filter((c) => c.budgeted_cents === null)]
}

/**
 * Categories with a budget above $0, then the blank ones ($0 or not set),
 * keeping the server's order (largest budget first) in each. Blank budgets
 * still count in the totals; the UI only tucks them away.
 */
export function splitBlank(categories: CategoryBudget[]): [CategoryBudget[], CategoryBudget[]] {
  const set = (c: CategoryBudget) => c.budgeted_cents !== null && c.budgeted_cents > 0
  return [categories.filter(set), categories.filter((c) => !set(c))]
}

export interface BudgetSummary {
  tone: 'over' | 'under'
  headline: string
  detail?: string
}

/**
 * The banner over a month's budgets: over or under, in words. The numbers all
 * come from the server; this only phrases them. Null when nothing is budgeted.
 */
export function summarize(b: MonthBudget): BudgetSummary | null {
  const t = b.totals
  if (!b.categories.some((c) => c.budgeted_cents !== null)) return null
  const status = b.period.status

  if (status === 'future') {
    return { tone: 'under', headline: `You've budgeted ${formatCents(t.budgeted_cents)} for this month.` }
  }

  const soFar = status === 'current' ? 'So far you are' : 'You are'
  if (t.remaining_cents < 0) {
    const top = b.top_over.map((o) => `${o.category.name} (${formatCents(o.over_cents)} over)`)
    const detail =
      top.length === 0
        ? undefined
        : `Your top spend ${top.length === 1 ? 'category is' : 'categories are'} ${joinNames(top)}.`
    return { tone: 'over', headline: `${soFar} ${formatCents(-t.remaining_cents)} over budget.`, detail }
  }
  const lead = status === 'current' ? '' : 'Congrats! '
  return { tone: 'under', headline: `${lead}${soFar} ${formatCents(t.remaining_cents)} under budget.` }
}

/** "At this pace…" for the current month, from the server's projection. */
export function projectionText(b: MonthBudget): string | null {
  if (b.period.status !== 'current') return null
  const p = b.totals.projected_in_budgeted_cents
  const budget = b.totals.budgeted_cents
  const diff = p - budget
  const tail =
    diff > 0 ? `, ${formatCents(diff)} over` : diff < 0 ? `, ${formatCents(-diff)} under` : ', right on budget'
  return `At this pace you'll spend ${formatCents(p)} of your ${formatCents(budget)} budget by month-end${tail}.`
}

/** How a budget edit applies. */
export type BudgetScope = 'from_now' | 'this_month' | 'all_months'

export const SCOPE_LABELS: Record<BudgetScope, string> = {
  from_now: 'Every month from now on',
  this_month: 'This month only',
  all_months: 'All months, including past',
}

/** Past months can't take a "from now on" budget: it wouldn't change them. */
export function scopesFor(status: PeriodStatus): BudgetScope[] {
  return status === 'past' ? ['this_month', 'all_months'] : ['from_now', 'this_month', 'all_months']
}

/** Bar fill as a percentage of the budget, clamped to 0-100 (display only). */
export function barPercent(c: CategoryBudget): number {
  const budget = c.budgeted_cents
  if (budget === null || c.spent_cents <= 0) return 0
  if (budget === 0) return 100
  return Math.min(100, (c.spent_cents / budget) * 100)
}
