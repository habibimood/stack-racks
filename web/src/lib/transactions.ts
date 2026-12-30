import type { Schemas } from '@/api/client'
import { formatCents } from '@/lib/money'
import { formatDay } from '@/lib/month'

export type Transaction = Schemas['Transaction']

/**
 * Plaid's detailed category as words, without its primary prefix:
 * ("FOOD_AND_DRINK_COFFEE", "FOOD_AND_DRINK") => "Coffee".
 */
export function detailedCategoryLabel(detailed: string | null | undefined, primary?: string | null): string | null {
  if (!detailed) return null
  const rest = primary && detailed.startsWith(`${primary}_`) ? detailed.slice(primary.length + 1) : detailed
  const words = rest.toLowerCase().split('_').filter(Boolean).join(' ')
  return words ? words[0].toUpperCase() + words.slice(1) : null
}

const SOURCE_LABELS: Record<string, string> = { manual: 'You', rule: 'Merchant rule', bank: 'Bank' }

/** Who chose the transaction's category. */
export function categorySourceLabel(source: Transaction['category_source']): string | null {
  return source ? (SOURCE_LABELS[source] ?? null) : null
}

export type TransactionSort = 'newest' | 'oldest' | 'cost-desc' | 'cost-asc'

export const SORT_OPTIONS: { value: TransactionSort; label: string }[] = [
  { value: 'newest', label: 'Newest first' },
  { value: 'oldest', label: 'Oldest first' },
  { value: 'cost-desc', label: 'Most expensive first' },
  { value: 'cost-asc', label: 'Least expensive first' },
]

export function isTransactionSort(s: string | null): s is TransactionSort {
  return SORT_OPTIONS.some((o) => o.value === s)
}

/** A category id, "none" for uncategorized, or null for all. */
export type CategoryFilter = number | 'none' | null

export function parseCategoryFilter(s: string | null): CategoryFilter {
  if (s === 'none') return 'none'
  const n = Number(s)
  return s && Number.isSafeInteger(n) && n > 0 ? n : null
}

/** Case-insensitive match on what the user sees or typed: names, bank text, notes. */
export function matchesSearch(t: Transaction, query: string): boolean {
  const q = query.trim().toLowerCase()
  if (!q) return true
  return [t.display_name, t.merchant_name, t.name, t.description, t.notes].some(
    (v) => v != null && v.toLowerCase().includes(q),
  )
}

export function matchesCategory(t: Transaction, filter: CategoryFilter): boolean {
  if (filter === null) return true
  if (filter === 'none') return t.category === null || t.category === undefined
  return t.category?.id === filter
}

/**
 * Orders a copy of list. "Expensive" is money out: a $90 purchase costs more
 * than a $10 one, and money in (refunds, income) costs least. Ties fall back to
 * newest first, then id, so the order is stable.
 */
export function sortTransactions(list: Transaction[], sort: TransactionSort): Transaction[] {
  const byDate = (a: Transaction, b: Transaction) =>
    a.date === b.date ? b.id - a.id : a.date < b.date ? 1 : -1
  const out = [...list]
  switch (sort) {
    case 'newest':
      return out.sort(byDate)
    case 'oldest':
      return out.sort((a, b) => byDate(b, a))
    case 'cost-desc':
      return out.sort((a, b) => a.amount_cents - b.amount_cents || byDate(a, b))
    case 'cost-asc':
      return out.sort((a, b) => b.amount_cents - a.amount_cents || byDate(a, b))
  }
}

/**
 * Money received from a person, which can be marked as paying back a purchase
 * or its tag (the server checks again). A payback that doesn't apply right
 * now (hidden, recategorized) stays editable so it can be ended.
 */
export function canBePayback(t: Transaction): boolean {
  return t.amount_cents > 0 && (t.flow === 'transfer_external' || t.flow === 'payback' || t.payback != null)
}

/** One of the copies a monthly report's category list gets of a tag payback. */
export function isPaybackPart(t: Transaction): boolean {
  return t.payback != null && t.flow === 'spending'
}

export type PaybackMode = 'none' | 'purchase' | 'tag'

export function paybackMode(t: Transaction): PaybackMode {
  if (t.payback?.for_transaction) return 'purchase'
  if (t.payback?.tag) return 'tag'
  return 'none'
}

/** The edit fields for a payback choice; empty when nothing changes or no purchase is picked yet. */
export function paybackChange(
  t: Transaction,
  mode: PaybackMode,
  purchaseId: number | null,
): Pick<Schemas['TransactionUpdate'], 'payback_for_id' | 'payback_tag'> {
  const current = paybackMode(t)
  switch (mode) {
    case 'none':
      if (current === 'purchase') return { payback_for_id: null }
      if (current === 'tag') return { payback_tag: false }
      return {}
    case 'purchase':
      if (purchaseId === null || purchaseId === t.payback?.for_transaction?.id) return {}
      return { payback_for_id: purchaseId }
    case 'tag':
      return current === 'tag' ? {} : { payback_tag: true }
  }
}

/** "$900.00 · $600.00 paid back · your share $300.00" for a purchase others paid back. */
export function paidBackSummary(t: Transaction): string | null {
  if (!t.paid_back_cents) return null
  return `${formatCents(-t.amount_cents)} · ${formatCents(t.paid_back_cents)} paid back · your share ${formatCents(-(t.amount_cents + t.paid_back_cents))}`
}

/** A report's copy of a withdrawal that stands for one of its cash lines. */
export function isCashLinePart(t: Transaction): boolean {
  return t.cash_line != null
}

/** "$200.00 · $140.00 accounted for · $60.00 left" for a withdrawal with cash lines. */
export function cashSummary(t: Transaction): string | null {
  if (!t.cash_lines_cents) return null
  return `${formatCents(-t.amount_cents)} · ${formatCents(t.cash_lines_cents)} accounted for · ${formatCents(Math.max(-t.counted_cents, 0))} left`
}

/** How much more cash spending a withdrawal can take, given its lines' amounts. */
export function cashRoom(t: Transaction, lineCents: number[]): number {
  return -(t.amount_cents + t.paid_back_cents) - lineCents.reduce((a, b) => a + b, 0)
}

/** What a payback pays back, e.g. "$250.00 of Hilton (Nov 10) · $150.00 kept as received". */
export function paybackSummary(t: Transaction): string | null {
  const p = t.payback
  if (!p) return null
  const what = p.for_transaction
    ? `${p.for_transaction.name} (${formatDay(p.for_transaction.date)})`
    : `the tag ${t.tag?.name ?? ''}`.trim()
  if (p.applied_cents === 0) return `For ${what} · not counted right now`
  const kept = t.counted_cents > 0 ? ` · ${formatCents(t.counted_cents)} kept as received` : ''
  return `${formatCents(p.applied_cents)} of ${what}${kept}`
}
