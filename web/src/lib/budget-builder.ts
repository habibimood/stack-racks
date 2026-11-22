import type { Schemas } from '@/api/client'
import { centsToInput, parseDollars } from '@/lib/money'

export type Builder = Schemas['BudgetBuilder']
export type BuilderCategory = Builder['categories'][number]
export type BudgetTemplate = Schemas['BudgetTemplate']
export type BudgetGroup = Schemas['BudgetGroup']
export type BuilderSave = Schemas['BudgetBuilderSave']

export const GROUPS: BudgetGroup[] = ['needs', 'wants', 'savings']

export const GROUP_LABELS: Record<BudgetGroup, string> = { needs: 'Needs', wants: 'Wants', savings: 'Savings' }

export const TEMPLATES: { value: BudgetTemplate; label: string; description: string }[] = [
  { value: '50_30_20', label: '50/30/20', description: '50% needs, 30% wants, 20% savings.' },
  { value: '70_20_10', label: '70/20/10', description: '70% needs, 20% wants, 10% savings.' },
  { value: 'zero_based', label: 'Zero-based', description: 'Each category starts at its 6-month average.' },
  { value: 'none', label: 'None', description: 'Start from your current budgets.' },
]

/** Where the planned income comes from. */
export type IncomeSource = 'planned' | 'recurring' | 'average_3' | 'average_6' | 'last_month' | 'custom'

export interface IncomeChoice {
  source: IncomeSource
  /** Recurring deposits (by index) counted when source is "recurring". */
  deposits: boolean[]
  /** Typed amount when source is "custom". */
  custom: string
}

/** The first choice mirrors the server's own default: planned, else recurring, else the 3-month average. */
export function initialIncome(b: Builder): IncomeChoice {
  const deposits = b.income.recurring_deposits.map(() => true)
  const source: IncomeSource =
    b.income.planned_cents !== null ? 'planned' : b.income.recurring_monthly_cents > 0 ? 'recurring' : 'average_3'
  return { source, deposits, custom: b.income.planned_cents !== null ? centsToInput(b.income.planned_cents) : '' }
}

/** The monthly income a choice adds up to, in cents; null while a typed amount is invalid. */
export function incomeCents(b: Builder, c: IncomeChoice): number | null {
  const i = b.income
  switch (c.source) {
    case 'planned':
      return i.planned_cents ?? 0
    case 'recurring':
      return i.recurring_deposits.reduce((sum, d, k) => (c.deposits[k] ? sum + d.monthly_cents : sum), 0)
    case 'average_3':
      return i.average_3_cents
    case 'average_6':
      return i.average_6_cents
    case 'last_month':
      return i.last_month_cents
    case 'custom':
      return parseDollars(c.custom)
  }
}

/** Typed amounts per category id: "" = no budget. */
export type Amounts = Record<number, string>

const toInput = (cents: number | null) => (cents === null ? '' : centsToInput(cents))

/** The editable amounts, filled from the server's suggestions. */
export function suggestedAmounts(b: Builder): Amounts {
  return Object.fromEntries(b.categories.map((c) => [c.category.id, toInput(c.suggested_cents)]))
}

/** Every category's budget as it stands now, for editing an existing plan. */
export function currentAmounts(b: Builder): Amounts {
  return Object.fromEntries(b.categories.map((c) => [c.category.id, toInput(c.current_budget_cents)]))
}

/** True once any category has a budget: the builder then opens on those budgets. */
export const hasBudgets = (b: Builder) => b.categories.some((c) => c.current_budget_cents !== null)

export const MAX_BUDGET_CENTS = 1_000_000_000

/** A typed amount as cents: null = blank (no budget), undefined = not a valid amount. */
export function amountCents(input: string | undefined): number | null | undefined {
  const s = (input ?? '').trim()
  if (s === '') return null
  const cents = parseDollars(s)
  return cents === null || cents > MAX_BUDGET_CENTS ? undefined : cents
}

export interface PlanTotals {
  groups: Record<BudgetGroup, number>
  budgetedCents: number
  invalid: number[]
}

/** Adds up what's typed, per group (display only: the save response carries the server's totals). */
export function planTotals(categories: BuilderCategory[], amounts: Amounts): PlanTotals {
  const groups: Record<BudgetGroup, number> = { needs: 0, wants: 0, savings: 0 }
  const invalid: number[] = []
  for (const c of categories) {
    const cents = amountCents(amounts[c.category.id])
    if (cents === undefined) invalid.push(c.category.id)
    else if (cents !== null) groups[c.category.budget_group] += cents
  }
  return { groups, budgetedCents: groups.needs + groups.wants + groups.savings, invalid }
}

/**
 * The budgets to send. From this month on, only categories whose amount
 * differs from their current budget (so untouched one-month budgets stay);
 * for all months, every category with an amount or a budget, so history is
 * rewritten to match. Null clears a budget. Assumes every amount is valid.
 */
export function budgetsToSave(
  categories: BuilderCategory[],
  amounts: Amounts,
  appliesFrom: BuilderSave['applies_from'],
): BuilderSave['budgets'] {
  const out: BuilderSave['budgets'] = []
  for (const c of categories) {
    const cents = amountCents(amounts[c.category.id])
    if (cents === undefined) continue
    const changed = cents !== c.current_budget_cents
    const relevant = cents !== null || c.current_budget_cents !== null
    if (appliesFrom === 'all_months' ? relevant : changed) {
      out.push({ category_id: c.category.id, amount_cents: cents })
    }
  }
  return out
}

/** A category nobody uses: no spending in the history window, no budget, nothing typed. */
export function isUnused(c: BuilderCategory, amount: string | undefined): boolean {
  return c.transaction_count === 0 && c.current_budget_cents === null && (amount ?? '').trim() === ''
}
