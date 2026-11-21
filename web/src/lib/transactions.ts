import type { Schemas } from '@/api/client'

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
