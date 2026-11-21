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
