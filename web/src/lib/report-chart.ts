import type { Schemas } from '@/api/client'
import { DEFAULT_ICON } from '@/lib/category-icons'

// Turns report JSON into what the charts draw. The server does the money math
// (CLAUDE.md rule 6); this only picks colors, labels, and proportions.

export type CategoryTotal = Schemas['CategoryTotal']
export type MonthBudget = Schemas['MonthBudget']

/** Transactions without a category. */
export const UNCATEGORIZED_COLOR = '#9ca3af'

export interface Slice {
  key: string
  categoryId: number | null
  name: string
  color: string
  /** A category's Material Symbols name (the generic one for Uncategorized); none for account or income slices. */
  icon?: string
  amountCents: number
  transactionCount: number
  /** Replaces "N transactions" under the name (the tag report's Cash slice counts cash entries). */
  countText?: string
  /** Share of the chart's total (0..1); 0 for amounts the chart can't draw. */
  share: number
}

/**
 * One slice per category, largest first. Only positive amounts can be drawn
 * (a category whose refunds exceed its spending is net negative); those stay
 * in the list with share 0.
 */
export function toSlices(totals: CategoryTotal[]): Slice[] {
  const drawable = totals.reduce((sum, t) => sum + Math.max(t.amount_cents, 0), 0)
  return totals
    .map((t) => ({
      key: t.category ? String(t.category.id) : 'uncategorized',
      categoryId: t.category?.id ?? null,
      name: t.category?.name ?? 'Uncategorized',
      color: t.category?.color ?? UNCATEGORIZED_COLOR,
      icon: t.category?.icon ?? DEFAULT_ICON,
      amountCents: t.amount_cents,
      transactionCount: t.transaction_count,
      share: drawable > 0 && t.amount_cents > 0 ? t.amount_cents / drawable : 0,
    }))
    .sort((a, b) => b.amountCents - a.amountCents)
}

/** Whole-percent label; "<1%" for tiny non-zero shares. */
export function formatShare(share: number): string {
  if (share <= 0) return '0%'
  if (share < 0.01) return '<1%'
  return `${Math.round(share * 100)}%`
}

// Treemap tiles, like a market heatmap: neutral grey at "on budget", shading
// to green the further under budget and to red the further over.
export const HEAT = {
  neutral: '#414554',
  noBudget: '#565b68',
  under: '#22c55e',
  over: '#ef4444',
} as const

export type BudgetStatus = 'none' | 'under' | 'over'

export interface Heat {
  status: BudgetStatus
  fill: string
  /** spent / budgeted (Infinity for spending against a $0 budget); null without a budget. */
  ratio: number | null
}

/** How strongly a tile leans to green/red: full at 50% under or over. */
const FULL_AT = 0.5

export function budgetHeat(spentCents: number, budgetedCents: number | null | undefined): Heat {
  if (budgetedCents == null) return { status: 'none', fill: HEAT.noBudget, ratio: null }
  const ratio = budgetedCents > 0 ? spentCents / budgetedCents : spentCents > 0 ? Infinity : 0
  if (ratio > 1) {
    // Always clearly red once over budget.
    const t = Math.max(0.35, Math.min((ratio - 1) / FULL_AT, 1))
    return { status: 'over', fill: mixHex(HEAT.neutral, HEAT.over, t), ratio }
  }
  const t = Math.max(0.2, Math.min((1 - ratio) / FULL_AT, 1))
  return { status: 'under', fill: mixHex(HEAT.neutral, HEAT.under, t), ratio }
}

/** Income tiles: green, brighter for a bigger share of the month's income. */
export function incomeHeat(share: number, maxShare: number): string {
  const t = maxShare > 0 ? 0.3 + 0.7 * (share / maxShare) : 0.3
  return mixHex(HEAT.neutral, HEAT.under, t)
}

/** "82% of budget", "Over budget" for a $0 budget, "No budget". */
export function heatLabel(h: Heat): string {
  if (h.ratio === null) return 'No budget'
  if (!Number.isFinite(h.ratio)) return 'Over budget'
  return `${Math.round(h.ratio * 100)}% of budget`
}

/** Linear mix of two #rrggbb colors; t = 0 gives a, t = 1 gives b. */
export function mixHex(a: string, b: string, t: number): string {
  const pa = parseHex(a)
  const pb = parseHex(b)
  const mixed = pa.map((v, i) => Math.round(v + (pb[i] - v) * t))
  return `#${mixed.map((v) => v.toString(16).padStart(2, '0')).join('')}`
}

function parseHex(h: string): [number, number, number] {
  return [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16)) as [number, number, number]
}
